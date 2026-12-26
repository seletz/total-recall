package cli

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

// twoClones is an archive with two clones of one repository.
func twoClones(t *testing.T) string {
	t.Helper()
	db := filepath.Join(t.TempDir(), "a.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	at := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	for i, dir := range []string{"/home/mara/src/wetterwarte", "/home/mara/work/wetterwarte"} {
		id := string(rune('a' + i))
		s := model.Session{ID: "claude:" + id, Harness: "claude", NativeID: id, Cwd: dir, GitRoot: dir,
			GitRemoteURL: "https://git.invalid/mara/wetterwarte", StartedAt: at.AddDate(0, 0, -i)}
		e := model.Event{ID: s.ID + "-1", SessionID: s.ID, TS: s.StartedAt, Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, Text: "Kalibriere den Regensensor."}
		if err := st.WriteBatch(context.Background(), store.SourceState{Path: "/x/" + id, Harness: "claude"}, []model.Session{s}, []model.Event{e}); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

const joinRule = "[[project]]\nname = \"wetterwarte\"\nmatch = [\"https://git.invalid/mara/wetterwarte\"]\n"

func TestDoctorSplitRemote(t *testing.T) {
	t.Parallel()
	db := twoClones(t)
	for _, tt := range []struct {
		name, config string
		args         []string
		hint         bool
	}{
		{name: "two projects", hint: true},
		{name: "whatever the window", args: []string{"--days", "0"}, hint: true},
		{name: "json", args: []string{"--json"}, hint: true},
		{name: "joined", config: "\n" + joinRule},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.home = "/home/mara"
			appendConfig(t, e, tt.config)
			r := e.run(t, "", append([]string{"--db", db, "doctor"}, tt.args...)...)
			if r.code != 0 {
				t.Fatalf("exit %d, want 0 (a hint is no finding)\n%s%s", r.code, r.stdout, r.stderr)
			}
			isJSON := len(tt.args) > 0 && tt.args[0] == "--json"
			text := r.stdout
			if isJSON {
				text = r.stderr
			}
			if got := strings.Contains(text, "src/wetterwarte, work/wetterwarte"); got != tt.hint {
				t.Errorf("hint = %v:\n%s", got, text)
			}
			if tt.hint && !strings.Contains(text, joinRule) {
				t.Errorf("the rule is not there to paste:\n%s", text)
			}
			if !isJSON {
				return
			}
			var reports []DoctorReportJSON
			if err := json.Unmarshal([]byte(r.stdout), &reports); err != nil || len(reports) == 0 {
				t.Fatalf("stdout: %v\n%s", err, r.stdout)
			}
			got := reports[0].SplitRemotes
			if len(got) != 1 || got[0].Rule != joinRule || len(got[0].Projects) != 2 || got[0].Extends != "" || got[0].Projects[1].Keys[0] != "/home/mara/work/wetterwarte" {
				t.Errorf("split_remotes = %+v", got)
			}
		})
	}
}

func TestHandoffSameRemote(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	e.home = "/home/mara"
	db := twoClones(t)
	out := e.mustRun(t, "handoff", "src/wetterwarte", "--db", db)
	if !strings.Contains(out, "work/wetterwarte (1 session)") || !strings.Contains(out, joinRule) {
		t.Errorf("document:\n%s", out)
	}
	h := decode[HandoffJSON](t, e.mustRun(t, "handoff", "src/wetterwarte", "--db", db, "--json"))
	s := h.SameRemote
	if s == nil || s.Rule != joinRule || len(s.Others) != 1 || s.Others[0].Project != "work/wetterwarte" || s.Others[0].Sessions != 1 {
		t.Errorf("same_remote = %+v", s)
	}
}
