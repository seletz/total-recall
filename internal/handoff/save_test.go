package handoff

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSave(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(t *testing.T, dir, file string)
		refused bool
	}{
		{name: "new file"},
		{name: "earlier handoff is replaced", prepare: func(t *testing.T, _, file string) {
			writeTestFile(t, file, "# Handoff: kompass\nold\n")
		}},
		{name: "foreign file stays", prepare: func(t *testing.T, _, file string) {
			writeTestFile(t, file, "my notes\n")
		}, refused: true},
		{name: "repository without ignore rule", prepare: func(t *testing.T, dir, _ string) {
			gitInit(t, dir)
		}, refused: true},
		{name: "repository that ignores it", prepare: func(t *testing.T, dir, _ string) {
			gitInit(t, dir)
			writeTestFile(t, filepath.Join(dir, ".gitignore"), "handoff/\n")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			db := filepath.Join(dir, "archive.db")
			want := filepath.Join(dir, "handoff", "kompass@acme", FileName)
			if tt.prepare != nil {
				tt.prepare(t, dir, want)
			}
			h := &Handoff{Project: "kompass", Tenant: "acme", TenantChosen: true}
			got, err := Save(context.Background(), db, h, "# Handoff: kompass\nnew\n")
			if tt.refused {
				if !errors.Is(err, ErrTarget) {
					t.Fatalf("err = %v, want ErrTarget", err)
				}
				return
			}
			if err != nil || got != want {
				t.Fatalf("Save = %q, %v; want %q", got, err, want)
			}
			b, err := os.ReadFile(got)
			if err != nil || !strings.HasSuffix(string(b), "new\n") {
				t.Fatalf("content %q, %v", b, err)
			}
			for path, mode := range map[string]os.FileMode{got: 0o600, filepath.Dir(got): 0o700, filepath.Dir(filepath.Dir(got)): 0o700} {
				fi, err := os.Stat(path)
				if err != nil || fi.Mode().Perm() != mode {
					t.Errorf("%s: mode %v, %v; want %v", path, fi.Mode().Perm(), err, mode)
				}
			}
		})
	}
}

// A tenant the sessions have by themselves does not name the folder.
func TestSavePathWithoutChosenTenant(t *testing.T) {
	got := SavePath("/data/archive.db", &Handoff{Project: "kompass", Tenant: "acme"})
	if want := filepath.FromSlash("/data/handoff/kompass/AGENTS.md"); got != want {
		t.Errorf("SavePath = %q, want %q", got, want)
	}
}

func TestWiringLines(t *testing.T) {
	file := "/data/handoff/kompass/AGENTS.md"
	want := map[string]string{
		"crush":    "option context-path '/data/handoff/kompass/AGENTS.md'\n",
		"opencode": "\"instructions\": [\"/data/handoff/kompass/AGENTS.md\"]\n",
		"vibe":     "vibe --add-dir '/data/handoff/kompass'\n",
		"claude":   "@/data/handoff/kompass/AGENTS.md\n",
	}
	for _, h := range Harnesses {
		if got := WiringLines(h, file); got != want[h] {
			t.Errorf("%s: %q, want %q", h, got, want[h])
		}
		if !strings.Contains(Wiring(h, file), "    "+want[h]) {
			t.Errorf("%s: Wiring lacks the line: %q", h, Wiring(h, file))
		}
	}
}

func TestRedactor(t *testing.T) {
	off, err := Redactor(false, nil, nil)
	if err != nil || off != nil {
		t.Fatalf("disabled: %v", err)
	}
	if _, err := Redactor(true, []string{"("}, nil); err == nil {
		t.Error("bad pattern accepted")
	}
	on, err := Redactor(true, []string{"geheim-[0-9]+"}, nil)
	if err != nil || strings.Contains(on("x geheim-4711 y"), "4711") {
		t.Errorf("not redacted: %v", err)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitInit(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "init", "-q", dir)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
}

func TestDirName(t *testing.T) {
	for _, tt := range []struct{ project, tenant, want string }{
		{"kompass", "", "kompass"},
		{"kompass", "acme", "kompass@acme"},
		{"mein projekt", "", "mein projekt"},
	} {
		if got := DirName(tt.project, tt.tenant); got != tt.want {
			t.Errorf("%q %q: %q, want %q", tt.project, tt.tenant, got, tt.want)
		}
	}
	// Names that are no single, visible file name stay below handoff/ and apart.
	seen := map[string]string{}
	for _, p := range []string{"a/b", `a\b`, "a_b", "..", ".", ".hidden", "../../etc"} {
		got := DirName(p, "")
		if got == "" || strings.ContainsAny(got, `/\`) || strings.HasPrefix(got, ".") {
			t.Errorf("%q: unsafe name %q", p, got)
		}
		if o, ok := seen[got]; ok {
			t.Errorf("%q and %q share %q", p, o, got)
		}
		seen[got] = p
	}
}
