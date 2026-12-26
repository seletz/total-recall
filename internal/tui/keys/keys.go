// Package keys is the catalogue of every key-bound action of the TUI: its
// name, the view it belongs to, its default keys and its help text. The
// config package validates the [keys] table against it, the views build
// their key maps from it, so the footer and the help overlay always show
// the keys that are in effect.
//
// Defaults are chosen for a German Mac keyboard: no action depends on a
// key that needs the option key there ([ ] { } | \ ~ @); such keys only
// ever come second. ctrl+c quits everywhere and cannot be rebound.
package keys

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// Context is the view an action belongs to. Keys of one context may not
// collide; global keys apply in every view and may not be reused by one.
type Context string

// Contexts, in the order of the help overlay and the docs.
const (
	Global   Context = "global"
	Search   Context = "search"
	Session  Context = "session"
	Memory   Context = "memory"
	Attach   Context = "attach"
	Stats    Context = "stats"
	Activity Context = "activity"
	Day      Context = "day"
	Config   Context = "config"
	Handoff  Context = "handoff"
)

// Action is one key-bound action.
type Action struct {
	Name    string
	Context Context
	// Keys are the default bindings, the most convenient one first: it
	// is the one the footer names in a group.
	Keys []string
	// Help is the description in the footer and the help overlay.
	Help string
	// Yields marks a default added after [keys] tables existed: where one
	// of its keys is taken by a key the user set, the user's wins and the
	// action loses that key instead of a conflict (see Resolve, Yielded).
	Yields bool
}

// Yield is a default key an action lost to a key the user set.
type Yield struct{ Action, Key, TakenBy string }

// unbound marks the key of an action without one: no keyboard sends it, a
// click on the footer hint does (see Binding and Press).
const unbound = "unbound:"

