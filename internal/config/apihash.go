package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// APIHash returns the SHA-256 (hex) of everything in the configuration
// that changes answers of the web API (serve) without a new revision of
// the archive: the [[project]] definitions (name and patterns, in order:
// the first match wins), temp_dirs, the [[tenant]] rules (in order), the logins
// ([[account]], [accounts]: names, groups, tenants), the time zone, the
// day start and the working-time settings of [worktime] (grid, rounding,
// scope, categories with their patterns, max_gap, min_credit). Colours,
// descriptions and everything else are left out. The hash is taken over a
// canonical JSON form of the parsed values, so it is the same after a
// restart and whatever the formatting, comments or key order of the file;
// a reader that sees it change reads from the start (/v1/health
// config_hash).
func (c *Config) APIHash() string {
	type rule struct {
		Name  string   `json:"name"`
		Match []string `json:"match"`
	}
	type account struct {
		ID           string `json:"id"`
		Organization string `json:"organization"`
		Name         string `json:"name"`
		Group        string `json:"group"`
		Tenant       string `json:"tenant"`
	}
	type worktime struct {
		MaxGap     int64  `json:"max_gap_seconds"`
		MinCredit  int64  `json:"min_credit_seconds"`
		Grid       int64  `json:"grid_seconds"`
		Rounding   string `json:"rounding"`
		Scope      string `json:"scope"`
		Categories []rule `json:"categories"`
	}
	var doc struct {
		Projects    []rule            `json:"projects"`
		TempDirs    []string          `json:"temp_dirs"`
		Tenants     []rule            `json:"tenants"`
		Accounts    []account         `json:"accounts"`
		AccountMap  map[string]string `json:"account_names"`
		Timezone    string            `json:"timezone"`
		DayStartSec int64             `json:"day_start_seconds"`
		Worktime    worktime          `json:"worktime"`
	}
	match := func(l StringList) []string { return append([]string{}, l...) }
	doc.Projects = make([]rule, 0, len(c.Projects))
	for _, p := range c.Projects {
		doc.Projects = append(doc.Projects, rule{p.Name, match(p.Match)})
	}
	doc.TempDirs = append([]string{}, c.TempDirs...)
	doc.Tenants = make([]rule, 0, len(c.Tenants))
	for _, t := range c.Tenants {
		doc.Tenants = append(doc.Tenants, rule{t.Name, match(t.Match)})
	}
	// The logins resolve by their IDs, not by their order in the file.
	doc.Accounts = make([]account, 0, len(c.AccountEntries))
	for _, a := range c.AccountEntries {
		doc.Accounts = append(doc.Accounts, account(a))
	}
	sort.Slice(doc.Accounts, func(i, j int) bool {
		a, b := doc.Accounts[i], doc.Accounts[j]
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		if a.Organization != b.Organization {
			return a.Organization < b.Organization
		}
		return a.Name+"\x00"+a.Group+"\x00"+a.Tenant < b.Name+"\x00"+b.Group+"\x00"+b.Tenant
	})
	doc.AccountMap = map[string]string{}
	for k, v := range c.Accounts {
		doc.AccountMap[k] = v // encoding/json sorts the keys of a map
	}
	doc.Timezone = c.Timezone
	doc.DayStartSec = int64(c.DayStartOffset().Seconds())
	// The effective settings: a value left out and its default written
	// out are the same.
	w := doc.Worktime
	if s, err := c.WorktimeSettings(); err == nil {
		w.MaxGap, w.MinCredit, w.Grid = int64(s.MaxGap.Seconds()), int64(s.MinCredit.Seconds()), int64(s.Grid.Seconds())
		w.Rounding, w.Scope = s.Rounding.String(), s.Scope.String()
	} else {
		ww := c.Worktime
		w.MaxGap, w.MinCredit, w.Grid = int64(ww.MaxGap.Seconds()), int64(ww.MinCredit.Seconds()), int64(ww.Grid.Seconds())
		w.Rounding, w.Scope = ww.Rounding, ww.Scope
	}
	w.Categories = make([]rule, 0, len(c.Worktime.Categories))
	for _, cat := range c.Worktime.Categories {
		w.Categories = append(w.Categories, rule{cat.Name, match(cat.Match)})
	}
	doc.Worktime = w
	b, err := json.Marshal(doc)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
