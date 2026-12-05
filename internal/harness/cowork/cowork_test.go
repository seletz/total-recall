package cowork

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/harnesstest"
	"github.com/seletz/total-recall/internal/model"
)

const (
	fixtures = "testdata/sessions"
	org      = fixtures + "/0a0a0000-0000-4000-8000-00000000000a/0b0b0000-0000-4000-8000-00000000000b"
	main1    = "5e550000-0000-4000-8000-000000000001"
	ditto    = "5e550000-0000-4000-8000-000000000003"
)

// Interfaces the adapter promises: reindex --actors, input kinds and tool
// inputs follow Claude Code's rules; ingest of a single file finds it.
var (
	_ harness.Reclassifier = (*Adapter)(nil)
	_ harness.InputKinder  = (*Adapter)(nil)
	_ harness.ToolInputer  = (*Adapter)(nil)
)

func TestConformance(t *testing.T) {
	harnesstest.Run(t, func(dir string) harness.Adapter { return New(dir) }, fixtures)
}

func parseAll(t *testing.T, a *Adapter) []model.Record {
	t.Helper()
	srcs, err := a.Sources()
	if err != nil {
		t.Fatal(err)
	}
	var recs []model.Record
	for _, p := range srcs {
		if _, err := a.Parse(context.Background(), p, 0, func(r model.Record) error {
			recs = append(recs, r)
			return nil
		}); err != nil {
			t.Fatalf("Parse %s: %v", p, err)
		}
	}
	return recs
}