// Action names: the keys of the [keys] table, prefixed with their context.
const (
	GlobalSearch   = "global_search"
	GlobalStats    = "global_stats"
	GlobalActivity = "global_activity"
	GlobalHelp     = "global_help"
	GlobalBack     = "global_back"
	GlobalQuit     = "global_quit"
	GlobalReload   = "global_reload"
	GlobalConfig   = "global_config"
	GlobalMemory   = "global_memory"

	SearchFocus = "search_focus"
	SearchOpen  = "search_open"
	SearchUp    = "search_up"
	SearchDown  = "search_down"
	SearchActor = "search_actor"
	SearchTime  = "search_time"
	SearchRepo  = "search_repo"
	SearchRaw   = "search_raw"

	SearchTypeEvent   = "search_type_event"
	SearchTypeSession = "search_type_session"
	SearchTypeMemory  = "search_type_memory"
	// The finer event types (#344).
	SearchTypeInput      = "search_type_input"
	SearchTypeAnswer     = "search_type_answer"
	SearchTypeToolCall   = "search_type_tool_call"
	SearchTypeToolResult = "search_type_tool_result"
	SearchTypeImage      = "search_type_image"
	SearchTypeDocument   = "search_type_document"
	SearchTypeFile       = "search_type_file"
	SearchPin            = "search_pin"
	SearchProject        = "search_project"
	SearchAttach         = "search_attach"
	SearchHasAttach      = "search_has_attachment"
	SearchHost           = "search_host"
	SearchTenant         = "search_tenant"
	SearchHarness        = "search_harness"

	SessionUp       = "session_up"
	SessionDown     = "session_down"
	SessionPageUp   = "session_page_up"
	SessionPageDown = "session_page_down"
	SessionHalfUp   = "session_half_up"
	SessionHalfDown = "session_half_down"
	SessionTop      = "session_top"
	SessionBottom   = "session_bottom"
	SessionNext     = "session_next"
	SessionPrev     = "session_prev"
	SessionTools    = "session_tools"
	SessionCopy     = "session_copy"
	SessionAttach   = "session_attach"
	SessionMemory   = "session_memory"
	SessionHandoff  = "session_handoff"

	MemoryUp       = "memory_up"
	MemoryDown     = "memory_down"
	MemoryOpen     = "memory_open"
	MemoryPageUp   = "memory_page_up"
	MemoryPageDown = "memory_page_down"
	MemoryDiff     = "memory_diff"
	MemoryBase     = "memory_base"
	MemoryTimeline = "memory_timeline"
	MemoryTenant   = "memory_tenant"
	MemoryHandoff  = "memory_handoff"

	HandoffUp       = "handoff_up"
	HandoffDown     = "handoff_down"
	HandoffPageUp   = "handoff_page_up"
	HandoffPageDown = "handoff_page_down"
	HandoffTop      = "handoff_top"
	HandoffBottom   = "handoff_bottom"
	HandoffCopy     = "handoff_copy"
	HandoffSave     = "handoff_save"
	HandoffHarness  = "handoff_harness"
	HandoffLines    = "handoff_lines"
	HandoffTenant   = "handoff_tenant"
	HandoffUser     = "handoff_user"

	AttachPrev     = "attach_prev"
	AttachNext     = "attach_next"
	AttachUp       = "attach_up"
	AttachDown     = "attach_down"
	AttachPageUp   = "attach_page_up"
	AttachPageDown = "attach_page_down"
	AttachOpen     = "attach_open"

	StatsDays      = "stats_days"
	StatsWeeks     = "stats_weeks"
	StatsMonths    = "stats_months"
	StatsProject   = "stats_project"
	StatsAgent     = "stats_agent"
	StatsDirectory = "stats_directory"
	StatsEarlier   = "stats_earlier"
	StatsLater     = "stats_later"
	StatsZoomOut   = "stats_zoom_out"
	StatsZoomIn    = "stats_zoom_in"
	StatsMetric    = "stats_metric"
	StatsHeatmap   = "stats_heatmap"
	StatsGraphics  = "stats_graphics"
	StatsHost      = "stats_host"
	StatsTenant    = "stats_tenant"
	StatsTenantSel = "stats_tenant_filter"
	StatsHarness   = "stats_harness"

	ActivityDay      = "activity_day"
	ActivityWeek     = "activity_week"
	ActivityMonth    = "activity_month"
	ActivityEarlier  = "activity_earlier"
	ActivityLater    = "activity_later"
	ActivityCurrent  = "activity_current"
	ActivityLast     = "activity_last"
	ActivityHuman    = "activity_human"
	ActivityFigures  = "activity_figures"
	ActivityProjects = "activity_projects"
	ActivityOrder    = "activity_order"
	ActivityUp       = "activity_up"
	ActivityDown     = "activity_down"
	ActivitySelUp    = "activity_select_up"
	ActivitySelDown  = "activity_select_down"
	ActivityOpen     = "activity_open"
	ActivityHost     = "activity_host"
	ActivityTenant   = "activity_tenant"
	ActivityHarness  = "activity_harness"

	DayUp     = "day_up"
	DayDown   = "day_down"
	DayPrev   = "day_prev"
	DayNext   = "day_next"
	DayOpen   = "day_open"
	DayToggle = "day_toggle"
	DayHuman  = "day_human"

	ConfigNext    = "config_next"
	ConfigPrev    = "config_prev"
	ConfigUp      = "config_up"
	ConfigDown    = "config_down"
	ConfigTop     = "config_top"
	ConfigBottom  = "config_bottom"
	ConfigSelect  = "config_select"
	ConfigDefault = "config_default"
	ConfigConfirm = "config_confirm"
	ConfigCopy    = "config_copy"
	ConfigEditor  = "config_editor"
	ConfigAdd     = "config_add"
	ConfigRemove  = "config_remove"
	ConfigMoveUp  = "config_move_up"
	ConfigMoveDn  = "config_move_down"
	ConfigPattern = "config_pattern"
)

