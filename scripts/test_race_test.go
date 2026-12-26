package scripts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGo stands in for the go tool: it lists three packages and logs every
// "go test" with its CGO_ENABLED. A run whose arguments contain $FAIL exits 1.
const fakeGo = `#!/bin/sh
if [ "$1" = list ]; then
  printf '%s\n' example.com/m/internal/store example.com/m/internal/screenshot example.com/m/tools/screenshots
  exit 0
fi
echo "CGO_ENABLED=$CGO_ENABLED go $*" >>"$LOG"
case "$*" in *"${FAIL:-never}"*) exit 1 ;; esac
`

// TestRaceRun: test-race.sh runs every package under the race detector
// except internal/screenshot, which runs without it (#622), and a failure
// of either run fails the script.
func TestRaceRun(t *testing.T) {
	const (
		race  = "CGO_ENABLED=1 go test -race -timeout 20m example.com/m/internal/store example.com/m/tools/screenshots\n"
		shots = "CGO_ENABLED=0 go test -timeout 10m ./internal/screenshot\n"
	)
	for _, tc := range []struct {
		name, fail, want string
		ok               bool
	}{
		{name: "both pass", want: race + shots, ok: true},
		{name: "race run fails", fail: "-race", want: race},
		{name: "screenshot run fails", fail: "./internal/screenshot", want: race + shots},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go"), []byte(fakeGo), 0o755); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(dir, "log")
			cmd := exec.Command("bash", "test-race.sh")
			cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG="+log, "FAIL="+tc.fail)
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.ok {
				t.Errorf("error %v, want success %v\n%s", err, tc.ok, out)
			}
			got, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("runs:\n%swant:\n%s", got, tc.want)
			}
		})
	}
}

// TestRaceRunIsShared: CI and `mise run test:race` call the same script.
func TestRaceRunIsShared(t *testing.T) {
	for _, file := range []string{".github/workflows/ci.yml", "mise.toml"} {
		b, err := os.ReadFile(filepath.Join("..", file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), "scripts/test-race.sh") {
			t.Errorf("%s does not run scripts/test-race.sh", file)
		}
	}
}
