package central

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

var ctx = context.Background()

func openStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// hostArchive writes a small synthetic host archive with n events in one
// session and an image attachment on the first.
func hostArchive(t *testing.T, prefix string, n int) *store.Store {
	t.Helper()
	s := openStore(t)
	var evs []model.Event
	for i := range n {
		e := model.Event{ID: fmt.Sprintf("claude:%s-e%d", prefix, i), SessionID: "claude:" + prefix + "-s1",
			TS: time.Date(2026, 10, 1, 8, 0, i, 0, time.UTC), Kind: model.KindMessage, Role: "user",
			Actor: model.ActorHuman, Text: fmt.Sprintf("message %d of %s", i, prefix), Raw: `{"x":1}`}
		if i == 0 {
			e.Attachments = []model.Attachment{{MediaType: "image/png", Data: []byte("synthetic png " + prefix)}}
		}
		evs = append(evs, e)
	}
	if err := s.WriteBatch(ctx, store.SourceState{}, []model.Session{{ID: "claude:" + prefix + "-s1", Harness: "claude", Name: prefix}}, evs); err != nil {
		t.Fatal(err)
	}
	return s
}

type logRec struct {
	mu    sync.Mutex
	lines []string
}

func (l *logRec) logf(f string, a ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(f, a...))
}

func (l *logRec) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

// newServer starts a TLS receiver for the central archive with the
// tokens of hosts (host → token).
func newServer(t *testing.T, central *store.Store, hosts map[string]string, maxBody int64) (*httptest.Server, *logRec) {
	t.Helper()
	hs := Hosts{}
	for h, tok := range hosts {
		hs[HashToken(tok)] = h
	}
	log := &logRec{}
	srv := &Server{Store: central, Hosts: func() Hosts { return hs }, MaxBody: maxBody, Logf: log.logf}
	ts := httptest.NewTLSServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts, log
}

func client(ts *httptest.Server, token string) *Client {
	return &Client{URL: ts.URL, Token: token, HTTP: ts.Client()}
}

// send delivers everything of host to the client's receiver in batches
// of limit and returns the summed result.
func send(t *testing.T, host *store.Store, c *Client, limit int) store.ImportResult {
	t.Helper()
	var st store.SyncState
	var sum store.ImportResult
	for {
		cs, err := host.Export(ctx, st, limit)
		if err != nil {
			t.Fatal(err)
		}
		if cs.Empty() {
			return sum
		}
		need, err := c.Missing(ctx, cs.Blobs)
		if err != nil {
			t.Fatal(err)
		}
		if err := host.FillBlobs(ctx, &cs, need); err != nil {
			t.Fatal(err)
		}
		res, err := c.Send(ctx, cs)
		if err != nil {
			t.Fatal(err)
		}
		sum.Add(res)
		st.Commit(cs)
	}
}

