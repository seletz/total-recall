package crush

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/seletz/total-recall/internal/harness"
)

// KnownTables are the tables of Crush's schema (goose migrations up to
// 20261130000000) plus SQLite's own.
var KnownTables = []string{
	"goose_db_version", "sessions", "files", "messages", "read_files",
	"mcp_disabled_servers", "mcp_enabled_servers", "disabled_skills", "enabled_skills", "sqlite_sequence",
}

// knownColumns are all columns of the tables the adapter reads; a column
// outside them is new in Crush and reported by doctor.
var knownColumns = map[string][]string{
	"messages": {"id", "session_id", "role", "parts", "model", "created_at", "updated_at", "finished_at", "provider",
		"is_summary_message", "prism_model_id", "prism_model_name", "prism_hypercredit_savings", "prism_dollar_savings",
		"model_name", "prism_model_effort_id", "prism_model_effort_name"},
	"sessions": {"id", "parent_session_id", "title", "message_count", "prompt_tokens", "completion_tokens", "cost",
		"updated_at", "created_at", "summary_message_id", "todos", "channel"},
}

// CheckFormat implements harness.FormatChecker. Per database it reports
// the goose schema version (as the "version", counted in messages),
// tables and columns the adapter does not know, columns it reads that are
// missing, part types it does not know and parts that are not JSON. It
// opens every database read-only.
func (a *Adapter) CheckFormat(ctx context.Context) (harness.FormatReport, error) {
	r := harness.NewFormatReport(HarnessName)
	srcs, err := a.Sources()
	if err != nil {
		return r, err
	}
	versions := map[string]int64{}
	for _, p := range srcs {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if err := a.checkDB(ctx, p, &r, versions); err != nil {
			return r, fmt.Errorf("crush: %s: %w", p, err)
		}
		r.Sources++
	}
	r.SetVersions(versions)
	return r, nil
}

func (a *Adapter) checkDB(ctx context.Context, p string, r *harness.FormatReport, versions map[string]int64) error {
	db, err := openRO(p)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()

	rs, err := db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	if err != nil {
		return err
	}
	tables, err := scanRows(rs)
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, t := range tables {
		name := t.str("name")
		have[name] = true
		if !slices.Contains(KnownTables, name) {
			r.UnknownRecordTypes["table "+name] = count(r.UnknownRecordTypes["table "+name], p)
		}
	}
	for _, table := range []string{"messages", "sessions"} {
		if !have[table] {
			return fmt.Errorf("no table %s", table)
		}
		rs, err := db.QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, table)
		if err != nil {
			return err
		}
		cols, err := scanRows(rs)
		if err != nil {
			return err
		}
		got := map[string]bool{}
		for _, c := range cols {
			name := c.str("name")
			got[name] = true
			if !slices.Contains(knownColumns[table], name) {
				k := "column " + table + "." + name
				r.UnknownRecordTypes[k] = count(r.UnknownRecordTypes[k], p)
			}
		}
		expected := ExpectedMessageColumns
		if table == "sessions" {
			expected = ExpectedSessionColumns
		}
		for _, c := range expected {
			if !got[c] {
				if r.MissingFields[table] == nil {
					r.MissingFields[table] = map[string]*harness.Finding{}
				}
				r.MissingFields[table][c] = count(r.MissingFields[table][c], p)
			}
		}
	}

	version := "unknown"
	if have["goose_db_version"] {
		var v int64
		if err := db.QueryRowContext(ctx, `SELECT coalesce(max(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&v); err == nil {
			version = strconv.FormatInt(v, 10)
		}
	}

	rs, err = db.QueryContext(ctx, `SELECT rowid AS "_rowid_", parts FROM messages ORDER BY rowid`)
	if err != nil {
		return err
	}
	msgs, err := scanRows(rs)
	if err != nil {
		return err
	}
	for _, m := range msgs {
		r.Lines++
		versions[version]++
		where := fmt.Sprintf("%s:rowid %d", p, m.int("_rowid_"))
		raw := m.str("parts")
		parts := decodeParts(raw)
		if parts == nil && raw != "[]" && raw != "null" {
			r.Malformed.Add(where)
			continue
		}
		for _, pt := range parts {
			if !slices.Contains(KnownPartTypes, pt.Type) {
				k := "parts/" + pt.Type
				r.UnknownBlockTypes[k] = count(r.UnknownBlockTypes[k], where)
			}
		}
	}
	return nil
}

// count counts one occurrence in f, creating it.
func count(f *harness.Finding, where string) *harness.Finding {
	if f == nil {
		f = &harness.Finding{}
	}
	f.Add(where)
	return f
}
