package opencode

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/opencode/opencodedb"
)

func TestCheckFormat(t *testing.T) {
	tests := []struct {
		name  string
		setup func(f *fixture)
		check func(t *testing.T, r harness.FormatReport)
	}{
		{
			name: "clean",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_u", "user", 1, t0+10, 0, userData(t0+10, "eins"))
				f.message("ses_a", "msg_a", "assistant", 2, t0+20, t0+30, assistantData(t0+20, t0+30, nil))
				f.part("ses_a", "msg_a", 0, "text", "", t0+21, 0, map[string]any{"type": "text", "text": "zwei"})
				f.message("ses_a", "msg_i", "idle", 3, t0+31, 0, map[string]any{"time": map[string]any{"created": t0 + 31}, "outcome": "succeeded"})
			},
			check: func(t *testing.T, r harness.FormatReport) {
				if !r.Clean() {
					t.Errorf("not clean: %+v", r)
				}
				if r.Sources != 1 || r.Lines != 4 {
					t.Errorf("sources %d, lines %d; want 1, 4", r.Sources, r.Lines)
				}
				if len(r.Versions) != 1 || r.Versions[0].Version != "2.4.3" || r.Versions[0].Count != 1 {
					t.Errorf("versions = %+v", r.Versions)
				}
			},
		},
		{
			name: "unknown message, part and tool state",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_h", "hologram", 1, t0+10, 0, map[string]any{"time": map[string]any{"created": t0 + 10}})
				f.message("ses_a", "msg_a", "assistant", 2, t0+20, t0+30, assistantData(t0+20, t0+30, []any{
					map[string]any{"type": "sketch"},
					map[string]any{"type": "tool", "id": "c", "name": "bash", "state": map[string]any{"status": "paused"}},
				}))
				f.part("ses_a", "msg_a", 0, "diagram", "", t0+21, 0, map[string]any{"type": "diagram"})
			},
			check: func(t *testing.T, r harness.FormatReport) {
				for _, k := range []string{"hologram"} {
					if r.UnknownRecordTypes[k] == nil {
						t.Errorf("unknown record type %q not reported: %v", k, r.UnknownRecordTypes)
					}
				}
				for _, k := range []string{"assistant/sketch", "assistant/diagram", "tool/paused"} {
					if r.UnknownBlockTypes[k] == nil {
						t.Errorf("unknown block %q not reported: %v", k, r.UnknownBlockTypes)
					}
				}
			},
		},
		{
			name: "missing fields and malformed rows",
			setup: func(f *fixture) {
				f.message("ses_a", "msg_u", "user", 1, t0+10, 0, map[string]any{"time": map[string]any{"created": t0 + 10}})
				f.exec(`INSERT INTO session_message VALUES ('msg_bad', 'ses_a', 'user', 2, ?, ?, 'nicht json')`, t0+20, t0+20)
			},
			check: func(t *testing.T, r harness.FormatReport) {
				if r.MissingFields["user"]["text"] == nil {
					t.Errorf("missing user.text not reported: %v", r.MissingFields)
				}
				if r.Malformed.Count != 1 {
					t.Errorf("malformed = %+v", r.Malformed)
				}
			},
		},
		{
			name: "newer schema",
			setup: func(f *fixture) {
				f.exec(`INSERT INTO "migration" VALUES ('20991231000000_zukunft', ?)`, t0)
			},
			check: func(t *testing.T, r harness.FormatReport) {
				if r.UnknownRecordTypes["migration/20991231000000_zukunft"] == nil {
					t.Errorf("newer migration not reported: %v", r.UnknownRecordTypes)
				}
			},
		},
		{
			name: "missing table",
			setup: func(f *fixture) {
				f.exec(`DROP TABLE session_part`)
			},
			check: func(t *testing.T, r harness.FormatReport) {
				if r.MissingFields["schema"]["session_part"] == nil {
					t.Errorf("missing table not reported: %v", r.MissingFields)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.session(fxSession{ID: "ses_a", Created: t0})
			tt.setup(f)
			r, err := New(f.path).CheckFormat(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if r.Harness != "opencode" {
				t.Errorf("harness = %q", r.Harness)
			}
			tt.check(t, r)
		})
	}
}

func TestCheckFormatNoDatabase(t *testing.T) {
	r, err := New(filepath.Join(t.TempDir(), "opencode.db")).CheckFormat(context.Background())
	if err != nil || r.Sources != 0 || !r.Clean() {
		t.Errorf("report %+v, err %v", r, err)
	}
}

func TestLatestMigrationMatchesFixtures(t *testing.T) {
	if LatestMigration != opencodedb.LatestMigration {
		t.Errorf("LatestMigration %q, opencodedb writes %q", LatestMigration, opencodedb.LatestMigration)
	}
}
