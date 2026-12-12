package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestServeToken: serve token writes a random token with mode 0600 and
// never replaces a file.
func TestServeToken(t *testing.T) {
	e := newTestEnv(t)
	path := filepath.Join(e.dir, "cfg", "serve.token")
	r := e.run(t, "", "serve", "token", "--token-file", path)
	if r.code != 0 || !strings.Contains(r.stdout, path) {
		t.Fatalf("serve token = %+v", r)
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("token file mode = %v, %v", fi.Mode(), err)
	}
	tok, err := readToken(path)
	if err != nil || len(tok) < 32 || strings.Contains(r.stdout, tok) {
		t.Errorf("token %q, %v (printed: %v)", tok, err, strings.Contains(r.stdout, tok))
	}
	if r := e.run(t, "", "serve", "token", "--token-file", path); r.code == 0 || !strings.Contains(r.stdout+r.stderr, "exists") {
		t.Errorf("second serve token = %+v", r)
	}
	if r := e.run(t, "", "serve", "token"); r.code == 0 || !strings.Contains(r.stderr, "token-file") {
		t.Errorf("serve token without a file = %+v", r)
	}
}

// TestServeListenRefused: serve on TCP only on a loopback address and
// only with a token file whose mode is 0600.
func TestServeListenRefused(t *testing.T) {
	e := newTestEnv(t)
	tokenFile := filepath.Join(e.dir, "serve.token")
	if err := os.WriteFile(tokenFile, []byte("tok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(e.configPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, serve, want string
	}{
		{"not loopback", "listen = \"0.0.0.0:8788\"\ntoken_file = \"" + tokenFile + "\"\n", "only a loopback address"},
		{"no token file", "listen = \"127.0.0.1:8788\"\n", "needs serve.token_file"},
		{"readable token file", "listen = \"127.0.0.1:8788\"\ntoken_file = \"" + tokenFile + "\"\n", "chmod 600"},
	} {
		if err := os.WriteFile(e.configPath, append(append([]byte{}, cfg...), []byte("\n[serve]\n"+tc.serve)...), 0o644); err != nil {
			t.Fatal(err)
		}
		r := e.run(t, "", "serve")
		if r.code == 0 || !strings.Contains(r.stderr, tc.want) {
			t.Errorf("%s: %+v", tc.name, r)
		}
	}
}