// TestSources: the transcripts of every session with a metadata file,
// subagents included, ditto sessions below agent/ too. A session that ran
// in the cloud (metadata only), a directory without metadata and the
// skills plugin next to the accounts yield nothing; a missing or unset
// directory no sources.
func TestSources(t *testing.T) {
	abs, err := filepath.Abs(org)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, dir string
		want      []string
	}{
		{"fixtures", fixtures, []string{
			filepath.Join(abs, "agent", "local_ditto_d0000000-0000-4000-8000-000000000003", ".claude", "projects", "-sessions-quiet-hill", ditto+".jsonl"),
			filepath.Join(abs, "local_c0000000-0000-4000-8000-000000000001", ".claude", "projects", "-sessions-kind-wind", main1+".jsonl"),
			filepath.Join(abs, "local_c0000000-0000-4000-8000-000000000001", ".claude", "projects", "-sessions-kind-wind", main1, "subagents", "agent-a0000000000000001.jsonl"),
		}},
		{"missing dir", filepath.Join(t.TempDir(), "nothing"), nil},
		{"no dir", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := New(tc.dir).Sources()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("Sources =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

// TestParse: the sessions carry the harness cowork; the main session
// takes the title Claude Desktop shows, its subagent keeps none; the
// transcript's own facts (model, times) stay as the transcript has them.
func TestParse(t *testing.T) {
	recs := parseAll(t, New(fixtures))
	type sess struct {
		name, model string
		events      int
	}
	got := map[string]*sess{}
	for _, r := range recs {
		if r.Session.Harness != HarnessName {
			t.Errorf("session %s harness %q", r.Session.ID, r.Session.Harness)
		}
		s := got[r.Session.ID]
		if s == nil {
			s = &sess{}
			got[r.Session.ID] = s
		}
		if r.Session.Name != "" {
			s.name = r.Session.Name
		}
		if r.Session.Model != "" {
			s.model = r.Session.Model
		}
		s.events += len(r.Events)
		for _, e := range r.Events {
			if !strings.HasPrefix(e.ID, "cowork:") {
				t.Errorf("event ID %q", e.ID)
			}
		}
	}
	want := map[string]sess{
		"cowork:" + main1:                {"Fahrtenbuch auswerten", "test-model", 5},
		"cowork:agent-a0000000000000001": {"", "test-model", 2},
		"cowork:" + ditto:                {"Kompass einrichten", "test-model", 5},
	}
	if len(got) != len(want) {
		t.Errorf("%d sessions, want %d", len(got), len(want))
	}
	for id, w := range want {
		g := got[id]
		if g == nil || *g != w {
			t.Errorf("%s = %+v, want %+v", id, g, w)
		}
	}
}

// TestParseNeverCarriesPrivateMetadata: the metadata holds the system
// prompt, the first message, the account name and the e-mail address;
// none of them reaches a record.
func TestParseNeverCarriesPrivateMetadata(t *testing.T) {
	b, err := json.Marshal(parseAll(t, New(fixtures)))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"SYSTEM-PROMPT-SENTINEL", "INITIAL-MESSAGE-SENTINEL", "ACCOUNT-NAME-SENTINEL", "mara@example.invalid", "claude-test-alias"} {
		if strings.Contains(string(b), s) {
			t.Errorf("records carry %q", s)
		}
	}
}

func TestOwns(t *testing.T) {
	a := New(fixtures)
	abs, _ := filepath.Abs(org)
	for _, tc := range []struct {
		path string
		want bool
	}{
		{filepath.Join(abs, "local_c0000000-0000-4000-8000-000000000001", ".claude", "projects", "-sessions-kind-wind", main1+".jsonl"), true},
		{filepath.Join(org, "local_c0000000-0000-4000-8000-000000000001.json"), false},
		{"/home/mara/.claude/projects/-w-kompass/" + main1 + ".jsonl", false},
	} {
		if got := a.Owns(tc.path); got != tc.want {
			t.Errorf("Owns(%s) = %v, want %v", tc.path, got, tc.want)
		}
	}
	if New("").Owns("/x/y.jsonl") {
		t.Error("an adapter without directory owns nothing")
	}
}

func TestDefaultDir(t *testing.T) {
	for _, tc := range []struct{ goos, home, appData, want string }{
		{"darwin", "/Users/mara", "", "/Users/mara/Library/Application Support/Claude/local-agent-mode-sessions"},
		{"windows", "/home/mara", "/appdata", "/appdata/Claude/local-agent-mode-sessions"},
		{"windows", "/home/mara", "", "/home/mara/AppData/Roaming/Claude/local-agent-mode-sessions"},
		{"linux", "/home/mara", "", ""},
	} {
		if got := DefaultDir(tc.goos, tc.home, tc.appData); filepath.ToSlash(got) != tc.want {
			t.Errorf("DefaultDir(%s) = %q, want %q", tc.goos, got, tc.want)
		}
	}
}

func TestSessionDir(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"/d/a/o/local_x/.claude/projects/k/s.jsonl", "/d/a/o/local_x"},
		{"/d/a/o/agent/local_ditto_y/.claude/projects/k/s/subagents/agent-1.jsonl", "/d/a/o/agent/local_ditto_y"},
		{"/home/mara/.claude/projects/k/s.jsonl", ""},
	} {
		if got := filepath.ToSlash(sessionDir(filepath.FromSlash(tc.path))); got != tc.want {
			t.Errorf("sessionDir(%s) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// TestParseProjectFromSelectedFolder: the working directory of a session
// and its subagents is the folder the user connected in Claude Desktop
// (userSelectedFolders), never the path inside the VM (/sessions/<name>,
// …/local_<id>/outputs); without a folder the session has none (#497).
func TestParseProjectFromSelectedFolder(t *testing.T) {
	cwds := map[string]map[string]bool{}
	for _, r := range parseAll(t, New(fixtures)) {
		if cwds[r.Session.ID] == nil {
			cwds[r.Session.ID] = map[string]bool{}
		}
		cwds[r.Session.ID][r.Session.Cwd] = true
	}
	for _, tc := range []struct{ session, want string }{
		{"cowork:" + main1, "/home/mara/src/fahrtenbuch"},
		{"cowork:agent-a0000000000000001", "/home/mara/src/fahrtenbuch"},
		{"cowork:" + ditto, ""},
	} {
		got := cwds[tc.session]
		if len(got) != 1 || !got[tc.want] {
			t.Errorf("%s: cwds %v, want only %q", tc.session, got, tc.want)
		}
	}
}

func TestSelectedFolder(t *testing.T) {
	for _, tc := range []struct {
		name    string
		folders []string
		want    string
	}{
		{"one folder", []string{"/home/mara/src/kompass"}, "/home/mara/src/kompass"},
		{"first of several", []string{"/home/mara/src/kompass", "/home/mara/notes"}, "/home/mara/src/kompass"},
		{"none", nil, ""},
		{"VM path is no project", []string{"/sessions/kind-wind"}, ""},
		{"session outputs are no project", []string{"/home/mara/Library/Application Support/Claude/local-agent-mode-sessions/a/o/local_x/outputs"}, ""},
		{"relative path is no project", []string{"src/kompass"}, ""},
		{"trailing slash", []string{"/home/mara/src/kompass/"}, "/home/mara/src/kompass"},
	} {
		if got := (meta{Folders: tc.folders}).folder(); got != tc.want {
			t.Errorf("%s: folder = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestCheckFormat: doctor --harness cowork checks Cowork's transcripts
// with the rules of Claude Code, under the name cowork; the fixtures hold
// nothing unexpected.
func TestCheckFormat(t *testing.T) {
	var _ harness.FormatChecker = (*Adapter)(nil)
	r, err := New(fixtures).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Harness != HarnessName || r.Sources != 3 || r.Lines == 0 || !r.Clean() {
		t.Errorf("report = %+v", r)
	}
}

// TestCount: the sessions with a metadata file, and those of them with a
// local transcript (the rest ran in the cloud).
func TestCount(t *testing.T) {
	for _, tc := range []struct {
		dir               string
		sessions, transcr int
	}{
		{fixtures, 3, 2},
		{filepath.Join(t.TempDir(), "none"), 0, 0},
		{"", 0, 0},
	} {
		s, l, err := New(tc.dir).Count()
		if err != nil || s != tc.sessions || l != tc.transcr {
			t.Errorf("Count(%q) = %d, %d, %v; want %d, %d", tc.dir, s, l, err, tc.sessions, tc.transcr)
		}
	}
}
