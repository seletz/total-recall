package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/store"
)

const testToken = "tok-host-a-0123456789"

// centralFor starts a TLS receiver for a fresh central archive that
// knows host-a's token, counts its requests and returns the archive.
func centralFor(t *testing.T) (*httptest.Server, *store.Store, *atomic.Int64) {
	t.Helper()
	cs, err := store.Open(filepath.Join(t.TempDir(), "central.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	srv := &central.Server{Store: cs, Hosts: func() central.Hosts { return central.Hosts{central.HashToken(testToken): "host-a"} }}
	var n atomic.Int64
	h := srv.Handler()
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	return ts, cs, &n
}

// withCentral appends a [central] table to the test config: url, the
// receiver's certificate as CA and a token file with mode.
func (e *testEnv) withCentral(t *testing.T, ts *httptest.Server, push string, mode os.FileMode) {
	t.Helper()
	ca := filepath.Join(e.dir, "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ts.Certificate().Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	tok := filepath.Join(e.dir, "central.token")
	if err := os.WriteFile(tok, []byte(testToken+"\n"), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(tok, mode); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(e.configPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := fmt.Fprintf(f, "\n[central]\nurl = %q\ntoken_file = %q\nca = %q\npush = %q\n", ts.URL, tok, ca, push); err != nil {
		t.Fatal(err)
	}
}

func centralEvents(t *testing.T, cs *store.Store) int {
	t.Helper()
	st, err := cs.Stats(context.Background(), store.StatsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	return st.Total.Human + st.Total.Agent
}

// TestPushCommand: push delivers the archive over HTTPS with the token
// file and the CA from the config, a second push only says hello; the
// central archive holds what the local one has.
func TestPushCommand(t *testing.T) {
	e := newTestEnv(t)
	e.mustRun(t, "ingest", "--all")
	ts, cs, _ := centralFor(t)
	e.withCentral(t, ts, "manual", 0o600)
	r := e.runCtx(context.Background(), "sync", "push", "--json")
	if r.code != 0 {
		t.Fatalf("push: exit %d\n%s", r.code, r.stderr)
	}
	out := decode[PushJSON](t, r.stdout)
	local := e.count(t, "SELECT count(*) FROM events WHERE actor IN ('human', 'agent', 'peer', 'automation')")
	if out.Summary.Events != e.count(t, "SELECT count(*) FROM events") || out.AckedEvents == 0 {
		t.Errorf("summary = %+v", out)
	}
	if got := centralEvents(t, cs); got == 0 || got > local {
		t.Errorf("central = %d events, local %d", got, local)
	}
	r = e.runCtx(context.Background(), "sync", "push", "--json")
	if r.code != 0 {
		t.Fatalf("second push: exit %d\n%s", r.code, r.stderr)
	}
	if out := decode[PushJSON](t, r.stdout); out.Summary.Events != 0 || out.Summary.Changesets != 1 {
		t.Errorf("second push = %+v, want one empty changeset", out.Summary)
	}
	if strings.Contains(e.logText(t), testToken) {
		t.Error("the token is in the log")
	}
}

// TestPushRefusals: push needs the feature, a mode, a private token
// file; none of the errors shows the token.
func TestPushRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, exp, push string
		mode            os.FileMode
		want            string
	}{
		{"feature off", "", "manual", 0o600, "experimental"},
		{"push off", "sync", "off", 0o600, "live sync is off"},
		{"token readable by others", "sync", "manual", 0o644, "chmod 600"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.mustRun(t, "ingest", "--all")
			ts, _, n := centralFor(t)
			e.withCentral(t, ts, tc.push, tc.mode)
			r := e.runCtx(context.Background(), tc.exp, "push")
			if r.code == 0 || !strings.Contains(r.stderr, tc.want) {
				t.Errorf("exit %d, stderr %q, want %q", r.code, r.stderr, tc.want)
			}
			if strings.Contains(r.stderr+r.stdout+e.logText(t), testToken) {
				t.Error("the token is shown")
			}
			if n.Load() != 0 {
				t.Errorf("%d requests to the receiver", n.Load())
			}
		})
	}
}

// TestPushFileTransport: push --to DIR writes changeset files that
// receive import reads into another archive, twice without harm.
func TestPushFileTransport(t *testing.T) {
	e := newTestEnv(t)
	e.mustRun(t, "ingest", "--all")
	dir := filepath.Join(e.dir, "outbox")
	if r := e.runCtx(context.Background(), "sync", "push", "--to", dir); r.code != 0 {
		t.Fatalf("push --to: exit %d\n%s", r.code, r.stderr)
	}
	files, err := central.ChangesetFiles(dir)
	if err != nil || len(files) == 0 {
		t.Fatalf("files = %v, %v", files, err)
	}
	cdb := filepath.Join(e.dir, "central", "archive.db")
	for range 2 {
		r := e.runCtx(context.Background(), "sync", "--db", cdb, "receive", "import", "--json", dir)
		if r.code != 0 {
			t.Fatalf("receive import: exit %d\n%s", r.code, r.stderr)
		}
	}
	cs, err := store.Open(cdb)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	cst, err := cs.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n, want := cst.Events, e.count(t, "SELECT count(*) FROM events"); n != want {
		t.Errorf("central events = %d, want %d", n, want)
	}
	if r := e.runCtx(context.Background(), "sync", "--db", cdb, "receive", "import", "--host", "host-b", dir); r.code == 0 {
		t.Error("files of host-a accepted as host-b")
	}
}

// hookChild runs the detached child of a Stop hook as the parent would
// start it.
func (e *testEnv) hookChild(t *testing.T, exp string) result {
	t.Helper()
	pf := filepath.Join(t.TempDir(), "payload.json")
	if err := os.WriteFile(pf, []byte(e.hookPayload(t, "Stop")), 0o600); err != nil {
		t.Fatal(err)
	}
	return e.runCtx(context.Background(), exp, "--config", e.configPath, "ingest", "--hook", "--detached-child", "--hook-payload", pf)
}

// TestHookPush: the detached child of a hook pushes after the ingest
// only with the feature on and push = "hook"; otherwise there is no
// request and no push lock or state file. A receiver that is down never
// fails the hook: the error is logged, and the next hook waits for the
// backoff.
func TestHookPush(t *testing.T) {
	pushFiles := func(e *testEnv) []string {
		var out []string
		for _, pat := range []string{filepath.Join(filepath.Dir(e.db), "push-*"), filepath.Join(filepath.Dir(e.db), "locks", "push-*")} {
			m, _ := filepath.Glob(pat)
			out = append(out, m...)
		}
		return out
	}
	for _, tc := range []struct {
		name, exp, push string
		pushed          bool
	}{
		{"feature off", "", "hook", false},
		{"manual", "sync", "manual", false},
		{"off", "sync", "off", false},
		{"hook", "sync", "hook", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			ts, cs, n := centralFor(t)
			e.withCentral(t, ts, tc.push, 0o600)
			if r := e.hookChild(t, tc.exp); r.code != 0 || r.stdout != "" {
				t.Fatalf("hook = %+v", r)
			}
			if e.count(t, "SELECT count(*) FROM events") == 0 {
				t.Fatal("the hook ingested nothing")
			}
			if tc.pushed {
				if centralEvents(t, cs) == 0 {
					t.Error("nothing pushed")
				}
				return
			}
			if n.Load() != 0 || len(pushFiles(e)) != 0 {
				t.Errorf("%d requests, files %v; want none", n.Load(), pushFiles(e))
			}
			if c := e.count(t, "SELECT count(*) FROM push_state"); c != 0 {
				t.Errorf("%d push_state rows; want none", c)
			}
		})
	}

	t.Run("receiver down", func(t *testing.T) {
		e := newTestEnv(t)
		ts, _, n := centralFor(t)
		e.withCentral(t, ts, "hook", 0o600)
		ts.Close()
		if r := e.hookChild(t, "sync"); r.code != 0 {
			t.Fatalf("hook exit %d", r.code)
		}
		log := e.logText(t)
		if !strings.Contains(log, "push") || !strings.Contains(log, "ERROR") {
			t.Errorf("log = %s", log)
		}
		if r := e.hookChild(t, "sync"); r.code != 0 {
			t.Fatalf("second hook exit %d", r.code)
		}
		if !strings.Contains(e.logText(t), "waiting after failed pushes") {
			t.Errorf("second hook did not wait: %s", e.logText(t))
		}
		if strings.Contains(e.logText(t), testToken) {
			t.Error("the token is in the log")
		}
		_ = n
	})
}

// TestReceiveImportCentralRules: --redact applies the central [redact]
// rules on top of the host's, --refuse-binary is accepted; the counts
// come out in --json.
func TestReceiveImportCentralRules(t *testing.T) {
	e := newTestEnv(t)
	e.mustRun(t, "ingest", "--all")
	dir := filepath.Join(e.dir, "outbox")
	if r := e.runCtx(context.Background(), "sync", "push", "--to", dir); r.code != 0 {
		t.Fatalf("push --to: %+v", r)
	}
	// The central host's rules mask what the sender let through.
	f, err := os.OpenFile(e.configPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\n[redact]\nextra_patterns = [\"(?i)release notes\"]\n")
	_ = f.Close()
	cdb := filepath.Join(e.dir, "central", "archive.db")
	r := e.runCtx(context.Background(), "sync", "--db", cdb, "receive", "import", "--redact", "--refuse-binary", "--json", dir)
	if r.code != 0 {
		t.Fatalf("receive import: %+v", r)
	}
	out := decode[ReceiveImportJSON](t, r.stdout)
	if out.Received.Redacted == 0 {
		t.Errorf("nothing redacted: %+v", out.Received)
	}
	cs, err := store.OpenReadOnly(cdb)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	hits, err := cs.Search(context.Background(), `"release notes"`, store.SearchFilter{})
	if err != nil || len(hits) != 0 {
		t.Errorf("search after central redaction = %d hits, %v", len(hits), err)
	}
}

// TestPushTakesOverLegacyState: the state file of a push before schema
// v13 is taken over into the archive; a failed push leaves the file, the
// first successful one removes it, and nothing is delivered twice.
func TestPushTakesOverLegacyState(t *testing.T) {
	e := newTestEnv(t)
	e.mustRun(t, "ingest", "--all")
	ts, cs, n := centralFor(t)
	e.withCentral(t, ts, "manual", 0o600)
	if r := e.runCtx(context.Background(), "sync", "push"); r.code != 0 {
		t.Fatalf("push: %+v", r)
	}
	// Move the position out of the archive into a file, as a push before
	// v13 kept it.
	st, err := store.OpenReadOnly(e.db)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := st.Archive(context.Background())
	rec, ok, err := st.PushState(context.Background(), ts.URL)
	_ = st.Close()
	if err != nil || !ok || rec.Sync.Events == 0 {
		t.Fatalf("push state = %+v, %v, %v", rec, ok, err)
	}
	legacy := central.StatePath(filepath.Dir(e.db), a.ID, ts.URL)
	b, _ := json.Marshal(rec)
	if err := os.WriteFile(legacy, b, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", e.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM push_state"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	before := centralEvents(t, cs)

	// The receiver refuses the token: the file stays.
	tok := filepath.Join(e.dir, "central.token")
	if err := os.WriteFile(tok, []byte("wrong-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := e.runCtx(context.Background(), "sync", "push"); r.code == 0 {
		t.Fatal("push with a wrong token succeeded")
	}
	if _, err := os.Stat(legacy); err != nil {
		t.Fatalf("legacy file gone after a failed push: %v", err)
	}
	if err := os.WriteFile(tok, []byte(testToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	requests := n.Load()
	r := e.runCtx(context.Background(), "sync", "push", "--json")
	if r.code != 0 {
		t.Fatalf("push: %+v", r)
	}
	if out := decode[PushJSON](t, r.stdout); out.Summary.Events != 0 || out.AckedEvents != rec.Sync.Events {
		t.Errorf("summary = %+v, want nothing sent again from position %d", out, rec.Sync.Events)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Errorf("legacy file still there: %v", err)
	}
	if got := centralEvents(t, cs); got != before || n.Load() == requests {
		t.Errorf("central events %d -> %d, %d requests", before, got, n.Load()-requests)
	}
	if c := e.count(t, "SELECT count(*) FROM push_state"); c != 1 {
		t.Errorf("push_state rows = %d", c)
	}
}