// Actions is the catalogue, in the order of the docs and of `config show`.
var Actions = []Action{
	{GlobalSearch, Global, []string{"1"}, "search", false},
	{GlobalStats, Global, []string{"2"}, "stats", false},
	{GlobalActivity, Global, []string{"3"}, "activity", false},
	{GlobalHelp, Global, []string{"?"}, "help", false},
	{GlobalBack, Global, []string{"esc"}, "back", false},
	{GlobalQuit, Global, []string{"q"}, "quit", false},
	{GlobalReload, Global, []string{"R"}, "reload", false},
	{GlobalConfig, Global, []string{"4"}, "config", false},
	{GlobalMemory, Global, []string{"5"}, "memory", false},

	{SearchFocus, Search, []string{"tab", "shift+tab"}, "input ↔ list", false},
	{SearchOpen, Search, []string{"enter"}, "open", false},
	{SearchUp, Search, []string{"up", "k"}, "up", false},
	{SearchDown, Search, []string{"down", "j"}, "down", false},
	{SearchActor, Search, []string{"a"}, "actor", false},
	{SearchTime, Search, []string{"t"}, "time", false},
	{SearchRepo, Search, []string{"r"}, "repo", false},
	{SearchRaw, Search, []string{"ctrl+r"}, "raw fts", false},
	{SearchTypeEvent, Search, []string{"e"}, "events", false},
	{SearchTypeSession, Search, []string{"s"}, "sessions", false},
	{SearchTypeMemory, Search, []string{"m"}, "memory", false},
	{SearchTypeInput, Search, []string{"u"}, "your input", false},
	{SearchTypeAnswer, Search, []string{"g"}, "answers", false},
	{SearchTypeToolCall, Search, []string{"c"}, "tool calls", false},
	{SearchTypeToolResult, Search, []string{"o"}, "tool results", false},
	{SearchTypeImage, Search, []string{"I"}, "images", false},
	{SearchTypeDocument, Search, []string{"D"}, "documents", false},
	{SearchTypeFile, Search, []string{"f"}, "files", false},
	{SearchPin, Search, []string{"p"}, "pin project of hit", false},
	{SearchProject, Search, []string{"P"}, "choose project", false},
	{SearchAttach, Search, []string{"v"}, "view attachments", false},
	{SearchHasAttach, Search, []string{"i"}, "attached", false},
	{SearchHost, Search, []string{"H"}, "host (pool archive)", false},
	{SearchTenant, Search, []string{"T"}, "tenant", false},
	{SearchHarness, Search, []string{"C"}, "harness filter", false},

	{SessionUp, Session, []string{"up", "k"}, "up", false},
	{SessionDown, Session, []string{"down", "j"}, "down", false},
	{SessionPageUp, Session, []string{"b", "pgup"}, "page up", false},
	{SessionPageDown, Session, []string{"f", "pgdown", "space"}, "page down", false},
	{SessionHalfUp, Session, []string{"u", "ctrl+u"}, "½ page up", false},
	{SessionHalfDown, Session, []string{"d", "ctrl+d"}, "½ page down", false},
	{SessionTop, Session, []string{"g", "home"}, "top", false},
	{SessionBottom, Session, []string{"G", "end"}, "bottom", false},
	{SessionNext, Session, []string{"n"}, "next hit", false},
	{SessionPrev, Session, []string{"N"}, "previous hit", false},
	{SessionTools, Session, []string{"T"}, "tools", false},
	{SessionCopy, Session, []string{"y"}, "copy id", false},
	{SessionAttach, Session, []string{"v"}, "view attachments", false},
	{SessionMemory, Session, []string{"M"}, "memory", false},
	{SessionHandoff, Session, []string{"h"}, "handoff", true},

	{MemoryUp, Memory, []string{"up", "k"}, "up", false},
	{MemoryDown, Memory, []string{"down", "j"}, "down", false},
	{MemoryOpen, Memory, []string{"enter"}, "history of file", false},
	{MemoryPageUp, Memory, []string{"b", "pgup"}, "page up", false},
	{MemoryPageDown, Memory, []string{"f", "pgdown", "space"}, "page down", false},
	{MemoryDiff, Memory, []string{"d"}, "diff", false},
	{MemoryBase, Memory, []string{"c"}, "compare", false},
	{MemoryTimeline, Memory, []string{"t"}, "timeline", false},
	{MemoryTenant, Memory, []string{"T"}, "tenant (list)", false},
	{MemoryHandoff, Memory, []string{"h"}, "handoff (list)", true},

	{AttachPrev, Attach, []string{"left", "p"}, "previous attachment", false},
	{AttachNext, Attach, []string{"right", "n"}, "next attachment", false},
	{AttachUp, Attach, []string{"up", "k"}, "scroll up", false},
	{AttachDown, Attach, []string{"down", "j"}, "scroll down", false},
	{AttachPageUp, Attach, []string{"b", "pgup"}, "page up", false},
	{AttachPageDown, Attach, []string{"f", "pgdown", "space"}, "page down", false},
	{AttachOpen, Attach, []string{"o", "enter"}, "open externally", false},

	{StatsDays, Stats, []string{"d"}, "days", false},
	{StatsWeeks, Stats, []string{"w"}, "weeks", false},
	{StatsMonths, Stats, []string{"m"}, "months", false},
	{StatsProject, Stats, []string{"p"}, "by project", false},
	{StatsAgent, Stats, []string{"a"}, "by agent", false},
	{StatsDirectory, Stats, []string{"v"}, "by directory", false},
	{StatsEarlier, Stats, []string{"left", ",", "["}, "earlier", false},
	{StatsLater, Stats, []string{"right", ".", "]"}, "later", false},
	{StatsZoomOut, Stats, []string{"-"}, "zoom out", false},
	{StatsZoomIn, Stats, []string{"+", "="}, "zoom in", false},
	{StatsMetric, Stats, []string{"e"}, "metric", false},
	{StatsHeatmap, Stats, []string{"h"}, "heatmap", false},
	{StatsGraphics, Stats, []string{"g"}, "graphics", false},
	{StatsHost, Stats, []string{"o"}, "by host (pool archive)", false},
	{StatsTenant, Stats, []string{"t"}, "by tenant", false},
	{StatsTenantSel, Stats, []string{"T"}, "tenant filter", false},
	{StatsHarness, Stats, []string{"C"}, "harness filter", false},

	{ActivityDay, Activity, []string{"d"}, "one day", false},
	{ActivityWeek, Activity, []string{"w"}, "one week", false},
	{ActivityMonth, Activity, []string{"m"}, "one month", false},
	{ActivityEarlier, Activity, []string{"left", ",", "["}, "earlier", false},
	{ActivityLater, Activity, []string{"right", ".", "]"}, "later", false},
	{ActivityCurrent, Activity, []string{"c"}, "this day/week/month", false},
	{ActivityLast, Activity, []string{"l"}, "last day/week/month", false},
	{ActivityHuman, Activity, []string{"h"}, "human/all events", false},
	{ActivityFigures, Activity, []string{"s"}, "summary figures", false},
	{ActivityProjects, Activity, []string{"p"}, "by project", false},
	{ActivityOrder, Activity, []string{"o"}, "newest top/bottom", false},
	{ActivityUp, Activity, []string{"up", "k"}, "row above (scroll)", false},
	{ActivityDown, Activity, []string{"down", "j"}, "row below (scroll)", false},
	{ActivitySelUp, Activity, []string{"K", "shift+up"}, "select day above", false},
	{ActivitySelDown, Activity, []string{"J", "shift+down"}, "select day below", false},
	{ActivityOpen, Activity, []string{"enter"}, "open day", false},
	{ActivityHost, Activity, []string{"H"}, "host (pool archive)", false},
	{ActivityTenant, Activity, []string{"T"}, "tenant", false},
	{ActivityHarness, Activity, []string{"C"}, "harness filter", false},

	{DayUp, Day, []string{"up", "k"}, "up", false},
	{DayDown, Day, []string{"down", "j"}, "down", false},
	{DayPrev, Day, []string{"left", ",", "["}, "previous day", false},
	{DayNext, Day, []string{"right", ".", "]"}, "next day", false},
	{DayOpen, Day, []string{"enter"}, "open session", false},
	{DayToggle, Day, []string{"space"}, "sessions", false},
	{DayHuman, Day, []string{"h"}, "human/all events", false},

	{ConfigNext, Config, []string{"tab", "right"}, "next page", false},
	{ConfigPrev, Config, []string{"shift+tab", "left"}, "previous page", false},
	{ConfigUp, Config, []string{"up", "k"}, "up", false},
	{ConfigDown, Config, []string{"down", "j"}, "down", false},
	{ConfigTop, Config, []string{"g", "home"}, "top of the list", false},
	{ConfigBottom, Config, []string{"G", "end"}, "bottom of the list", false},
	{ConfigSelect, Config, []string{"enter"}, "edit / run", false},
	{ConfigDefault, Config, []string{"d"}, "reset to default", false},
	{ConfigConfirm, Config, []string{"y"}, "confirm", false},
	{ConfigCopy, Config, []string{"c"}, "copy hook or MCP block", false},
	{ConfigEditor, Config, []string{"E"}, "open config in $EDITOR", false},
	{ConfigAdd, Config, []string{"a"}, "add", false},
	{ConfigRemove, Config, []string{"x"}, "remove", false},
	{ConfigMoveUp, Config, []string{"K"}, "move up", false},
	{ConfigMoveDn, Config, []string{"J"}, "move down", false},
	{ConfigPattern, Config, []string{"m"}, "add as pattern", false},

	{HandoffUp, Handoff, []string{"up", "k"}, "up", true},
	{HandoffDown, Handoff, []string{"down", "j"}, "down", true},
	{HandoffPageUp, Handoff, []string{"b", "pgup"}, "page up", true},
	{HandoffPageDown, Handoff, []string{"f", "pgdown", "space"}, "page down", true},
	{HandoffTop, Handoff, []string{"g", "home"}, "top", true},
	{HandoffBottom, Handoff, []string{"G", "end"}, "bottom", true},
	{HandoffCopy, Handoff, []string{"c", "y"}, "copy", true},
	{HandoffSave, Handoff, []string{"s"}, "save", true},
	{HandoffHarness, Handoff, []string{"C"}, "harness", true},
	{HandoffLines, Handoff, []string{"w"}, "copy lines", true},
	{HandoffTenant, Handoff, []string{"T"}, "tenant", true},
	{HandoffUser, Handoff, []string{"u"}, "notes about you", true},
}

