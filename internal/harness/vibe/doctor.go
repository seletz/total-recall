package vibe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/seletz/total-recall/internal/harness"
)

// The values Vibe 3.2.8 declares for the fields the adapter reads; anything
// else is new and reported by doctor. The kind of a checkpoint is free text.
var (
	knownEntryTypes = []string{typeMessage, "reasoning", typeEffect, "callback", typeCheckpoint, typeNotice, typeResult}
	knownBlockTypes = []string{"text", "image", "resource"}
	knownValues     = map[string][]string{
		"generationStatus":      {"in_progress", "completed"},
		"message.role":          {"user", "assistant", "system"},
		"message.source":        {"turn_start", "turn_steer", "harness"},
		"effect.detail.kind":    {"tool", kindShell, "file_edit", "file_search", "file_read", "todo", "file_write", "user_question", "web_search", "web_fetch", "skill", kindSubagent, "worktree", "process", "scratchpad"},
		"effect.state.status":   {"pending", "running", "blocked", "completed", "failed", "cancelled", "skipped"},
		"agent_result.outcome":  {"completed", "failed", "cancelled"},
		"session.identity.kind": {"root", kindSubagent, kindFork},
		"session.title_source":  {"auto", "manual"},
		"session.runtime":       {"local", "target"},
	}
)

var _ harness.FormatChecker = (*Adapter)(nil)

// CheckFormat implements harness.FormatChecker. Per session it reports entry
// and content block types and field values the adapter does not know, fields
// it reads that are missing, store formats it cannot read and documents that
// are not what they should be. It counts the sessions left out and notes
// what Vibe's configuration says about saving them. A line is one entry of a
// history; Vibe's version is in no session. It only reads.
func (a *Adapter) CheckFormat(ctx context.Context) (harness.FormatReport, error) {
	r := harness.NewFormatReport(HarnessName)
	notes, err := a.notes()
	if err != nil {
		return r, err
	}
	r.Notes = append(r.Notes, notes...)
	c := checker{&r}
	n, err := a.survey(ctx, func(src string, st *state, err error) error {
		r.Sources++
		var fe formatError
		switch {
		case errors.As(err, &fe):
			c.current(src, fe)
		case err != nil:
			r.Malformed.Add(src)
		default:
			c.session(src, st)
		}
		return nil
	})
	if err != nil {
		return r, err
	}
	r.Skipped["old_format"] = int64(n.OldFormat)
	r.Skipped["imported"] = int64(n.Imported)
	r.Skipped["target_runtime"] = int64(n.Target)
	r.Skipped["newer_format"] = int64(n.NewerFormat)
	return r, nil
}

// notes says, per home, when Vibe saves no sessions or saves them elsewhere.
func (a *Adapter) notes() ([]string, error) {
	var out []string
	for _, home := range a.homes {
		if home == "" {
			continue
		}
		c := a.readSessionLogging(home)
		for _, f := range c.Unreadable {
			out = append(out, fmt.Sprintf("%s cannot be read: [session_logging] in it is unknown", f))
		}
		if c.DisabledIn != "" {
			out = append(out, fmt.Sprintf("[session_logging] enabled = false in %s: Vibe saves no sessions, there is nothing new to read", c.DisabledIn))
		}
		if c.Relative != "" {
			out = append(out, fmt.Sprintf("relative save_dir %q in %s is not read: Vibe puts the sessions below the directory it is started in", c.Relative, c.SaveDirFile))
		}
		def, err := filepath.Abs(filepath.Join(home, "logs", "session"))
		if err != nil {
			return nil, err
		}
		if c.SaveDir != "" && resolve(c.SaveDir) != resolve(def) {
			out = append(out, fmt.Sprintf("save_dir moved to %s in %s: sessions are read there and in %s", c.SaveDir, c.SaveDirFile, def))
		}
	}
	return out, nil
}

// checker adds what one session holds to a report.
type checker struct{ r *harness.FormatReport }

func (c checker) unknown(m map[string]*harness.Finding, key, where string) {
	f := m[key]
	if f == nil {
		f = &harness.Finding{}
		m[key] = f
	}
	f.Add(where)
}

