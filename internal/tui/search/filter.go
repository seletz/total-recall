package search

import (
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/store"
)

// actors are the actor filter cycle; "" means all.
var actors = []string{"", "human", "agent", "peer", "automation", "tool"}

// attachKinds are the attachment filter cycle: off, any attachment, only
// images, only documents.
var attachKinds = []string{"", "any", "image", "document"}

// span is one entry of the time filter cycle; a zero Duration means all.
type span struct {
	label string
	d     time.Duration
}

var spans = []span{
	{"all", 0},
	{"7d", 7 * 24 * time.Hour},
	{"30d", 30 * 24 * time.Hour},
	{"90d", 90 * 24 * time.Hour},
}

// filters are the toggles of the hit list. The zero value filters nothing.
type filters struct {
	actor  int    // index into actors
	attach int    // index into attachKinds; 0 is off
	span   int    // index into spans
	repo   string // substring of remote URL, git root or cwd
	raw    bool   // FTS5 syntax passed through
	// hosts are the hosts of a pool archive (more than one, else nil);
	// host is 0 for all, i for hosts[i-1].
	hosts []string
	host  int
	// tenants are the tenants of the archive's sessions (nil without);
	// tenant is 0 for all, i for tenants[i-1].
	tenants []string
	tenant  int
	// harnesses are the harnesses of the archive's sessions, offered with
	// more than one; harness is 0 for all, i for harnesses[i-1].
	harnesses []string
	harness   int
}

// nextHost steps the host filter: all, then every host.
func (f *filters) nextHost() { f.host = (f.host + 1) % (len(f.hosts) + 1) }

// nextTenant steps the tenant filter: all, then every tenant.
func (f *filters) nextTenant() { f.tenant = (f.tenant + 1) % (len(f.tenants) + 1) }

// nextHarness steps the harness filter: all, then every harness.
func (f *filters) nextHarness() { f.harness = (f.harness + 1) % (len(f.harnesses) + 1) }

// harnessName is the harness kept, "" for all.
func (f filters) harnessName() string {
	if f.harness == 0 || f.harness > len(f.harnesses) {
		return ""
	}
	return f.harnesses[f.harness-1]
}

// segment is one filter of the label: its kind (actor, since, repo, attach,
// raw) and its text.
type segment struct {
	kind, text string
}

// segments are the parts of the label, in order; the attachment filter and
// raw show only while they are on.
func (f filters) segments() []segment {
	actor, repo := actors[f.actor], f.repo
	if actor == "" {
		actor = "all"
	}
	if repo == "" {
		repo = "*"
	}
	out := []segment{{"actor", "actor: " + actor}, {"since", "since: " + spans[f.span].label}, {"repo", "repo: " + repo}}
	if len(f.hosts) > 1 {
		host := "*"
		if f.host > 0 {
			host = f.hosts[f.host-1]
		}
		out = append(out, segment{"host", "host: " + host})
	}
	if len(f.tenants) > 0 {
		tenant := "*"
		if f.tenant > 0 {
			tenant = f.tenants[f.tenant-1]
		}
		out = append(out, segment{"tenant", "tenant: " + tenant})
	}
	if len(f.harnesses) > 1 {
		harness := "*"
		if h := f.harnessName(); h != "" {
			harness = h
		}
		out = append(out, segment{"harness", "harness: " + harness})
	}
	if k := attachKinds[f.attach]; k != "" {
		out = append(out, segment{"attach", "attach: " + k})
	}
	if f.raw {
		out = append(out, segment{"raw", "raw"})
	}
	return out
}

// label is the text shown at the right end of the input line.
func (f filters) label() string {
	segs := f.segments()
	texts := make([]string, len(segs))
	for i, s := range segs {
		texts[i] = s.text
	}
	return strings.Join(texts, "  ")
}

// attachment returns the attachment filter for the store, nil when it is
// off. The actor is the actor of the event with the attachment: the actor
// filter doubles as that (human for what the user pasted, tool for the
// screenshots of tool results).
func (f filters) attachment() *store.AttachmentFilter {
	if f.attach == 0 {
		return nil
	}
	kind, _ := store.ParseAttachmentKind(attachKinds[f.attach])
	return &store.AttachmentFilter{Kind: kind, Actor: actors[f.actor]}
}

// apply writes the filters into a search filter; now anchors the time span.
func (f filters) apply(sf *store.SearchFilter, now time.Time) {
	sf.Actor = actors[f.actor]
	sf.Repo = f.repo
	sf.Raw = f.raw
	if f.host > 0 {
		sf.Host = f.hosts[f.host-1]
	}
	if f.tenant > 0 {
		sf.Tenant = f.tenants[f.tenant-1]
	}
	sf.Harness = f.harnessName()
	if d := spans[f.span].d; d > 0 {
		sf.Since = now.Add(-d)
	}
}

// terms returns the words of query that the preview and the detail view
// highlight. In raw mode FTS5 operators, quotes, parentheses and prefix
// stars are dropped; otherwise every whitespace-separated word is a term,
// as the store searches for each of them literally.
func terms(query string, raw bool) []string {
	var out []string
	for _, f := range strings.Fields(query) {
		if raw {
			f = strings.Trim(f, `"*(),`)
			switch strings.ToUpper(f) {
			case "", "AND", "OR", "NOT", "NEAR":
				continue
			}
			if strings.HasPrefix(strings.ToUpper(f), "NEAR(") {
				f = f[len("NEAR("):]
			}
		}
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// filterNames maps the kind of a label segment to the filter of the store
// that the types may not apply.
var filterNames = map[string]string{"actor": store.FilterActor, "attach": store.FilterAttachment, "raw": store.FilterRaw, "tenant": store.FilterTenant, "harness": store.FilterHarness}

// filterSegments are the segments of the label with a note on every active
// filter that a selected type does not apply: "actor: agent (not input)".
// A filter is never dropped without a word (#373).
func (m Model) filterSegments() []segment {
	segs := m.filters.segments()
	for i, s := range segs {
		name, ok := filterNames[s.kind]
		if !ok || (s.kind == "actor" && m.filters.actor == 0) || (s.kind == "tenant" && m.filters.tenant == 0) || (s.kind == "harness" && m.filters.harness == 0) {
			continue
		}
		var ignored []string
		for _, t := range m.types {
			if t == store.TypeImage || t == store.TypeDocument {
				if s.kind == "attach" {
					continue // they are the attachment filter themselves
				}
			}
			if !store.Supports(t, name) {
				ignored = append(ignored, string(t))
			}
		}
		if len(ignored) > 0 {
			segs[i].text += " (not " + strings.Join(ignored, ", ") + ")"
		}
	}
	return segs
}

// filterLabel is the label of the input line.
func (m Model) filterLabel() string {
	segs := m.filterSegments()
	texts := make([]string, len(segs))
	for i, s := range segs {
		texts[i] = s.text
	}
	return strings.Join(texts, "  ")
}
