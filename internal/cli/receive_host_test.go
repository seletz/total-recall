package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/central"
)

// TestReceiveHostCommands: add shows a token once (or writes it to a new
// private file), list shows hashes only, rotate replaces the token, rm
// revokes; errors carry their kind.
func TestReceiveHostCommands(t *testing.T) {
	e := newTestEnv(t)
	hosts := filepath.Join(e.dir, "hosts")
	run := func(args ...string) result {
		return e.runCtx(context.Background(), "sync", append([]string{"receive", "--hosts", hosts, "host"}, args...)...)
	}
	r := run("add", "host-a", "--json")
	if r.code != 0 {
		t.Fatalf("add: %+v", r)
	}
	a := decode[HostTokenJSON](t, r.stdout)
	if a.Token == "" || a.Host != "host-a" {
		t.Fatalf("add = %+v", a)
	}
	tf := filepath.Join(e.dir, "b.token")
	if r := run("add", "host-b", "--token-file", tf); r.code != 0 || strings.Contains(r.stdout, "\n\n") {
		t.Fatalf("add --token-file: %+v", r)
	}
	if fi, err := os.Stat(tf); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("token file: %v %v", fi, err)
	}
	tokB, _ := os.ReadFile(tf)
	list := decode[HostListJSON](t, run("list", "--json").stdout)
	if len(list.Hosts) != 2 || list.Hosts[0].Hash != central.HashToken(a.Token) || list.Hosts[1].Hash != central.HashToken(strings.TrimSpace(string(tokB))) {
		t.Errorf("list = %+v", list)
	}
	text := run("list").stdout
	if strings.Contains(text, a.Token) || !strings.Contains(text, "host-b") {
		t.Errorf("list = %s", text)
	}
	if r := run("rotate", "host-b", "--token-file", tf); r.code == 0 {
		t.Error("rotate replaced an existing token file")
	}
	rot := decode[HostTokenJSON](t, run("rotate", "host-a", "--json").stdout)
	hs, _ := central.ReadHosts(hosts)
	if _, ok := hs[central.HashToken(a.Token)]; ok || hs[central.HashToken(rot.Token)] != "host-a" {
		t.Errorf("after rotate: %v", hs)
	}
	for _, tc := range []struct {
		args []string
		kind string
	}{
		{[]string{"add", "host-a", "--json"}, ErrKindConflict},
		{[]string{"rotate", "host-x", "--json"}, ErrKindNotFound},
		{[]string{"add", "bad/name", "--json"}, ErrKindUsage},
	} {
		r := run(tc.args...)
		if r.code == 0 || !strings.Contains(r.stdout, `"kind":"`+tc.kind+`"`) {
			t.Errorf("%v: %+v, want kind %s", tc.args, r, tc.kind)
		}
	}
	if r := run("rm", "host-b"); r.code != 0 {
		t.Fatalf("rm: %+v", r)
	}
	if r := run("rm", "host-b"); r.code == 0 {
		t.Error("rm twice succeeded")
	}
	if l := decode[HostListJSON](t, run("list", "--json").stdout); len(l.Hosts) != 1 {
		t.Errorf("after rm: %+v", l)
	}
	if r := e.runCtx(context.Background(), "", "receive", "--hosts", hosts, "host", "list"); r.code == 0 {
		t.Error("host list without the feature")
	}
}

// TestHostsCacheRotate: a rotated hosts file of the same size and mtime
// is still read again (the file was replaced).
func TestHostsCacheRotate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "hosts")
	tok, err := central.AddHost(p, "host-a")
	if err != nil {
		t.Fatal(err)
	}
	c := &hostsCache{path: p, logf: t.Logf}
	if c.get()[central.HashToken(tok)] != "host-a" {
		t.Fatal("first read")
	}
	fi, _ := os.Stat(p)
	newTok, err := central.RotateHost(p, "host-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	hs := c.get()
	if _, ok := hs[central.HashToken(tok)]; ok || hs[central.HashToken(newTok)] != "host-a" {
		t.Errorf("after rotate: %v", hs)
	}
}
