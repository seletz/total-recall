package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
)

// linkSources turns the archive of e into one from before #554: an
// account dir links to the projects dir, and the sources were also read
// through it. Every second source gets one more event and meta record
// read through the link. It returns how many.
func (e *testEnv) linkSources(t *testing.T) int {
	t.Helper()
	account := filepath.Join(e.dir, "konten", "arbeit", "projects")
	if err := os.MkdirAll(filepath.Dir(account), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(e.projects, account); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(config.Options{ConfigFile: e.configPath, Home: e.dir, Getenv: func(string) string { return "" },
		Hostname: func() (string, error) { return "host-a", nil }})
	if err != nil {
		t.Fatal(err)
	}
	st, err := ops.OpenWrite(cfg, logfile.New(e.log, func() time.Time { return e.now }))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	srcs, err := st.Sources(t.Context(), "claude")
	if err != nil || len(srcs) == 0 {
		t.Fatalf("sources = %v, %v", srcs, err)
	}
	for _, s := range srcs {
		path := strings.Replace(s.Path, e.projects, account, 1)
		id := "claude:linked-" + filepath.Base(path)
		if _, err := st.WriteBatchOpts(t.Context(), store.SourceState{Path: path, Harness: "claude", Offset: 1, Size: 1},
			[]model.Session{{ID: "claude:linked", Harness: "claude"}},
			[]model.Event{{ID: id, SessionID: "claude:linked", TS: e.now, Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, Text: "hallo", SourcePath: path}},
			store.WriteOptions{Meta: []model.Meta{{ID: id + "-m", SessionID: "claude:linked", Type: "mode", SourcePath: path, Raw: "{}"}}}); err != nil {
			t.Fatal(err)
		}
	}
	return len(srcs)
}

// TestMaintenanceMergeLinkedSources covers #558 from the command line:
// doctor names the number, the dry run changes nothing, the run merges
// after a backup and loses nothing, a second one has nothing to do.
func TestMaintenanceMergeLinkedSources(t *testing.T) {
	t.Parallel()
	e := newTestEnv(t)
	e.mustRun(t, "ingest", "--all")
	if out := e.mustRun(t, "doctor"); strings.Contains(out, "linked") {
		t.Errorf("doctor names linked sources without any:\n%s", out)
	}
	n := e.linkSources(t)
	events, meta := e.count(t, "SELECT count(*) FROM events"), e.count(t, "SELECT count(*) FROM session_meta")
	sources := e.count(t, "SELECT count(*) FROM sources")

	// doctor: a hint, the exit code stays 0.
	doctor := func() int {
		return decode[[]DoctorReportJSON](t, e.mustRun(t, "doctor", "--json"))[0].LinkedSources
	}
	if got := doctor(); got != n {
		t.Errorf("doctor linked_sources = %d, want %d", got, n)
	}
	if out := e.mustRun(t, "doctor"); !strings.Contains(out, "maintenance --merge-linked-sources") {
		t.Errorf("doctor does not name the step:\n%s", out)
	}

	run := func(args ...string) MergeLinkedJSON {
		t.Helper()
		return decode[MergeLinkedJSON](t, e.mustRun(t, append([]string{"maintenance", "--merge-linked-sources", "--json"}, args...)...))
	}
	dry := run("--dry-run")
	if !dry.DryRun || dry.Backup != "" || dry.Sources != n || dry.Events != int64(n) || dry.Meta != int64(n) || dry.Kept != 0 {
		t.Errorf("dry run = %+v", dry)
	}
	if ents, _ := os.ReadDir(e.backups); len(ents) != 0 || e.count(t, "SELECT count(*) FROM sources") != sources {
		t.Error("the dry run wrote something")
	}
	if out := e.mustRun(t, "maintenance", "--merge-linked-sources", "--dry-run"); !strings.Contains(out, "would be merged") {
		t.Errorf("dry run text:\n%s", out)
	}

	res := run()
	if res.DryRun || res.Backup == "" || res.Sources != n || res.Events != int64(n) || res.Meta != int64(n) || res.DB != e.db {
		t.Errorf("merge = %+v", res)
	}
	if _, err := os.Stat(string(res.Backup)); err != nil {
		t.Errorf("no backup: %v", err)
	}
	if e.count(t, "SELECT count(*) FROM events") != events || e.count(t, "SELECT count(*) FROM session_meta") != meta ||
		e.count(t, "SELECT count(*) FROM sources") != sources-n {
		t.Error("events or meta records lost, or the sources not merged")
	}
	if !strings.Contains(e.logText(t), "merging") {
		t.Errorf("log:\n%s", e.logText(t))
	}
	if got := doctor(); got != 0 {
		t.Errorf("doctor after the merge = %d", got)
	}

	// Nothing to do: no backup either.
	again := run()
	if again.Sources != 0 || again.Backup != "" {
		t.Errorf("second run = %+v", again)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(e.mustRun(t, "maintenance", "--merge-linked-sources", "--json")), &raw); err != nil || raw["backup"] != nil {
		t.Errorf("backup without a run = %v, %v", raw["backup"], err)
	}
	if out := e.mustRun(t, "maintenance", "--merge-linked-sources"); !strings.Contains(out, "no linked sources") {
		t.Errorf("second run text:\n%s", out)
	}

	for _, args := range [][]string{{"--page-size", "8192"}, {"--prune-tenant-exits", "1"}} {
		r := e.run(t, "", append([]string{"maintenance", "--merge-linked-sources"}, args...)...)
		if r.code == 0 || !strings.Contains(r.stderr, "cannot be combined") {
			t.Errorf("%v = %+v", args, r)
		}
	}
}
