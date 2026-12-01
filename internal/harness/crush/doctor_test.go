package crush

import (
	"context"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
)

var _ harness.FormatChecker = (*Adapter)(nil)

func TestCheckFormat(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t testing.TB, db *crushdb.DB)
		check func(t *testing.T, r harness.FormatReport)
	}{
		{"clean", func(testing.TB, *crushdb.DB) {}, func(t *testing.T, r harness.FormatReport) {
			if !r.Clean() || r.Sources != 2 || r.Lines != 7 {
				t.Errorf("report = %+v", r)
			}
			if len(r.Versions) != 1 || r.Versions[0].Version != "20261130000000" || r.Versions[0].Count != 7 {
				t.Errorf("versions = %+v", r.Versions)
			}
		}},
		{"schema of Crush v0.104.0", func(t testing.TB, db *crushdb.DB) {
			// v0.104.0 (cb76d94) ends at migration 20261109000000, before
			// the reasoning-effort columns.
			must(t, db.Exec(`ALTER TABLE messages DROP COLUMN prism_model_effort_id`))
			must(t, db.Exec(`ALTER TABLE messages DROP COLUMN prism_model_effort_name`))
			must(t, db.Exec(`DELETE FROM goose_db_version WHERE version_id = 20261130000000`))
		}, func(t *testing.T, r harness.FormatReport) {
			if !r.Clean() {
				t.Errorf("report = %+v", r)
			}
			if len(r.Versions) != 2 || r.Versions[0].Version != "20261130000000" || r.Versions[1].Version != "20261109000000" || r.Versions[1].Count != 5 {
				t.Errorf("versions = %+v", r.Versions)
			}
		}},
		{"unknown part type", func(t testing.TB, db *crushdb.DB) {
			add(t, db, crushdb.Message{ID: "x", SessionID: "s1", Role: "user", CreatedAt: t0, Parts: []crushdb.Part{{Type: "hologram", Data: map[string]string{}}}})
		}, func(t *testing.T, r harness.FormatReport) {
			if f := r.UnknownBlockTypes["parts/hologram"]; f == nil || f.Count != 1 {
				t.Errorf("unknown block types = %v", r.UnknownBlockTypes)
			}
		}},
		{"malformed parts", func(t testing.TB, db *crushdb.DB) {
			must(t, db.Exec(`INSERT INTO messages (id, session_id, role, parts, created_at, updated_at) VALUES ('y','s1','user','nope',1,1)`))
		}, func(t *testing.T, r harness.FormatReport) {
			if r.Malformed.Count != 1 {
				t.Errorf("malformed = %+v", r.Malformed)
			}
		}},
		{"new table and column", func(t testing.TB, db *crushdb.DB) {
			must(t, db.Exec(`CREATE TABLE checkpoints (id TEXT)`))
			must(t, db.Exec(`ALTER TABLE messages ADD COLUMN tokens INTEGER`))
		}, func(t *testing.T, r harness.FormatReport) {
			if r.UnknownRecordTypes["table checkpoints"] == nil || r.UnknownRecordTypes["column messages.tokens"] == nil {
				t.Errorf("unknown record types = %v", r.UnknownRecordTypes)
			}
		}},
		{"missing column", func(t testing.TB, db *crushdb.DB) {
			must(t, db.Exec(`ALTER TABLE messages DROP COLUMN provider`))
		}, func(t *testing.T, r harness.FormatReport) {
			if r.MissingFields["messages"]["provider"] == nil {
				t.Errorf("missing fields = %v", r.MissingFields)
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := layout{t.TempDir()}
			buildFixture(t, l.dir)
			tt.setup(t, reopen(t, l.db("kompass")))
			r, err := l.adapter().CheckFormat(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if r.Harness != "crush" {
				t.Errorf("harness = %q", r.Harness)
			}
			tt.check(t, r)
		})
	}
}