// ForceQuit is the fixed binding that quits in every state, even while a
// text field has the focus; it is not part of the catalogue.
var ForceQuit = key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp(Display("ctrl+c"), "quit"))

// Contexts lists the contexts in catalogue order.
var Contexts = []Context{Global, Search, Session, Memory, Attach, Stats, Activity, Day, Config, Handoff}

// ByContext groups the catalogue by context, keeping the order.
func ByContext() map[Context][]Action {
	out := map[Context][]Action{}
	for _, a := range Actions {
		out[a.Context] = append(out[a.Context], a)
	}
	return out
}

// Lookup returns the catalogue entry of an action name.
func Lookup(name string) (Action, bool) {
	for _, a := range Actions {
		if a.Name == name {
			return a, true
		}
	}
	return Action{}, false
}

// Map holds the effective keys of every action. A nil Map yields the
// defaults, so views work without configuration.
type Map map[string][]string

// Defaults returns the catalogue's bindings.
func Defaults() Map {
	m := make(Map, len(Actions))
	for _, a := range Actions {
		m[a.Name] = slices.Clone(a.Keys)
	}
	return m
}

// Resolve applies overrides (the [keys] table: action → keys) to the
// defaults and validates the result: every action must exist, every key
// must parse, and within a view, as well as between a view and the global
// actions, a key may belong to one action only. Only overridden actions
// change. Keys are returned normalised (lower-case names, modifiers in the
// order ctrl, alt, shift).
func Resolve(overrides map[string][]string) (Map, error) {
	m := Defaults()
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if _, ok := Lookup(name); !ok {
			return nil, fmt.Errorf("[keys] %q: unknown action (see the key reference in the TUI docs)", name)
		}
		raw := overrides[name]
		if len(raw) == 0 {
			return nil, fmt.Errorf("[keys] %s: no keys", name)
		}
		ks := make([]string, 0, len(raw))
		for _, r := range raw {
			k, err := ParseKey(r)
			if err != nil {
				return nil, fmt.Errorf("[keys] %s: %w", name, err)
			}
			if slices.Contains(ks, k) {
				return nil, fmt.Errorf("[keys] %s: %q listed twice", name, k)
			}
			ks = append(ks, k)
		}
		m[name] = ks
	}
	for _, y := range Yielded(overrides) {
		m[y.Action] = slices.DeleteFunc(m[y.Action], func(k string) bool { return k == y.Key })
	}
	return m, m.conflicts()
}