func (c checker) missing(typ, field, where string) {
	if c.r.MissingFields[typ] == nil {
		c.r.MissingFields[typ] = map[string]*harness.Finding{}
	}
	c.unknown(c.r.MissingFields[typ], field, where)
}

// value reports v when the field key does not declare it.
func (c checker) value(key, v, where string) {
	if v != "" && !slices.Contains(knownValues[key], v) {
		c.unknown(c.r.UnknownBlockTypes, key+"/"+v, where)
	}
}

// required is value for a field every record of its type has.
func (c checker) required(typ, field, v, where string) {
	if v == "" {
		c.missing(typ, field, where)
		return
	}
	c.value(typ+"."+field, v, where)
}

// current reports why the store of the session in src cannot be read.
func (c checker) current(src string, fe formatError) {
	where := filepath.Join(src, currentFile)
	found := false
	report := func(key string) {
		c.unknown(c.r.UnknownRecordTypes, key, where)
		found = true
	}
	if fe.record != "" {
		where = src
		report("log record " + fe.record)
		return
	}
	cur := fe.cur
	if cur.Format != StoreFormat {
		report("store_format " + cur.Format)
	}
	if cur.Minor > MaxStoreFormatMinor {
		report("store_format_minor " + strconv.Itoa(cur.Minor))
	}
	if cur.Layout != "" && cur.Layout != layoutLog {
		report("layout " + cur.Layout)
	}
	if !found {
		c.missing(currentFile, "generation", where)
	}
}

func (c checker) session(src string, st *state) {
	identity := st.runtime.Identity
	c.required("session", "identity.kind", identity.Kind, src)
	if identity.Kind == kindSubagent && identity.ParentSessionID == "" {
		c.missing("session", "identity.parent_session_id", src)
	}
	c.value("session.title_source", st.meta.TitleSource, src)
	c.value("session.runtime", st.meta.Runtime, src)
	for _, e := range st.entries {
		c.r.Lines++
		c.entry(e, src+":"+e.ID)
	}
}

func (c checker) entry(e entry, where string) {
	typ := e.Type
	switch {
	case typ == "":
		c.missing("entry", "type", where)
		return
	case !slices.Contains(knownEntryTypes, typ):
		c.unknown(c.r.UnknownRecordTypes, typ, where)
		return
	}
	if e.ID == "" {
		c.missing(typ, "id", where)
	}
	if e.CreatedAt == 0 {
		c.missing(typ, "createdAt", where)
	}
	if e.UpdatedAt == 0 {
		c.missing(typ, "updatedAt", where)
	}
	if e.GenerationStatus == "" {
		c.missing(typ, "generationStatus", where)
	} else if !slices.Contains(knownValues["generationStatus"], e.GenerationStatus) {
		c.unknown(c.r.UnknownBlockTypes, typ+".generationStatus/"+e.GenerationStatus, where)
	}
	switch typ {
	case typeMessage:
		var d messageEntry
		var has struct {
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(e.raw, &d) != nil || json.Unmarshal(e.raw, &has) != nil {
			c.r.Malformed.Add(where)
			return
		}
		c.required(typ, "role", d.Role, where)
		c.value("message.source", d.Source, where)
		if has.Content == nil {
			c.missing(typ, "content", where)
		}
		for _, b := range d.Content {
			if !slices.Contains(knownBlockTypes, b.Type) {
				c.unknown(c.r.UnknownBlockTypes, typ+"/"+b.Type, where)
			}
		}
	case typeEffect:
		var d effectEntry
		if json.Unmarshal(e.raw, &d) != nil {
			c.r.Malformed.Add(where)
			return
		}
		c.required(typ, "detail.kind", d.Detail.Kind, where)
		if d.Detail.ToolName == "" {
			c.missing(typ, "detail.toolName", where)
		}
		c.required(typ, "state.status", d.State.Status, where)
	case typeCheckpoint, typeResult:
		var d struct {
			Kind    string `json:"kind"`
			Outcome string `json:"outcome"`
		}
		if json.Unmarshal(e.raw, &d) != nil {
			c.r.Malformed.Add(where)
			return
		}
		if typ == typeResult {
			c.required(typ, "outcome", d.Outcome, where)
		} else if d.Kind == "" {
			c.missing(typ, "kind", where)
		}
	}
}
