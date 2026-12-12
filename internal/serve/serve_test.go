package serve

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/demo"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

func TestMain(m *testing.M) { os.Exit(fixturedb.DemoMain(m)) }

// demoCopy copies the demo archive to a temp dir and opens it read-only,
// for tests that change or replace the file.
func demoCopy(t *testing.T) (*store.Store, string) {
	t.Helper()
	_, src := fixturedb.Demo(t)
	path := filepath.Join(t.TempDir(), "archive.db")
	copyFile(t, src, path)
	st, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, path
}

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+src+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.Exec("VACUUM INTO ?", dst); err != nil {
		t.Fatal(err)
	}
}

func newServer(st *store.Store, tenants bool) *Server {
	return New(Options{Store: st, Version: "1.17.0", Timezone: "Europe/Berlin", DayStart: "04:00",
		Tenants: func() bool { return tenants }, ConfigHash: testConfigHash})
}

// testConfigHash stands for config.APIHash in the tests of the server.
const testConfigHash = "5f6c0e0d8a1b3c2d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5"

// get sends a request to h and returns the status, the headers and the
// body.
func get(t *testing.T, h http.Handler, method, target string) (int, http.Header, []byte) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec.Code, rec.Header(), rec.Body.Bytes()
}

func decodeError(t *testing.T, body []byte) Error {
	t.Helper()
	var e struct {
		Error *Error `json:"error"`
	}
	if err := json.Unmarshal(body, &e); err != nil || e.Error == nil {
		t.Fatalf("no error object: %s (%v)", body, err)
	}
	return *e.Error
}

// TestHealth: the fields of health on the demo archive; features names
// tenants only when tenants are configured.
func TestHealth(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	rev, err := st.Revision(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, tenants := range []bool{false, true} {
		code, hdr, body := get(t, newServer(st, tenants).Handler(), http.MethodGet, HealthPath)
		if code != http.StatusOK || hdr.Get("Content-Type") != "application/json" {
			t.Fatalf("health = %d %s: %s", code, hdr.Get("Content-Type"), body)
		}
		var h Health
		if err := json.Unmarshal(body, &h); err != nil {
			t.Fatal(err)
		}
		want := Health{Status: "ok", Protocol: 1, Version: "1.17.0", Schema: store.LatestSchemaVersion(), ArchiveID: demo.ArchiveID,
			Revision: rev.Revision, Timezone: "Europe/Berlin", DayStart: "04:00", Features: []string{FeatureChanges}, ConfigHash: testConfigHash}
		if tenants {
			want.Features = []string{FeatureChanges, FeatureTenants}
		}
		if h.Revision == 0 || !slices.Equal(h.Features, want.Features) {
			t.Errorf("health = %+v, want %+v", h, want)
		}
		h.Features, want.Features = nil, nil
		if fmt.Sprint(h) != fmt.Sprint(want) {
			t.Errorf("health = %+v, want %+v", h, want)
		}
		// Every field is there, features as a list even when empty.
		var raw map[string]json.RawMessage
		_ = json.Unmarshal(body, &raw)
		for _, k := range []string{"status", "protocol", "version", "schema", "archive_id", "revision", "timezone", "day_start", "features", "config_hash"} {
			if _, ok := raw[k]; !ok {
				t.Errorf("health lacks %s: %s", k, body)
			}
		}
		// changes is always there: a reader can collect the removes of a
		// tenant the configuration no longer has.
		if !tenants && strings.Join(strings.Fields(string(raw["features"])), "") != `["changes"]` {
			t.Errorf("features = %s, want [\"changes\"]", raw["features"])
		}
	}
}

// TestErrors: unknown paths and methods answer the error object with the
// status of its kind; HEAD answers without a body.
func TestErrors(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	h := newServer(st, false).Handler()
	for _, tc := range []struct {
		method, target string
		status         int
		kind           Kind
	}{
		{http.MethodGet, "/v1/nope", 404, KindNotFound},
		{http.MethodGet, "/", 404, KindNotFound},
		{http.MethodGet, "/v2/health", 404, KindNotFound},
		{http.MethodPost, HealthPath, 405, KindMethod},
		{http.MethodDelete, HealthPath, 405, KindMethod},
	} {
		code, hdr, body := get(t, h, tc.method, tc.target)
		e := decodeError(t, body)
		if code != tc.status || e.Kind != tc.kind || e.Message == "" || hdr.Get("Content-Type") != "application/json" {
			t.Errorf("%s %s = %d %+v", tc.method, tc.target, code, e)
		}
		if tc.kind == KindMethod && hdr.Get("Allow") != "GET, HEAD" {
			t.Errorf("Allow = %q", hdr.Get("Allow"))
		}
	}
	if code, _, body := get(t, h, http.MethodHead, HealthPath); code != 200 || len(body) != 0 {
		t.Errorf("HEAD = %d %q", code, body)
	}
}

// TestKindStatus: the HTTP status of every kind (the error contract).
func TestKindStatus(t *testing.T) {
	for k, want := range map[Kind]int{KindUsage: 400, KindUnauthorized: 401, KindForbidden: 403, KindNotFound: 404, KindMethod: 405,
		KindCursorExpired: 410, KindBusy: 503, KindSchema: 503, KindInternal: 500} {
		if got := k.Status(); got != want {
			t.Errorf("%s = %d, want %d", k, got, want)
		}
	}
}

// codeErr is an error with an SQLite result code, like the driver's.
type codeErr int

func (c codeErr) Error() string { return fmt.Sprintf("sqlite code %d", int(c)) }
func (c codeErr) Code() int     { return int(c) }

// TestClassify: SQLITE_BUSY and SQLITE_LOCKED (also extended) are busy,
// a newer schema is schema, the rest stays internal and keeps its text
// out of the answer.
func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		err  error
		kind Kind
	}{
		{codeErr(5), KindBusy},
		{codeErr(6), KindBusy},
		{codeErr(5 | 2<<8), KindBusy},
		{fmt.Errorf("query: %w", codeErr(5)), KindBusy},
		{errors.New("database is locked"), KindBusy},
		{fmt.Errorf("open: %w", store.ErrSchemaTooNew), KindSchema},
	} {
		var e *Error
		if !errors.As(classify(tc.err), &e) || e.Kind != tc.kind {
			t.Errorf("classify(%v) = %v, want %s", tc.err, classify(tc.err), tc.kind)
		}
	}
	var logged []string
	s := New(Options{Logf: func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }})
	rec := httptest.NewRecorder()
	s.fail(rec, httptest.NewRequest(http.MethodGet, HealthPath, nil), errors.New("secret detail"))
	if e := decodeError(t, rec.Body.Bytes()); rec.Code != 500 || e.Kind != KindInternal || strings.Contains(e.Message, "secret") {
		t.Errorf("internal = %d %+v", rec.Code, e)
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "secret detail") {
		t.Errorf("log = %q", logged)
	}
}