// Yielded lists the default keys the overrides take from actions that
// yield, in catalogue order. An override that does not parse takes nothing;
// Resolve reports it.
func Yielded(overrides map[string][]string) []Yield {
	var out []Yield
	for _, a := range Actions {
		if _, own := overrides[a.Name]; own || !a.Yields {
			continue
		}
		for _, k := range a.Keys {
			for _, other := range Actions {
				if other.Context != a.Context && other.Context != Global {
					continue
				}
				if slices.ContainsFunc(overrides[other.Name], func(r string) bool {
					p, err := ParseKey(r)
					return err == nil && p == k
				}) {
					out = append(out, Yield{a.Name, k, other.Name})
					break
				}
			}
		}
	}
	return out
}

// conflicts reports the first key that is bound twice within a context or
// between a view and the global actions, in catalogue order.
func (m Map) conflicts() error {
	global := map[string]string{} // key → global action
	for _, a := range Actions {
		if a.Context != Global {
			continue
		}
		for _, k := range m[a.Name] {
			if other, dup := global[k]; dup {
				return fmt.Errorf("[keys] %q is bound to both %s and %s", k, other, a.Name)
			}
			global[k] = a.Name
		}
	}
	for _, ctx := range Contexts[1:] {
		seen := map[string]string{}
		for k, name := range global {
			seen[k] = name
		}
		for _, a := range Actions {
			if a.Context != ctx {
				continue
			}
			for _, k := range m[a.Name] {
				if other, dup := seen[k]; dup {
					return fmt.Errorf("[keys] %q is bound to both %s and %s", k, other, a.Name)
				}
				seen[k] = a.Name
			}
		}
	}
	return nil
}

