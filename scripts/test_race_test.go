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
  printf '%s\n' example.com/m/internal/store example.com/m/internal/store/rawz example.com/m/internal/screenshot example.com/m/tools/screenshots
  exit 0
fi
echo "CGO_ENABLED=$CGO_ENABLED go $*" >>"$LOG"
case "$*" in *"${FAIL:-never}"*) exit 1 ;; esac
`

// TestRaceRun: test-race.sh runs every package under the race detector
// except internal/screenshot, which runs without it (#622). "store" and
// "rest" are the two halves CI runs as parallel jobs; together they cover
// what "all" runs. A failure of any run fails the script.
func TestRaceRun(t *testing.T) {
	const (
		race  = "CGO_ENABLED=1 go test -race -timeout 20m example.com/m/internal/store example.com/m/internal/store/rawz example.com/m/tools/screenshots\n"
		store = "CGO_ENABLED=1 go test -race -timeout 20m ./internal/store\n"
		rest  = "CGO_ENABLED=1 go test -race -timeout 20m example.com/m/internal/store/rawz example.com/m/tools/screenshots\n"
		shots = "CGO_ENABLED=0 go test -timeout 10m ./internal/screenshot\n"
	)
	for _, tc := range []struct {
		name, part, fail, want string
		ok                     bool
	}{
		{name: "all", want: race + shots, ok: true},
		{name: "store", part: "store", want: store, ok: true},
		{name: "rest", part: "rest", want: rest + shots, ok: true},
		{name: "unknown part", part: "stroe"},
		{name: "race run fails", fail: "-race", want: race},
		{name: "store run fails", part: "store", fail: "-race", want: store},
		{name: "screenshot run fails", fail: "./internal/screenshot", want: race + shots},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go"), []byte(fakeGo), 0o755); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(dir, "log")
			args := []string{"test-race.sh"}
			if tc.part != "" {
				args = append(args, tc.part)
			}
			cmd := exec.Command("bash", args...)
			cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG="+log, "FAIL="+tc.fail)
			out, err := cmd.CombinedOutput()
			if (err == nil) != tc.ok {
				t.Errorf("error %v, want success %v\n%s", err, tc.ok, out)
			}
			got, err := os.ReadFile(log)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("runs:\n%swant:\n%s", got, tc.want)
			}
		})
	}
}

// TestRaceRunIsShared: CI runs both halves of the script, `mise run
// test:race` all of it.
func TestRaceRunIsShared(t *testing.T) {
	for file, calls := range map[string][]string{
		".github/workflows/ci.yml": {"scripts/test-race.sh rest\n", "scripts/test-race.sh store\n"},
		"mise.toml":                {`run = "scripts/test-race.sh"`},
	} {
		b, err := os.ReadFile(filepath.Join("..", file))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range calls {
			if !strings.Contains(string(b), c) {
				t.Errorf("%s lacks %q", file, c)
			}
		}
	}
}
