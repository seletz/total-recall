package configview

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// poolPage shows the live sync of a pool (experimental): what this host
// pushes ([central], push_state: target, last push, position, backlog,
// failures) and, on the central archive, what it received from each host
// (pool_hosts: last seen, deliveries, conflicts, clock). Like the status
// page it has no state of its own.
type poolPage struct{}

func (poolPage) title() string                            { return "pool" }
func (p poolPage) update(*Model, tea.Msg) (page, tea.Cmd) { return p, nil }
func (p poolPage) reload(*Model) (page, tea.Cmd)          { return p, nil }
func (poolPage) focused() bool                            { return false }
func (poolPage) shortHelp(*Model) []key.Binding           { return nil }
func (poolPage) fullHelp(*Model) [][]key.Binding          { return nil }
func (poolPage) cursor(int) *tea.Cursor                   { return nil }
func (poolPage) view(m *Model, width, height int) string  { return m.poolView(width, height) }

// usesPool reports whether the live sync is in use: [central] push is
// set, or the archive pushed or received (schema v13). Only then the
// config view has the pool page.
func usesPool(opts Options) bool {
	if c := opts.Config; c != nil && c.Central.Push != "" && c.Central.Push != "off" {
		return true
	}
	if opts.Store == nil {
		return false
	}
	ctx := context.Background()
	if p, err := opts.Store.PushStates(ctx); err == nil && len(p) > 0 {
		return true
	}
	h, err := opts.Store.PoolHosts(ctx)
	return err == nil && len(h) > 0
}

// poolView renders the push rows of this host, then the table of the
// hosts the archive received from.
func (m Model) poolView(width, height int) string {
	cfg, s := m.opts.Config, m.state
	muted, warn := m.th.Muted.Render, m.th.Error.Render
	var rows [][2]string
	add := func(label, value string) { rows = append(rows, [2]string{label, value}) }
	if cfg != nil {
		switch mode := cfg.Central.Push; mode {
		case "off", "":
			add("push", "off  "+muted("[central] push = manual or hook and url (settings) to deliver to a central archive"))
		default:
			add("push", mode+"  "+muted("to "+m.tildeText(cfg.Central.URL)))
		}
	}
	switch {
	case !s.loaded:
		add("", muted("loading…"))
	case s.pending():
		add("", warn("migration pending: the live sync needs the new schema (actions)"))
	}
	for i, p := range s.pushes {
		add("target", p.Target)
		if p.LastPush.IsZero() {
			add("last push", muted("never"))
		} else {
			add("last push", p.LastPush.In(m.opts.Location).Format("2006-01-02 15:04")+"  "+muted(age(m.now(), p.LastPush)))
		}
		add("position", fmt.Sprintf("%d events, %d meta records, %d memory versions", p.Sync.Events, p.Sync.Meta, p.Sync.Memory)+
			"  "+muted("revision "+strconv.FormatInt(p.Sync.Rev, 10)))
		if i < len(s.backlog) {
			b := s.backlog[i]
			if b.Total() == 0 {
				add("backlog", "none")
			} else {
				add("backlog", fmt.Sprintf("%d events, %d meta records, %d memory versions, %d changed rows", b.Events, b.Meta, b.Memory, b.Changed)+
					"  "+muted("the next push delivers them"))
			}
		}
		if p.Failures > 0 {
			add("failures", warn(fmt.Sprintf("%d since the last push", p.Failures))+"  "+muted(p.LastError))
		}
	}
	if s.loaded && !s.pending() && len(s.pushes) == 0 && cfg != nil && cfg.Central.Push != "off" && cfg.Central.Push != "" {
		add("target", muted("not pushed yet: total-recall push"))
	}
	label := 0
	for _, r := range rows {
		label = max(label, lipgloss.Width(r[0]))
	}
	label = max(label, lipgloss.Width("hosts"))
	lines := make([]string, 0, len(rows)+len(s.hosts)+4)
	for _, r := range rows {
		lines = append(lines, m.line(" "+m.th.Label.Render(pad(r[0], label))+"  "+r[1], width))
	}
	lines = append(lines, "")
	head := " " + m.th.Label.Render(pad("hosts", label)) + "  "
	if len(s.hosts) == 0 {
		lines = append(lines, m.line(head+muted("none: a central archive lists here the hosts that deliver to it (total-recall receive)"), width))
		return strings.Join(lines, "\n")
	}
	lines = append(lines, m.line(head+fmt.Sprintf("%d hosts deliver to this archive", len(s.hosts)), width))
	table := [][]string{{"HOST", "LAST SEEN", "LAST DELIVERY", "DELIVERIES", "EVENTS", "CONFLICTS", "CLOCK"}}
	for _, h := range s.hosts {
		delivery := "never"
		if !h.LastDelivery.IsZero() {
			delivery = h.LastDelivery.In(m.opts.Location).Format("2006-01-02 15:04")
		}
		clock := "unknown"
		if h.ClockSkew != nil {
			clock = skewText(*h.ClockSkew)
		}
		table = append(table, []string{h.Host, age(m.now(), h.LastSeen), delivery, strconv.FormatInt(h.Deliveries, 10),
			strconv.FormatInt(h.Events, 10), strconv.FormatInt(h.Conflicts, 10), clock})
	}
	widths := make([]int, len(table[0]))
	for _, r := range table {
		for i, c := range r {
			widths[i] = max(widths[i], lipgloss.Width(c))
		}
	}
	for i, r := range table {
		cells := make([]string, len(r))
		for j, c := range r {
			cells[j] = pad(c, widths[j])
		}
		text := "   " + strings.TrimRight(strings.Join(cells, "  "), " ")
		if i == 0 {
			text = m.th.Label.Render(text)
		} else if h := s.hosts[i-1]; h.Conflicts > 0 || (h.ClockSkew != nil && (*h.ClockSkew > maxSkew || *h.ClockSkew < -maxSkew)) {
			text = warn(text)
		}
		lines = append(lines, m.line(text, width))
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// maxSkew is the clock difference the page marks, as receive warns
// (central.DefaultMaxSkew).
const maxSkew = 30 * time.Second

// skewText is a clock difference: "in sync" within a second, else the
// difference with its sign (ahead of the receiver: +).
func skewText(d time.Duration) string {
	if d > -time.Second && d < time.Second {
		return "in sync"
	}
	sign := "+"
	if d < 0 {
		sign, d = "-", -d
	}
	return sign + d.Round(time.Second).String()
}