// Keys returns the effective keys of an action; the defaults for a nil
// Map or an action it does not hold.
func (m Map) Keys(action string) []string {
	if ks, ok := m[action]; ok {
		return ks
	}
	a, ok := Lookup(action)
	if !ok {
		panic("keys: unknown action " + action)
	}
	return a.Keys
}

// First returns the first key of an action, the one named in footer groups.
func (m Map) First(action string) string {
	if ks := m.Keys(action); len(ks) > 0 {
		return ks[0]
	}
	return ""
}

// Binding returns the bubbles binding of an action: all its keys, the help
// text from the catalogue with the keys as the user sees them.
func (m Map) Binding(action string) key.Binding {
	a, ok := Lookup(action)
	if !ok {
		panic("keys: unknown action " + action)
	}
	ks := m.Keys(action)
	if len(ks) == 0 {
		return key.NewBinding(key.WithKeys(unbound+action), key.WithHelp("click", a.Help))
	}
	shown := make([]string, len(ks))
	for i, k := range ks {
		shown[i] = Display(k)
	}
	return key.NewBinding(key.WithKeys(ks...), key.WithHelp(strings.Join(shown, "/"), a.Help))
}

// Group returns one binding for several actions, for the footer: all their
// keys, shown as the first key of each action ("d/w/m").
func (m Map) Group(help string, actions ...string) key.Binding {
	var ks, shown []string
	for _, action := range actions {
		if m.First(action) == "" {
			continue
		}
		ks = append(ks, m.Keys(action)...)
		shown = append(shown, Display(m.First(action)))
	}
	return key.NewBinding(key.WithKeys(ks...), key.WithHelp(strings.Join(shown, "/"), help))
}