// TestReceiveSumEqualsParts: two hosts deliver over TLS in batches; the
// central archive holds the sum, each session under the host its token
// names, and the log has a line per delivery.
func TestReceiveSumEqualsParts(t *testing.T) {
	central := openStore(t)
	ts, log := newServer(t, central, map[string]string{"host-a": "token-a", "host-b": "token-b"}, 0)
	a, b := hostArchive(t, "a", 5), hostArchive(t, "b", 7)
	ra := send(t, a, client(ts, "token-a"), 2)
	rb := send(t, b, client(ts, "token-b"), 3)
	if ra.Events != 5 || rb.Events != 7 || ra.Blobs != 1 || rb.Blobs != 1 {
		t.Errorf("results a = %+v, b = %+v", ra, rb)
	}
	st, err := central.Stats(ctx, store.StatsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if st.Total.Human != 12 || st.Total.Sessions != 2 {
		t.Errorf("central total = %+v, want 12 human events in 2 sessions", st.Total)
	}
	if !strings.Contains(log.String(), "receive: host-a: ") || !strings.Contains(log.String(), "receive: host-b: ") {
		t.Errorf("log = %s", log)
	}
	// The receiver keeps a row per host (schema v13), and every session
	// carries its host.
	hs, err := central.PoolHosts(ctx)
	if err != nil || len(hs) != 2 || hs[0].Host != "host-a" || hs[0].Events != 5 || hs[1].Events != 7 || hs[0].Deliveries == 0 || hs[0].ClockSkew == nil {
		t.Errorf("pool hosts = %+v, %v", hs, err)
	}
	if _, rows, err := central.Query(ctx, "SELECT count(*) FROM sessions WHERE host IN ('host-a', 'host-b')"); err != nil || rows[0][0].(int64) != 2 {
		t.Errorf("sessions with a host = %v, %v", rows, err)
	}
}

// TestReceiveRefuses: requests the receiver turns down, by status.
func TestReceiveRefuses(t *testing.T) {
	central := openStore(t)
	ts, log := newServer(t, central, map[string]string{"host-a": "token-a"}, 1024)
	host := hostArchive(t, "a", 1)
	cs, err := host.Export(ctx, store.SyncState{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.FillBlobs(ctx, &cs, nil); err != nil {
		t.Fatal(err)
	}
	newer := cs
	newer.Schema = store.LatestSchemaVersion() + 1
	for _, tc := range []struct {
		name   string
		do     func() (*http.Response, error)
		status int
	}{
		{"no token", func() (*http.Response, error) { return post(ts, "", PushPath, encode(t, cs)) }, http.StatusUnauthorized},
		{"wrong token", func() (*http.Response, error) { return post(ts, "token-x", PushPath, encode(t, cs)) }, http.StatusUnauthorized},
		{"wrong token on missing", func() (*http.Response, error) {
			return post(ts, "token-x", MissingPath, []byte(`{"hashes":[]}`))
		}, http.StatusUnauthorized},
		{"not zstd", func() (*http.Response, error) { return post(ts, "token-a", PushPath, []byte("{}")) }, http.StatusBadRequest},
		{"newer schema", func() (*http.Response, error) { return post(ts, "token-a", PushPath, encode(t, newer)) }, http.StatusConflict},
		{"too large", func() (*http.Response, error) { return post(ts, "token-a", PushPath, incompressible(4096)) }, http.StatusRequestEntityTooLarge},
		{"get push", func() (*http.Response, error) { return ts.Client().Get(ts.URL + PushPath) }, http.StatusMethodNotAllowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := tc.do()
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != tc.status {
				t.Errorf("status = %d, want %d", resp.StatusCode, tc.status)
			}
		})
	}
	if n, _ := central.Sessions(ctx, store.SessionFilter{}); len(n) != 0 {
		t.Errorf("central has %d sessions after refusals", len(n))
	}
	if !strings.Contains(log.String(), "unknown token") {
		t.Errorf("log = %s", log)
	}
}

// TestClientErrors: the client reports a refused delivery as an error
// that tells the newer schema apart (the host waits for the central
// archive to be updated) and a receiver that is down.
func TestClientErrors(t *testing.T) {
	central := openStore(t)
	ts, _ := newServer(t, central, map[string]string{"host-a": "token-a"}, 0)
	host := hostArchive(t, "a", 1)
	cs, _ := host.Export(ctx, store.SyncState{}, 0)
	cs.Schema = store.LatestSchemaVersion() + 1
	_, err := client(ts, "token-a").Send(ctx, cs)
	if !errors.Is(err, ErrSchemaTooNew) {
		t.Errorf("newer schema: err = %v", err)
	}
	_, err = client(ts, "nope").Send(ctx, cs)
	if !errors.Is(err, ErrUnauthorized) {
		t.Errorf("wrong token: err = %v", err)
	}
	ts.Close()
	if _, err := client(ts, "token-a").Health(ctx); err == nil {
		t.Error("health of a closed receiver: no error")
	}
}

// TestHealth: the health endpoint needs no token and names protocol and
// schema.
func TestHealth(t *testing.T) {
	central := openStore(t)
	ts, _ := newServer(t, central, nil, 0)
	h, err := client(ts, "").Health(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if h.Status != "ok" || h.Protocol != Protocol || h.Schema != store.LatestSchemaVersion() {
		t.Errorf("health = %+v", h)
	}
}

// TestReceiveConcurrent: deliveries of several hosts at once are
// serialized into the one SQLite writer without loss.
func TestReceiveConcurrent(t *testing.T) {
	central := openStore(t)
	tokens := map[string]string{}
	for i := range 4 {
		tokens[fmt.Sprintf("host-%d", i)] = fmt.Sprintf("token-%d", i)
	}
	ts, _ := newServer(t, central, tokens, 0)
	var wg sync.WaitGroup
	for i := range 4 {
		host := hostArchive(t, fmt.Sprintf("h%d", i), 20)
		wg.Add(1)
		go func() {
			defer wg.Done()
			send(t, host, client(ts, fmt.Sprintf("token-%d", i)), 3)
		}()
	}
	wg.Wait()
	st, err := central.Stats(ctx, store.StatsFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if st.Total.Human != 80 || st.Total.Sessions != 4 {
		t.Errorf("total = %+v", st.Total)
	}
}

func TestReadHosts(t *testing.T) {
	hash := HashToken("secret")
	for _, tc := range []struct {
		name, text string
		want       Hosts
		err        string
	}{
		{"empty", "", Hosts{}, ""},
		{"comments", "# pool\n\nhost-a " + hash + "  # notebook\n", Hosts{hash: "host-a"}, ""},
		{"upper hex", "host-a " + strings.ToUpper(hash) + "\n", Hosts{hash: "host-a"}, ""},
		{"short hash", "host-a abc\n", nil, ":1:"},
		{"bad host", "host/a " + hash + "\n", nil, "invalid host"},
		{"two fields only", "host-a " + hash + " extra\n", nil, ":1:"},
		{"same token twice", "host-a " + hash + "\nhost-b " + hash + "\n", nil, "same token"},
		{"same host twice", "host-a " + hash + "\nhost-a " + HashToken("other") + "\n", nil, "listed twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "hosts")
			if err := os.WriteFile(p, []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ReadHosts(p)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("err = %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("hosts = %v, want %v", got, tc.want)
			}
		})
	}
}

func encode(t *testing.T, cs store.Changeset) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc, _ := zstd.NewWriter(&buf)
	if err := json.NewEncoder(enc).Encode(cs); err != nil {
		t.Fatal(err)
	}
	_ = enc.Close()
	return buf.Bytes()
}

// incompressible returns n bytes zstd cannot shrink, as a zstd frame.
func incompressible(n int) []byte {
	b := make([]byte, n)
	x := uint32(2463534242)
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = byte(x)
	}
	enc, _ := zstd.NewWriter(nil)
	return enc.EncodeAll(b, nil)
}

func post(ts *httptest.Server, token, path string, body []byte) (*http.Response, error) {
	req, err := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return ts.Client().Do(req)
}

// TestReceiveRefusesBinary: a receiver that refuses binary blobs does not
// ask for them in have/need, so the image never travels; the events
// arrive without the link.
func TestReceiveRefusesBinary(t *testing.T) {
	central := openStore(t)
	hs := Hosts{HashToken("token-a"): "host-a"}
	srv := &Server{Store: central, Hosts: func() Hosts { return hs }, Import: store.ImportOptions{RefuseBinary: true}}
	ts := httptest.NewTLSServer(srv.Handler())
	defer ts.Close()
	host := hostArchive(t, "a", 3)
	var st State
	sum, err := Push(ctx, host, client(ts, "token-a"), &st, PushOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.BlobsSent != 0 || sum.Received.Events != 3 {
		t.Errorf("summary = %+v", sum)
	}
	att, err := central.SessionAttachmentList(ctx, "claude:a-s1")
	if err != nil || len(att) != 0 {
		t.Errorf("attachments = %v, %v", att, err)
	}
}
