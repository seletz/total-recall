package star

import (
	"context"
	"database/sql"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// TestReadArchiveMatchesDuckDB: what readArchive reads with SQLite is what
// the scans of the attached archive found before: the highest seq, the
// sessions with new events, the sessions without events (julianday against
// TRY_CAST) and the unknown values, also for a row with two of them and
// for events without a valid time stamp.
func TestReadArchiveMatchesDuckDB(t *testing.T) {
	archive := demoCopy(t)
	execSQLite(t, archive,
		// a row with two unknown values, one outside the time stamps
		"UPDATE events SET kind = 'future-kind', actor = 'future-actor' WHERE seq = (SELECT max(seq) - 5 FROM events)",
		"UPDATE events SET kind = 'future-kind', ts = 'not a time' WHERE seq = (SELECT max(seq) - 3 FROM events)",
		// a session without a valid time stamp
		"UPDATE events SET ts = 'garbage' WHERE session_id = (SELECT session_id FROM events GROUP BY session_id ORDER BY count(*), session_id LIMIT 1)",
	)
	ctx := context.Background()
	db := openDuck(t, filepath.Join(t.TempDir(), "a.duckdb"))
	if err := db.AttachSQLite(ctx, archive, sourceAlias); err != nil {
		t.Fatal(err)
	}
	var maxSeq int64
	if err := db.QueryRowContext(ctx, "SELECT max(seq) FROM src.events").Scan(&maxSeq); err != nil {
		t.Fatal(err)
	}
	for _, from := range []int64{0, maxSeq - 50, maxSeq} {
		st, err := readArchive(ctx, archive, from == 0, from, revision{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		var seqTo int64
		var without int
		if err := db.QueryRowContext(ctx, "SELECT COALESCE(max(seq), 0) FROM src.events").Scan(&seqTo); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM src.main.sessions s
WHERE NOT EXISTS (SELECT 1 FROM src.main.events e WHERE e.session_id = s.id AND TRY_CAST(e.ts AS TIMESTAMPTZ) IS NOT NULL)`).Scan(&without); err != nil {
			t.Fatal(err)
		}
		if st.SeqTo != seqTo || st.WithoutEvents != without || without == 0 {
			t.Errorf("from %d: seq to %d, without events %d; DuckDB %d, %d", from, st.SeqTo, st.WithoutEvents, seqTo, without)
		}
		var touched []string
		if from > 0 {
			rows, err := db.QueryContext(ctx, "SELECT DISTINCT session_id FROM src.events WHERE seq > ? ORDER BY 1", from)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var s string
				_ = rows.Scan(&s)
				touched = append(touched, s)
			}
			_ = rows.Close()
		}
		if !slices.Equal(st.Touched, touched) {
			t.Errorf("from %d: touched %v, DuckDB %v", from, st.Touched, touched)
		}
		want := duckUnknown(t, db, from)
		if !reflect.DeepEqual(st.Unknown, want) {
			t.Errorf("from %d: unknown %+v, DuckDB %+v", from, st.Unknown, want)
		}
	}
}

// duckUnknown is the query unknownValues ran on the attached archive
// before readArchive: one per column.
func duckUnknown(t *testing.T, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, from int64) []UnknownValue {
	t.Helper()
	var out []UnknownValue
	for _, s := range valueSets {
		quoted := ""
		for i, v := range s.Values {
			if i > 0 {
				quoted += ", "
			}
			quoted += "'" + sqlText(v) + "'"
		}
		rows, err := db.QueryContext(context.Background(), `SELECT COALESCE(`+s.Column+`, '') AS v, count(*) FROM src.main.events
WHERE seq > ? AND COALESCE(`+s.Column+`, '') NOT IN (`+quoted+`) AND TRY_CAST(ts AS TIMESTAMPTZ) IS NOT NULL
GROUP BY v ORDER BY v`, from)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			u := UnknownValue{Column: s.Column}
			_ = rows.Scan(&u.Value, &u.Events)
			out = append(out, u)
		}
		_ = rows.Close()
	}
	return out
}
