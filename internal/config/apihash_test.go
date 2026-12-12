package config

import (
	"strings"
	"testing"
)

// apiHashOf loads body as a config file and returns its APIHash.
func apiHashOf(t *testing.T, body string) string {
	t.Helper()
	p := writeFile(t, t.TempDir(), "c.toml", body)
	c, err := Load(Options{GOOS: "linux", Home: "/home/u", Getenv: env(nil), ConfigFile: p})
	if err != nil {
		t.Fatalf("Load: %v\n%s", err, body)
	}
	return c.APIHash()
}

const apiHashBase = `
timezone = "Europe/Berlin"
day_start = "04:00"

[[account]]
id = "acc-1"
name = "kompass-team"
tenant = "acme"

[[account]]
id = "acc-2"
name = "privat"

[[project]]
name = "kompass"
match = ["~/src/kompass*", "https://github.com/acme/*"]

[[project]]
name = "outdoor"
match = ["~/src/wetterwarte", "~/src/fahrtenbuch"]

[[tenant]]
name = "acme"
match = "~/src/kompass*"

[[tenant]]
name = "privat"
match = ["~/notizen"]

[worktime]
grid = "15m"

[[worktime.category]]
name = "Entwicklung"
match = ["kompass", "outdoor"]
`

// TestAPIHashFormatting: the same configuration in another layout (key
// order, quotes, line breaks, comments, defaults written out, a single
// pattern as a list, the logins in another order, colours and
// descriptions) has the same hash.
func TestAPIHashFormatting(t *testing.T) {
	base := apiHashOf(t, apiHashBase)
	if len(base) != 64 {
		t.Fatalf("hash %q", base)
	}
	same := `# the same, written differently
day_start = '04:00'
timezone  = 'Europe/Berlin'

[[account]]                      # the second login first
name = 'privat'
id = 'acc-2'

[[account]]
tenant = "acme"
name = "kompass-team"
id = "acc-1"

[[project]]
color = "blue"
description = "the route planner"
match = [
  "~/src/kompass*",              # repository and worktrees
  "https://github.com/acme/*",
]
name = "kompass"

[[project]]
name = "outdoor"
color = "#4e79a7"
match = ['~/src/wetterwarte', '~/src/fahrtenbuch']

[[tenant]]
match = ["~/src/kompass*"]
name = "acme"

[[tenant]]
name = "privat"
match = "~/notizen"

[worktime]
scope = "category"
rounding = "up"
grid = "15m"
max_gap = "20m"
min_credit = "3m"

[[worktime.category]]
color = "green"
match = ["kompass", "outdoor"]
name = "Entwicklung"
`
	if got := apiHashOf(t, same); got != base {
		t.Errorf("reformatted config: %s, want %s", got, base)
	}
}

// TestAPIHashChanges: every change that alters API answers without a new
// revision changes the hash.
func TestAPIHashChanges(t *testing.T) {
	base := apiHashOf(t, apiHashBase)
	for name, edit := range map[string][2]string{
		"project pattern":   {`"~/src/wetterwarte", "~/src/fahrtenbuch"`, `"~/src/wetterwarte"`},
		"project name":      {`name = "outdoor"`, `name = "draussen"`},
		"pattern order":     {`["~/src/kompass*", "https://github.com/acme/*"]`, `["https://github.com/acme/*", "~/src/kompass*"]`},
		"tenant rule":       {`match = ["~/notizen"]`, `match = ["~/notizen", "~/dotfiles"]`},
		"account tenant":    {`tenant = "acme"`, `tenant = "globex"`},
		"account name":      {`name = "privat"`, `name = "zuhause"`},
		"timezone":          {`timezone = "Europe/Berlin"`, `timezone = "Europe/Vienna"`},
		"day start":         {`day_start = "04:00"`, `day_start = "05:00"`},
		"grid":              {`grid = "15m"`, `grid = "30m"`},
		"worktime category": {`match = ["kompass", "outdoor"]`, `match = ["kompass"]`},
		"rounding":          {`grid = "15m"`, "grid = \"15m\"\nrounding = \"nearest\""},
		"max_gap":           {`grid = "15m"`, "grid = \"15m\"\nmax_gap = \"25m\""},
		"min_credit":        {`grid = "15m"`, "grid = \"15m\"\nmin_credit = \"5m\""},
		"rounding scope":    {`grid = "15m"`, "grid = \"15m\"\nscope = \"project\""},
	} {
		if !strings.Contains(apiHashBase, edit[0]) {
			t.Fatalf("%s: %q not in the base config", name, edit[0])
		}
		if got := apiHashOf(t, strings.Replace(apiHashBase, edit[0], edit[1], 1)); got == base {
			t.Errorf("%s: hash unchanged", name)
		}
	}
	// The order of the definitions matters: the first match wins.
	kompass := "[[project]]\nname = \"kompass\"\nmatch = [\"~/src/kompass*\", \"https://github.com/acme/*\"]\n"
	outdoor := "[[project]]\nname = \"outdoor\"\nmatch = [\"~/src/wetterwarte\", \"~/src/fahrtenbuch\"]\n"
	if !strings.Contains(apiHashBase, kompass+"\n"+outdoor) {
		t.Fatal("definitions not found in the base config")
	}
	if apiHashOf(t, strings.Replace(apiHashBase, kompass+"\n"+outdoor, outdoor+"\n"+kompass, 1)) == base {
		t.Error("definitions in another order: hash unchanged")
	}
}