// TestSchemaAndMigration: on an archive with an older schema every
// request that reads it answers 503 schema; once the archive is migrated
// beside the running server, the same server answers.
func TestSchemaAndMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive.db")
	if err := store.CreateAtVersion(path, store.LatestSchemaVersion()-1); err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	h := newServer(st, false).Handler()
	code, _, body := get(t, h, http.MethodGet, HealthPath)
	if e := decodeError(t, body); code != 503 || e.Kind != KindSchema || !strings.Contains(e.Message, "migrate") {
		t.Fatalf("outdated = %d %+v", code, e)
	}
	// Unknown paths do not depend on the archive.
	if code, _, _ := get(t, h, http.MethodGet, "/v1/nope"); code != 404 {
		t.Errorf("unknown path on an outdated archive = %d", code)
	}
	if _, err := store.Migrate(context.Background(), path, store.MigrateOptions{LockDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if code, _, body := get(t, h, http.MethodGet, HealthPath); code != 200 {
		t.Errorf("after the migration = %d %s", code, body)
	}
}

// TestReplacedFile: maintenance replaces the file (a rebuilt copy renamed
// over it); the server reopens it and answers from the new file.
func TestReplacedFile(t *testing.T) {
	st, path := demoCopy(t)
	h := newServer(st, false).Handler()
	if code, _, body := get(t, h, http.MethodGet, HealthPath); code != 200 {
		t.Fatalf("health = %d %s", code, body)
	}
	next := path + ".new"
	copyFile(t, path, next)
	db, err := sql.Open("sqlite", "file:"+next)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE archive_meta SET value = '987654' WHERE key = 'revision'"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	code, _, body := get(t, h, http.MethodGet, HealthPath)
	var hl Health
	_ = json.Unmarshal(body, &hl)
	if code != 200 || hl.Revision != 987654 {
		t.Errorf("after the replacement = %d %+v", code, hl)
	}
}

// shortDir is a temp dir with a short path: a Unix socket path has at
// most 103 bytes, t.TempDir on macOS comes close.
func shortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "trs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(d) })
	return d
}

// TestListenUnix: the socket has mode 0600 and answers the API; a
// running server is refused, a stale socket replaced, another file and a
// path too long refused; closing removes the socket.
func TestListenUnix(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	dir := shortDir(t)
	sock := filepath.Join(dir, "run", "serve.sock")
	ln, err := ListenUnix(sock)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(sock)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode = %v, %v", fi.Mode(), err)
	}
	srv := &http.Server{Handler: newServer(st, false).Handler()}
	go func() { _ = srv.Serve(ln) }()
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", sock)
	}}}
	resp, err := client.Get("http://localhost" + HealthPath)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(body), `"status": "ok"`) {
		t.Errorf("over the socket = %d %s", resp.StatusCode, body)
	}
	if _, err := ListenUnix(sock); err == nil || !strings.Contains(err.Error(), "runs already") {
		t.Errorf("second server: %v", err)
	}
	_ = srv.Close()
	if _, err := os.Lstat(sock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket after close: %v", err)
	}

	// A socket left by a server that is gone (not removed on close).
	stale := filepath.Join(dir, "stale.sock")
	l, err := net.Listen("unix", stale)
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	_ = l.Close()
	ln, err = ListenUnix(stale)
	if err != nil {
		t.Fatalf("stale socket: %v", err)
	}
	_ = ln.Close()

	file := filepath.Join(dir, "file.sock")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ListenUnix(file); err == nil || !strings.Contains(err.Error(), "no socket") {
		t.Errorf("regular file: %v", err)
	}
	if _, err := ListenUnix(filepath.Join(dir, strings.Repeat("x", 120))); err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("long path: %v", err)
	}
}
