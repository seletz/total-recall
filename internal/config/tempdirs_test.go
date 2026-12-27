package config

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTempDirs(t *testing.T) {
	for _, tc := range []struct {
		name, goos, tmpdir, file string
		want                     []string
	}{
		{name: "default", want: []string{"/tmp", "/private/tmp", "/var/folders", "/private/var/folders"}},
		{name: "TMPDIR inside a default", tmpdir: "/var/folders/ab/T/", want: []string{"/tmp", "/private/tmp", "/var/folders", "/private/var/folders"}},
		{name: "TMPDIR elsewhere", tmpdir: "/scratch/mara", want: []string{"/tmp", "/private/tmp", "/var/folders", "/private/var/folders", "/scratch/mara"}},
		{name: "TMPDIR is the root", tmpdir: "/", want: []string{"/tmp", "/private/tmp", "/var/folders", "/private/var/folders"}},
		{name: "configured", tmpdir: "/scratch", file: `temp_dirs = ["~/scratch", "$EXTRA"]`, want: []string{"/home/mara/scratch", "/srv/extra"}},
		{name: "off", file: `temp_dirs = []`, want: []string{}},
		{name: "macOS with Claude Desktop's scratch workspaces", goos: "darwin", want: []string{"/tmp", "/private/tmp", "/var/folders", "/private/var/folders",
			"/home/mara/Library/Application Support/Claude/scratch-workspaces"}},
		{name: "macOS off", goos: "darwin", file: `temp_dirs = []`, want: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
				t.Fatal(err)
			}
			env := map[string]string{"TMPDIR": tc.tmpdir, "EXTRA": "/srv/extra"}
			c, err := Load(Options{ConfigFile: path, Home: "/home/mara", GOOS: cmp.Or(tc.goos, "linux"), Getenv: func(k string) string { return env[k] }})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(c.TempDirs, tc.want) {
				t.Errorf("temp_dirs = %q, want %q", c.TempDirs, tc.want)
			}
			r, err := c.ProjectResolver()
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range tc.want {
				if got := r.Key(d+"/x", true, ""); got != "" {
					t.Errorf("Key(%s/x) = %q", d, got)
				}
			}
		})
	}
}
