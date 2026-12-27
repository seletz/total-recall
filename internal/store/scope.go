package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// ReadScope restricts a read-only store to sessions and memory projects.
// Empty lists allow nothing.
type ReadScope struct {
	Sessions       []string
	MemoryProjects []int64
}

// scopedObjects says for every table and view of the archive how a scoped
// store sees it: a condition on the rows, scopeOpen for those without
// data of sessions or memory, scopeHidden for those it shows empty and
// scopeView for views of the schema, which are built again over the
// restricted tables. An object without a rule makes OpenScoped fail, so a
// new table cannot leak (TestOpenScopedCoversSchema).
//
// The conditions name the other restricted tables without a schema: they
// resolve to the temporary views, not to main.
//
// A rule must not collect the events or meta records of the scope in a
// subquery (id IN (SELECT id FROM events)): that reads the whole scope for
// every query, and for every row where the table is the right side of a
// LEFT JOIN (#629, TestLockedPlans). The rules on the blobs look up each
// row by an index instead. sources has none for that, so it keeps the
// subquery: listing it is rare, and the join from an event uses sourceJoin.
var scopedObjects = map[string]string{
	"sessions":        "id IN (SELECT id FROM temp.scope_sessions)",
	"events":          "session_id IN (SELECT id FROM temp.scope_sessions)",
	"session_meta":    "session_id IN (SELECT id FROM temp.scope_sessions)",
	"event_blobs":     "EXISTS (SELECT 1 FROM events x WHERE x.id = event_blobs.event_id)",
	"meta_blobs":      "EXISTS (SELECT 1 FROM session_meta x WHERE x.id = meta_blobs.meta_id)",
	"memory_projects": "id IN (SELECT id FROM temp.scope_memory)",
	"memory_files":    "project_id IN (SELECT id FROM temp.scope_memory)",
	"memory_versions": "file_id IN (SELECT id FROM memory_files)",
	"blobs": "(EXISTS (SELECT 1 FROM event_blobs x WHERE x.sha256 = blobs.sha256)" +
		" OR EXISTS (SELECT 1 FROM meta_blobs x WHERE x.sha256 = blobs.sha256)" +
		" OR sha256 IN (SELECT sha256 FROM memory_files UNION SELECT sha256 FROM memory_versions))",
	"sources": "id IN (SELECT source_id FROM events UNION SELECT source_id FROM session_meta)",
	"dirs":    "cwd IN (SELECT cwd FROM sessions UNION SELECT cwd FROM memory_projects)",

	"push_state":   scopeHidden,
	"pool_hosts":   scopeHidden,
	"tenant_exits": scopeHidden,

	"exchanges":      scopeView,
	"daily_activity": scopeView,

	"archive_meta":   scopeOpen,
	"schema_version": scopeOpen,
}

const (
	scopeOpen   = ""
	scopeHidden = "0"
	scopeView   = "view"
)

// sourceJoin adds the source src of the event e. It names main and so goes
// past the view of a scoped store: the event e is restricted already, and
// the source of an event of the scope belongs to the scope by definition.
// Use it only from a restricted e, never to list sources.
const sourceJoin = `LEFT JOIN main.sources src ON src.id = e.source_id`

// scopeFullText are the prefixes of the full-text tables and their shadow
// tables. They stay as they are: a search reads them only joined with the
// restricted events or memory files.
var scopeFullText = []string{"events_fts", "memory_fts", "sqlite_"}

// OpenScoped is OpenReadOnly restricted to scope. Every connection gets
// temporary views that shadow the tables and views of the archive, so
// every query of the store, whoever writes it, sees the scope only. A
// scoped store cannot be reopened.
func OpenScoped(path string, scope ReadScope, opts ...Option) (*Store, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	probe, err := sql.Open("sqlite", "")
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	c := &scopedConnector{driver: probe.Driver(), dsn: dsn(path, "mode=ro", "_pragma=busy_timeout(10000)")}
	_ = probe.Close()
	ids := scope.Sessions
	if ids == nil {
		ids = []string{}
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("store: scope: %w", err)
	}
	c.sessions = string(b)
	mem := scope.MemoryProjects
	if mem == nil {
		mem = []int64{}
	}
	if b, err = json.Marshal(mem); err != nil {
		return nil, fmt.Errorf("store: scope: %w", err)
	}
	c.memory = string(b)
	db := sql.OpenDB(c)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	v, err := schemaVersion(context.Background(), db)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: open %s: schema version: %w", path, err)
	}
	if v > len(migrations) {
		_ = db.Close()
		return nil, fmt.Errorf("%w (database v%d, binary v%d)", ErrSchemaTooNew, v, len(migrations))
	}
	s := newStore(opts)
	s.dbp.Store(db)
	s.path = path
	s.readOnly = true
	s.scoped = true
	s.version = v
	s.file = fi
	return s, nil
}