// modifiers in the order Bubble Tea prints them.
var modifiers = []string{"ctrl", "alt", "shift"}

// named are the key names Bubble Tea produces besides single characters.
var named = map[string]bool{
	"enter": true, "tab": true, "backspace": true, "esc": true, "space": true,
	"up": true, "down": true, "left": true, "right": true,
	"insert": true, "delete": true, "pgup": true, "pgdown": true, "home": true, "end": true,
}

// ParseKey validates a key name from the configuration and returns it as
// Bubble Tea names it: a single character ("a", "G", "?", ","), a named
// key (up, down, left, right, enter, tab, esc, space, backspace, delete,
// insert, home, end, pgup, pgdown, f1…f20), optionally with the modifiers
// ctrl+, alt+ and shift+ in front. Names are case-insensitive except for a
// single character on its own: shift+a is spelled "A", while ctrl+R and
// ctrl+r are the same key. ctrl+c is reserved.
func ParseKey(s string) (string, error) {
	if s == " " {
		return "", fmt.Errorf(`" ": the space bar is "space"`)
	}
	parts := strings.Split(s, "+")
	base := parts[len(parts)-1]
	mods := parts[:len(parts)-1]
	if base == "" {
		return "", fmt.Errorf("%q: empty key name", s)
	}
	var out strings.Builder
	have := map[string]bool{}
	for _, mod := range mods {
		mod = strings.ToLower(mod)
		if !slices.Contains(modifiers, mod) {
			return "", fmt.Errorf("%q: unknown modifier %q (use ctrl, alt or shift)", s, mod)
		}
		if have[mod] {
			return "", fmt.Errorf("%q: modifier %q twice", s, mod)
		}
		have[mod] = true
	}
	for _, mod := range modifiers {
		if have[mod] {
			out.WriteString(mod + "+")
		}
	}
	if utf8.RuneCountInString(base) == 1 {
		r, _ := utf8.DecodeRuneInString(base)
		if !unicode.IsPrint(r) {
			return "", fmt.Errorf("%q: unknown key", s)
		}
		if have["shift"] && !have["ctrl"] && !have["alt"] {
			return "", fmt.Errorf("%q: spell shift with a character as the upper-case character", s)
		}
		if len(have) > 0 {
			// With ctrl or alt the terminal reports the lower-case letter.
			base = strings.ToLower(base)
		}
		out.WriteString(base)
	} else {
		base = strings.ToLower(base)
		if !named[base] && !isFunctionKey(base) {
			return "", fmt.Errorf("%q: unknown key %q", s, base)
		}
		out.WriteString(base)
	}
	k := out.String()
	if k == "ctrl+c" {
		return "", fmt.Errorf("%q: reserved, ctrl+c always quits", s)
	}
	return k, nil
}

// isFunctionKey reports f1…f20.
func isFunctionKey(s string) bool {
	n, ok := strings.CutPrefix(s, "f")
	if !ok || n == "" || len(n) > 2 {
		return false
	}
	v := 0
	for _, r := range n {
		if r < '0' || r > '9' {
			return false
		}
		v = v*10 + int(r-'0')
	}
	return v >= 1 && v <= 20
}

