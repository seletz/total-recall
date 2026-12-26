package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

// enableVibe writes [harness.vibe] without homes, so VIBE_HOME names it.
func enableVibe(t *testing.T, e *testEnv, config string) (home string) {
	t.Helper()
	home = filepath.Join(e.dir, "vibe-home")
	e.env = map[string]string{"VIBE_HOME": home}
	b, err := os.ReadFile(e.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.configPath, append(b, "\n[harness.vibe]\nenabled = true\n"...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestVibeDoctor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(t *testing.T, saveDir string)
		code  int
		text  []string
	}{
		{"clean", func(t *testing.T, dir string) { vibestore.Demo(t, dir) }, 0,
			[]string{"harness vibe: 3 sources", "no unknown record types", "note: [session_logging] enabled = false in "}},
		{"drift", func(t *testing.T, dir string) { vibestore.Drift(t, dir) }, 2,
			[]string{"hologram", "store_format_minor 13", "message/video", "effect.state.status/paused",
				"skipped: 1 old format, 1 imported only, 1 target runtime, 1 newer store format",
				`findings: the adapter may need an update (see docs: Befehle, "doctor")`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newTestEnv(t)
			home := enableVibe(t, e, "[session_logging]\nenabled = false\n")
			tt.setup(t, filepath.Join(home, "logs", "session"))
			r := e.run(t, "", "doctor", "--harness", "vibe")
			if r.code != tt.code {
				t.Fatalf("exit %d, want %d: %s %s", r.code, tt.code, r.stdout, r.stderr)
			}
			for _, want := range tt.text {
				if !strings.Contains(r.stdout, want) {
					t.Errorf("output lacks %q:\n%s", want, r.stdout)
				}
			}
			j := e.run(t, "", "doctor", "--harness", "vibe", "--json")
			got := decode[[]DoctorReportJSON](t, j.stdout)
			if j.code != tt.code || len(got) != 1 || got[0].Harness != "vibe" || len(got[0].Notes) != 1 || got[0].Skipped["newer_format"] != int64(tt.code/2) {
				t.Errorf("exit %d, json = %s", j.code, j.stdout)
			}
		})
	}
}

// The other harnesses skip nothing and note nothing.
func TestDoctorJSONWithoutSkips(t *testing.T) {
	t.Parallel()
	out := newTestEnv(t).run(t, "", "doctor", "--json").stdout
	for _, want := range []string{`"skipped": {}`, `"notes": []`} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %s:\n%s", want, out)
		}
	}
}