type scopedConnector struct {
	driver           driver.Driver
	dsn              string
	sessions, memory string // JSON arrays
}

func (c *scopedConnector) Driver() driver.Driver { return c.driver }

// Connect opens one connection and restricts it before it is used.
func (c *scopedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.driver.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	if err := c.restrict(ctx, conn); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("scope: %w", err)
	}
	return conn, nil
}

func (c *scopedConnector) restrict(ctx context.Context, conn driver.Conn) error {
	ex, ok := conn.(driver.ExecerContext)
	q, ok2 := conn.(driver.QueryerContext)
	if !ok || !ok2 {
		return errors.New("driver cannot execute on a connection")
	}
	exec := func(query string, args ...any) error {
		named := make([]driver.NamedValue, len(args))
		for i, a := range args {
			named[i] = driver.NamedValue{Ordinal: i + 1, Value: a}
		}
		_, err := ex.ExecContext(ctx, query, named)
		return err
	}
	rows, err := q.QueryContext(ctx, "SELECT type, name, COALESCE(sql, '') FROM main.sqlite_master WHERE type IN ('table', 'view') ORDER BY type, rowid", nil)
	if err != nil {
		return err
	}
	type object struct{ typ, name, sql string }
	var objects []object
	row := make([]driver.Value, 3)
	for rows.Next(row) == nil {
		str := func(v driver.Value) string { s, _ := v.(string); return s }
		objects = append(objects, object{str(row[0]), str(row[1]), str(row[2])})
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, s := range []struct{ table, typ, values string }{
		{"scope_sessions", "TEXT", c.sessions},
		{"scope_memory", "INTEGER", c.memory},
	} {
		if err := exec("CREATE TEMP TABLE " + s.table + " (id " + s.typ + " PRIMARY KEY)"); err != nil {
			return err
		}
		if err := exec("INSERT OR IGNORE INTO temp."+s.table+" SELECT value FROM json_each(?)", s.values); err != nil {
			return err
		}
	}
	var views []object
	for _, o := range objects {
		if slices.ContainsFunc(scopeFullText, func(p string) bool { return strings.HasPrefix(o.name, p) }) {
			continue
		}
		rule, ok := scopedObjects[o.name]
		switch {
		case !ok || (rule == scopeView) != (o.typ == "view"):
			return fmt.Errorf("no rule restricts the %s %q of the archive", o.typ, o.name)
		case rule == scopeView:
			views = append(views, o)
		case rule != scopeOpen:
			if err := exec("CREATE TEMP VIEW " + o.name + " AS SELECT * FROM main." + o.name + " WHERE " + rule); err != nil {
				return fmt.Errorf("%s: %w", o.name, err)
			}
		}
	}
	for _, o := range views {
		body, ok := strings.CutPrefix(o.sql, "CREATE VIEW ")
		if !ok {
			return fmt.Errorf("view %q: unexpected definition", o.name)
		}
		if err := exec("CREATE TEMP VIEW " + body); err != nil {
			return fmt.Errorf("%s: %w", o.name, err)
		}
	}
	return exec("PRAGMA query_only = 1")
}

// ScopeSessions lists the sessions of the raw project keys (keys nil: of
// every project; a subagent counts with its parent) and of the tenant
// ("": of every tenant).
func (s *Store) ScopeSessions(ctx context.Context, keys []string, tenant string) ([]string, error) {
	if keys != nil && len(keys) == 0 {
		return nil, nil
	}
	cond, args := []string{"1"}, []any{}
	if keys != nil {
		c, a := inCond(projectKeyExpr, keys)
		cond, args = append(cond, c), append(args, a...)
	}
	if tenant != "" {
		if err := s.needTenants(); err != nil {
			return nil, err
		}
		cond, args = append(cond, "s.tenant = ?"), append(args, tenant)
	}
	return s.stringColumn(ctx, "SELECT s.id FROM sessions s LEFT JOIN sessions p ON p.id = s.parent_id WHERE "+
		strings.Join(cond, " AND "), args...)
}

// TenantOnlyKeys lists the raw project keys whose sessions all belong to
// the tenant: a key with a session of another tenant, on the review list
// or not assigned is left out.
func (s *Store) TenantOnlyKeys(ctx context.Context, tenant string) ([]string, error) {
	if err := s.needTenants(); err != nil {
		return nil, err
	}
	return s.stringColumn(ctx, "SELECT "+projectKeyExpr+` AS k FROM sessions s LEFT JOIN sessions p ON p.id = s.parent_id
		GROUP BY k HAVING count(*) = count(*) FILTER (WHERE s.tenant = ?)`, tenant)
}

func (s *Store) stringColumn(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := s.db().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("store: scope: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("store: scope: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: scope: %w", err)
	}
	return out, nil
}
