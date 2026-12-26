package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// A key of the user that a newer default wanted is named by doctor, as a
// hint: nothing is broken.
func TestDoctorYieldedKeys(t *testing.T) {
	t.Parallel()
	const want = "keys.session_handoff has no key h: it is your keys.session_memory"
	for _, args := range [][]string{{"doctor"}, {"doctor", "--json"}} {
		e := newTestEnv(t)
		appendConfig(t, e, "\n[keys]\nsession_memory = \"h\"\n")
		r := e.run(t, "", args...)
		if strings.Contains(r.stdout+r.stderr, "config problems") {
			t.Fatalf("a problem, not a hint:\n%s%s", r.stdout, r.stderr)
		}
		text := r.stdout
		if len(args) == 2 {
			text = r.stderr
			var reports []DoctorReportJSON
			if err := json.Unmarshal([]byte(r.stdout), &reports); err != nil || len(reports) == 0 || len(reports[0].KeyHints) != 1 {
				t.Fatalf("key_hints: %v\n%s", err, r.stdout)
			}
		}
		if !strings.Contains(text, want) {
			t.Errorf("%v lacks the hint:\n%s", args, text)
		}
	}
}