// display names of keys in the footer and the help overlay.
var display = map[string]string{
	"up": "↑", "down": "↓", "left": "←", "right": "→", "pgdown": "pgdn",
}

// Display returns a key name as the footer shows it: arrows as glyphs,
// ctrl+ as ^, shift+ as ⇧, pgdown as pgdn.
func Display(k string) string {
	var out strings.Builder
	rest := k
	for {
		if r, ok := strings.CutPrefix(rest, "ctrl+"); ok {
			out.WriteString("^")
			rest = r
		} else if r, ok := strings.CutPrefix(rest, "shift+"); ok {
			out.WriteString("⇧")
			rest = r
		} else if r, ok := strings.CutPrefix(rest, "alt+"); ok {
			out.WriteString("alt+")
			rest = r
		} else {
			break
		}
	}
	if d, ok := display[rest]; ok {
		rest = d
	}
	out.WriteString(rest)
	return out.String()
}

// codes are the rune codes of the named keys ParseKey accepts.
var codes = map[string]rune{
	"enter": tea.KeyEnter, "tab": tea.KeyTab, "backspace": tea.KeyBackspace, "esc": tea.KeyEscape, "space": tea.KeySpace,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"insert": tea.KeyInsert, "delete": tea.KeyDelete, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd,
}

// Press returns the key press Bubble Tea would deliver for a key name as
// ParseKey returns it, so a click on a key hint can be handled exactly like
// the key: key.Matches recognises it, and a text input inserts a plain
// character. An unknown name yields a press that matches nothing.
func Press(name string) tea.KeyPressMsg {
	var k tea.KeyPressMsg
	if strings.HasPrefix(name, unbound) {
		// Text is what String returns, which is what key.Matches compares.
		k.Code, k.Text = tea.KeyExtended, name
		return k
	}
	rest := name
	for {
		if r, ok := strings.CutPrefix(rest, "ctrl+"); ok {
			k.Mod, rest = k.Mod|tea.ModCtrl, r
		} else if r, ok := strings.CutPrefix(rest, "alt+"); ok {
			k.Mod, rest = k.Mod|tea.ModAlt, r
		} else if r, ok := strings.CutPrefix(rest, "shift+"); ok {
			k.Mod, rest = k.Mod|tea.ModShift, r
		} else {
			break
		}
	}
	switch {
	case codes[rest] != 0:
		k.Code = codes[rest]
		if rest == "space" && k.Mod == 0 {
			k.Text = " "
		}
	case isFunctionKey(rest):
		n := 0
		for _, r := range rest[1:] {
			n = n*10 + int(r-'0')
		}
		k.Code = tea.KeyF1 + rune(n-1)
	case utf8.RuneCountInString(rest) == 1:
		k.Code, _ = utf8.DecodeRuneInString(rest)
		if k.Mod == 0 {
			k.Text = rest
		}
	}
	return k
}

// Shown returns the keys a binding names in its help text, in that order:
// every key of a binding of one action, the first key of every action of a
// group. The help text lists the display names (see Display) joined by
// slashes; a key the text does not name is left out.
func Shown(b key.Binding) []string {
	if ks := b.Keys(); len(ks) == 1 && strings.HasPrefix(ks[0], unbound) {
		return ks
	}
	var out []string
	rest := b.Help().Key
	for _, k := range b.Keys() {
		d := Display(k)
		after, ok := strings.CutPrefix(rest, d)
		if !ok || (after != "" && !strings.HasPrefix(after, "/")) {
			continue
		}
		out = append(out, k)
		rest = strings.TrimPrefix(after, "/")
	}
	return out
}

// Equal reports whether m and o bind the same keys to every action; a nil
// Map counts as the defaults.
func (m Map) Equal(o Map) bool {
	for _, a := range Actions {
		if !slices.Equal(m.Keys(a.Name), o.Keys(a.Name)) {
			return false
		}
	}
	return true
}
