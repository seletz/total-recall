package central

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHostsFile: add, rotate and remove keep comments and other hosts,
// store only hashes, refuse duplicates and unknown hosts, and leave the
// file private.
func TestHostsFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "conf", "hosts")
	if hs, err := ListHosts(p); err != nil || len(hs) != 0 {
		t.Fatalf("missing file = %v, %v", hs, err)
	}
	tokA, err := AddHost(p, "host-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(tokA) < 40 {
		t.Errorf("token %d characters", len(tokA))
	}
	// A comment the operator added stays.
	b, _ := os.ReadFile(p)
	if err := os.WriteFile(p, append([]byte("# pool hosts\n"), b...), 0o600); err != nil {
		t.Fatal(err)
	}
	tokB, err := AddHost(p, "host-b")
	if err != nil {
		t.Fatal(err)
	}
	if tokA == tokB {
		t.Error("two hosts got the same token")
	}
	for _, tc := range []struct {
		name string
		err  error
		do   func() error
	}{
		{"add twice", ErrHostExists, func() error { _, err := AddHost(p, "host-a"); return err }},
		{"rm unknown", ErrHostUnknown, func() error { return RemoveHost(p, "host-x") }},
		{"rotate unknown", ErrHostUnknown, func() error { _, err := RotateHost(p, "host-x"); return err }},
		{"invalid name", ErrInvalidHost, func() error { _, err := AddHost(p, "a/b"); return err }},
	} {
		if err := tc.do(); !errors.Is(err, tc.err) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.err)
		}
	}
	hs, err := ReadHosts(p)
	if err != nil {
		t.Fatal(err)
	}
	if hs[HashToken(tokA)] != "host-a" || hs[HashToken(tokB)] != "host-b" || len(hs) != 2 {
		t.Errorf("hosts = %v", hs)
	}
	newA, err := RotateHost(p, "host-a")
	if err != nil {
		t.Fatal(err)
	}
	hs, _ = ReadHosts(p)
	if _, ok := hs[HashToken(tokA)]; ok || hs[HashToken(newA)] != "host-a" {
		t.Errorf("after rotate: %v", hs)
	}
	if err := RemoveHost(p, "host-b"); err != nil {
		t.Fatal(err)
	}
	list, err := ListHosts(p)
	if err != nil || len(list) != 1 || list[0].Host != "host-a" || list[0].Hash != HashToken(newA) {
		t.Errorf("list = %+v, %v", list, err)
	}
	b, _ = os.ReadFile(p)
	text := string(b)
	for _, tok := range []string{tokA, tokB, newA} {
		if strings.Contains(text, tok) {
			t.Error("a token is stored in clear")
		}
	}
	if !strings.HasPrefix(text, "# pool hosts\n") {
		t.Errorf("comment lost:\n%s", text)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %o", fi.Mode().Perm())
	}
}
