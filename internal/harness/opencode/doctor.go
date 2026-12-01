package opencode

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/seletz/total-recall/internal/harness"
)

// LatestMigration is the newest schema migration of the OpenCode database
// the adapter was built against (OpenCode 2.4.3). A database with a newer
// one may have changed its tables; doctor reports it.
const LatestMigration = "20261123115523_space"

// RequiredTables are the tables Parse reads.
var RequiredTables = []string{"session_v2", "session_message", "session_part", "blob", "migration"}

// requiredFields are the data fields the adapter reads, per message type.
var requiredFields = map[string][]string{
	"user":       {"time.created", "text"},
	"assistant":  {"time.created", "model"},
	"synthetic":  {"time.created", "text"},
	"system":     {"time.created", "text"},
	"skill":      {"time.created", "text"},
	"shell":      {"time.created", "command", "status"},
	"compaction": {"time.created", "status"},
}

var _ harness.FormatChecker = (*Adapter)(nil)

// CheckFormat reads the database (read-only) and reports message types,
// content types, tool states and schema migrations the adapter does not
// know, data fields it expects but does not find, rows whose data is not
// a JSON object and the OpenCode versions that wrote the sessions.
func (a *Adapter) CheckFormat(ctx context.Context) (harness.FormatReport, error) {
	rep := harness.NewFormatReport(HarnessName)
	srcs, err := a.Sources()
	if err != nil || len(srcs) == 0 {
		return rep, err
	}
	path := srcs[0]
	rep.Sources = 1
	db, err := open(path)
	if err != nil {
		return rep, err
	}
	defer func() { _ = db.Close() }()

	tables := map[string]bool{}
	if err := eachRow(ctx, db, `SELECT name FROM sqlite_master WHERE type = 'table'`, nil, func(s scanner) error {
		var n string
		if err := s.Scan(&n); err != nil {
			return err
		}
		tables[n] = true
		return nil
	}); err != nil {
		return rep, err
	}
	missing := func(typ, field, where string) {
		m := rep.MissingFields[typ]
		if m == nil {
			m = map[string]*harness.Finding{}
			rep.MissingFields[typ] = m
		}
		f := m[field]
		if f == nil {
			f = &harness.Finding{}
			m[field] = f
		}
		f.Add(where)
	}
	for _, t := range RequiredTables {
		if !tables[t] {
			missing("schema", t, path)
		}
	}
	found := func(m map[string]*harness.Finding, key, where string) {
		f := m[key]
		if f == nil {
			f = &harness.Finding{}
			m[key] = f
		}
		f.Add(where)
	}

	if tables["migration"] {
		if err := eachRow(ctx, db, `SELECT id FROM "migration" WHERE id > ? ORDER BY id`, []any{LatestMigration}, func(s scanner) error {
			var id string
			if err := s.Scan(&id); err != nil {
				return err
			}
			found(rep.UnknownRecordTypes, "migration/"+id, path+"#migration/"+id)
			return nil
		}); err != nil {
			return rep, err
		}
	}
	if tables["session_v2"] {
		versions := map[string]int64{}
		if err := eachRow(ctx, db, `SELECT version, COUNT(*) FROM session_v2 GROUP BY version`, nil, func(s scanner) error {
			var v string
			var n int64
			if err := s.Scan(&v, &n); err != nil {
				return err
			}
			versions[v] = n
			return nil
		}); err != nil {
			return rep, err
		}
		rep.SetVersions(versions)
	}

	checkPart := func(where string, data []byte) {
		var p partData
		if json.Unmarshal(data, &p) != nil {
			rep.Malformed.Add(where)
			return
		}
		if !slices.Contains(PartTypes, p.Type) {
			found(rep.UnknownBlockTypes, "assistant/"+p.Type, where)
		}
		if p.Type == "tool" && !slices.Contains(ToolStates, p.State.Status) {
			found(rep.UnknownBlockTypes, "tool/"+p.State.Status, where)
		}
	}
	if tables["session_message"] {
		if err := eachRow(ctx, db, `SELECT id, type, data FROM session_message ORDER BY session_id, seq`, nil, func(s scanner) error {
			var id, typ string
			var data []byte
			if err := s.Scan(&id, &typ, &data); err != nil {
				return err
			}
			rep.Lines++
			where := path + "#session_message/" + id
			var obj map[string]json.RawMessage
			if json.Unmarshal(data, &obj) != nil {
				rep.Malformed.Add(where)
				return nil
			}
			if !slices.Contains(EventTypes, typ) && !slices.Contains(MetaTypes, typ) {
				found(rep.UnknownRecordTypes, typ, where)
			}
			for _, f := range requiredFields[typ] {
				if !hasField(obj, f) {
					missing(typ, f, where)
				}
			}
			if typ == "assistant" {
				var content []json.RawMessage
				_ = json.Unmarshal(obj["content"], &content)
				for _, c := range content {
					checkPart(where, c)
				}
			}
			return nil
		}); err != nil {
			return rep, err
		}
	}
	if tables["session_part"] {
		if err := eachRow(ctx, db, `SELECT message_id, ordinal, data FROM session_part ORDER BY session_id, message_id, ordinal`, nil, func(s scanner) error {
			var id string
			var ord int
			var data []byte
			if err := s.Scan(&id, &ord, &data); err != nil {
				return err
			}
			rep.Lines++
			checkPart(path+"#session_part/"+id+"/"+itoa(ord), data)
			return nil
		}); err != nil {
			return rep, err
		}
	}
	return rep, nil
}

// hasField reports whether the dotted path exists in obj with a non-null value.
func hasField(obj map[string]json.RawMessage, path string) bool {
	cur := obj
	for {
		key, rest, more := cut(path)
		v, ok := cur[key]
		if !ok || string(v) == "null" {
			return false
		}
		if !more {
			return true
		}
		var next map[string]json.RawMessage
		if json.Unmarshal(v, &next) != nil {
			return false
		}
		cur, path = next, rest
	}
}

func cut(p string) (string, string, bool) {
	for i := 0; i < len(p); i++ {
		if p[i] == '.' {
			return p[:i], p[i+1:], true
		}
	}
	return p, "", false
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

type scanner interface{ Scan(...any) error }

// eachRow runs q and calls fn for every row.
func eachRow(ctx context.Context, db *sql.DB, q string, args []any, fn func(scanner) error) error {
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}
