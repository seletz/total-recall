package store

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenScopedCoversSchema: every table and view of the current schema
// has a rule in the scoped open. A migration that adds one fails here (and
// at runtime) until scopedObjects says how it is restricted.
func TestOpenScopedCoversSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	sc, err := OpenScoped(path, ReadScope{})
	if err != nil {
		t.Fatal(err)
	}
	_ = sc.Close()

	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE something_new (x TEXT)"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if sc, err := OpenScoped(path, ReadScope{}); err == nil {
		_ = sc.Close()
		t.Fatal("a table without a scope rule was opened")
	} else if !strings.Contains(err.Error(), "something_new") {
		t.Errorf("error = %v", err)
	}
}

// TestOpenScopedRestricts: an empty scope reads nothing and the scoped
// store stays read-only and cannot be reopened without its scope.
func TestOpenScopedRestricts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.db")
	st, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO sessions (id, harness, cwd) VALUES ('claude:a', 'claude', '/w/kompass'), ('claude:b', 'claude', '/w/wetterwarte')`,
		`INSERT INTO events (id, session_id, ts, kind, actor, text) VALUES ('1', 'claude:a', '2026-10-01T08:00:00.000Z', 'message', 'human', 'nord'), ('2', 'claude:b', '2026-10-01T08:00:00.000Z', 'message', 'human', 'nord')`,
	} {
		if _, err := st.db().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	_ = st.Close()

	for _, tc := range []struct {
		name string
		ids  []string
		want int64
	}{
		{"nothing", nil, 0},
		{"one", []string{"claude:a"}, 1},
		{"both", []string{"claude:a", "claude:b"}, 2},
	} {
		sc, err := OpenScoped(path, ReadScope{Sessions: tc.ids})
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			"SELECT count(*) FROM sessions",
			"SELECT count(*) FROM events",
			"SELECT count(*) FROM exchanges",
			"SELECT count(*) FROM daily_activity",
			"SELECT count(*) FROM events_fts JOIN events e ON e.seq = events_fts.rowid WHERE events_fts MATCH 'nord'",
		} {
			_, rows, err := sc.Query(t.Context(), q)
			if err != nil {
				t.Fatalf("%s: %s: %v", tc.name, q, err)
			}
			if got := rows[0][0].(int64); got != tc.want {
				t.Errorf("%s: %s = %d, want %d", tc.name, q, got, tc.want)
			}
		}
		if _, err := sc.db().Exec("DELETE FROM main.events"); err == nil {
			t.Error("scoped store is writable")
		}
		if err := sc.Reopen(); err == nil {
			t.Error("scoped store reopened")
		}
		_ = sc.Close()
	}
}
