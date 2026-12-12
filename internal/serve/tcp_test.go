package serve

import (
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/testfixture/fixturedb"
)

func TestLoopbackAddr(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:8788": true, "127.0.0.2:8788": true, "[::1]:8788": true, "localhost:8788": true,
		"0.0.0.0:8788": false, ":8788": false, "192.168.1.5:8788": false, "[::]:8788": false, "example.org:8788": false,
		"127.0.0.1": false, "127.0.0.1:": false,
	} {
		if err := LoopbackAddr(addr); (err == nil) != ok {
			t.Errorf("LoopbackAddr(%q) = %v, want ok %v", addr, err, ok)
		}
	}
}

func TestAllowedHosts(t *testing.T) {
	for addr, want := range map[string][]string{
		"127.0.0.1:8788": {"127.0.0.1:8788", "localhost:8788"},
		"[::1]:9000":     {"[::1]:9000", "localhost:9000"},
	} {
		if got := AllowedHosts(addr); !slices.Equal(got, want) {
			t.Errorf("AllowedHosts(%q) = %q, want %q", addr, got, want)
		}
	}
}

// TestGuard: on TCP a request needs a Host header naming the listener
// (403 otherwise, also with the right token: a page in a browser reaching
// 127.0.0.1 through another name) and the token (401 without or with a
// wrong one); health needs it too.
func TestGuard(t *testing.T) {
	st, _ := fixturedb.Demo(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	s := newServer(st, false)
	srv := &http.Server{Handler: s.Guard(s.Handler(), "secret-token", AllowedHosts(addr))}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	_, port, _ := net.SplitHostPort(addr)
	for _, tc := range []struct {
		name, host, auth string
		status           int
		kind             Kind
	}{
		{"ok", addr, "Bearer secret-token", 200, ""},
		{"localhost", "localhost:" + port, "Bearer secret-token", 200, ""},
		{"no token", addr, "", 401, KindUnauthorized},
		{"wrong token", addr, "Bearer secret-tokem", 401, KindUnauthorized},
		{"basic auth", addr, "Basic c2VjcmV0LXRva2Vu", 401, KindUnauthorized},
		{"other host", "evil.example:" + port, "Bearer secret-token", 403, KindForbidden},
		{"other port", "127.0.0.1:1", "Bearer secret-token", 403, KindForbidden},
		{"no port", "localhost", "Bearer secret-token", 403, KindForbidden},
	} {
		req, err := http.NewRequest(http.MethodGet, "http://"+addr+HealthPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = tc.host
		if tc.auth != "" {
			req.Header.Set("Authorization", tc.auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body struct {
			Status string `json:"status"`
			Error  *Error `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&body)
		_ = resp.Body.Close()
		if resp.StatusCode != tc.status {
			t.Errorf("%s: status %d, want %d", tc.name, resp.StatusCode, tc.status)
		}
		switch {
		case tc.kind == "" && body.Status != "ok":
			t.Errorf("%s: %+v", tc.name, body)
		case tc.kind != "" && (body.Error == nil || body.Error.Kind != tc.kind || strings.Contains(body.Error.Message, "secret")):
			t.Errorf("%s: error %+v, want %s", tc.name, body.Error, tc.kind)
		}
		if tc.kind == KindUnauthorized && resp.Header.Get("WWW-Authenticate") == "" {
			t.Errorf("%s: no WWW-Authenticate", tc.name)
		}
	}
}
