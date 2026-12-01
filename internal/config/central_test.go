package config

import (
	"strings"
	"testing"
)

// TestCentral: [central] defaults to off; a push mode needs a URL, an
// HTTPS URL a token file; paths are expanded; Problems reports a wrong
// value.
func TestCentral(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		problem       string
		want          Central
	}{
		{"default", "", "", Central{Push: "off"}},
		{"https", "[central]\nurl = \"https://archive.example:8787\"\ntoken_file = \"~/tok\"\nca = \"~/ca.pem\"\npush = \"hook\"\n", "",
			Central{URL: "https://archive.example:8787", TokenFile: "/home/u/tok", CA: "/home/u/ca.pem", Push: "hook"}},
		{"directory", "[central]\nurl = \"/mnt/outbox\"\npush = \"manual\"\n", "", Central{URL: "/mnt/outbox", Push: "manual"}},
		{"file url", "[central]\nurl = \"file:///mnt/outbox\"\npush = \"manual\"\n", "", Central{URL: "file:///mnt/outbox", Push: "manual"}},
		{"off ignores the rest", "[central]\nurl = \"nonsense\"\n", "", Central{URL: "nonsense", Push: "off"}},
		{"unknown mode", "[central]\npush = \"always\"\n", "central.push \"always\"", Central{}},
		{"no url", "[central]\npush = \"hook\"\n", "needs central.url", Central{}},
		{"https without token", "[central]\nurl = \"https://a\"\npush = \"manual\"\n", "needs central.token_file", Central{}},
		{"relative directory", "[central]\nurl = \"outbox\"\npush = \"manual\"\n", "absolute directory", Central{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil),
				Hostname: func() (string, error) { return "host-a", nil }}
			if tc.content != "" {
				opts.ConfigFile = writeFile(t, t.TempDir(), "c.toml", tc.content)
			}
			c, err := Load(opts)
			if err != nil {
				t.Fatal(err)
			}
			var problems []string
			for _, p := range c.Problems() {
				problems = append(problems, p.Error())
			}
			got := strings.Join(problems, "; ")
			if tc.problem != "" {
				if !strings.Contains(got, tc.problem) {
					t.Errorf("problems = %q, want %q", got, tc.problem)
				}
				return
			}
			if got != "" {
				t.Errorf("problems = %q", got)
			}
			if c.Central != tc.want {
				t.Errorf("central = %+v, want %+v", c.Central, tc.want)
			}
		})
	}
}
