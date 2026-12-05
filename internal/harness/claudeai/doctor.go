package claudeai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/seletz/total-recall/internal/harness"
)

// The fields the adapter knows per level of the export; anything else is
// reported by CheckFormat (and kept in raw all the same).
var knownFields = map[string]map[string]bool{
	"conversation": set("uuid", "name", "summary", "created_at", "updated_at", "account", "chat_messages", "model", "project_uuid", "project"),
	"message":      set("uuid", "text", "content", "sender", "created_at", "updated_at", "attachments", "files"),
	"block": set("type", "text", "thinking", "name", "input", "content", "is_error", "start_timestamp", "stop_timestamp",
		"citations", "summaries", "cut_off", "id"),
	"attachment": set("file_name", "file_size", "file_type", "extracted_content"),
	"file":       set("file_name"),
}

// knownBlocks are the content block types the adapter maps (thinking is
// known and left in raw).
var knownBlocks = set("text", "thinking", "tool_use", "tool_result")

// requiredFields are the fields without which a record cannot be mapped.
var requiredFields = map[string][]string{
	"conversation": {"uuid", "created_at"},
	"message":      {"uuid", "sender", "created_at"},
}

func set(s ...string) map[string]bool {
	m := make(map[string]bool, len(s))
	for _, x := range s {
		m[x] = true
	}
	return m
}

var _ harness.FormatChecker = (*Adapter)(nil)

// CheckFormat implements harness.FormatChecker (doctor --harness
// claude-ai): it reads every export of the adapter and reports fields and
// content block types it does not know and required fields that are
// missing, each with its place ("<export>:conversation N message M"),
// never the content. Lines counts conversations and messages.
func (a *Adapter) CheckFormat(ctx context.Context) (harness.FormatReport, error) {
	r := harness.NewFormatReport(HarnessName)
	srcs, err := a.Sources()
	if err != nil {
		return r, err
	}
	r.Sources = len(srcs)
	for _, p := range srcs {
		if err := checkExport(ctx, p, &r); err != nil {
			return r, err
		}
	}
	return r, nil
}

func checkExport(ctx context.Context, path string, r *harness.FormatReport) error {
	rc, err := open(path)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	dec := json.NewDecoder(rc)
	if tok, err := dec.Token(); err != nil {
		return fmt.Errorf("claude-ai: %s: %w", path, err)
	} else if d, ok := tok.(json.Delim); !ok || d != '[' {
		return fmt.Errorf("claude-ai: %s: %s is no JSON array", path, conversationsFile)
	}
	for ci := 1; dec.More(); ci++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		var c map[string]json.RawMessage
		if err := dec.Decode(&c); err != nil {
			r.Malformed.Add(fmt.Sprintf("%s:conversation %d", path, ci))
			return nil // the decoder cannot go on after a broken element
		}
		where := fmt.Sprintf("%s:conversation %d", path, ci)
		r.Lines++
		fields(r, "conversation", c, where)
		var msgs []map[string]json.RawMessage
		if raw, ok := c["chat_messages"]; ok && json.Unmarshal(raw, &msgs) != nil {
			r.Malformed.Add(where)
			continue
		}
		for mi, m := range msgs {
			mw := fmt.Sprintf("%s message %d", where, mi+1)
			r.Lines++
			fields(r, "message", m, mw)
			var blocks, atts, files []map[string]json.RawMessage
			_ = json.Unmarshal(m["content"], &blocks)
			_ = json.Unmarshal(m["attachments"], &atts)
			_ = json.Unmarshal(m["files"], &files)
			for _, b := range blocks {
				fields(r, "block", b, mw)
				var typ string
				_ = json.Unmarshal(b["type"], &typ)
				if !knownBlocks[typ] {
					add(r.UnknownBlockTypes, "content/"+typ, mw)
				}
			}
			for _, at := range atts {
				fields(r, "attachment", at, mw)
			}
			for _, f := range files {
				fields(r, "file", f, mw)
			}
		}
	}
	return nil
}

// fields reports the unknown and the missing required fields of a record.
func fields(r *harness.FormatReport, kind string, m map[string]json.RawMessage, where string) {
	for k := range m {
		if !knownFields[kind][k] {
			add(r.UnknownFields, kind+"."+k, where)
		}
	}
	for _, f := range requiredFields[kind] {
		if v, ok := m[f]; !ok || string(v) == "null" || string(v) == `""` {
			if r.MissingFields[kind] == nil {
				r.MissingFields[kind] = map[string]*harness.Finding{}
			}
			add(r.MissingFields[kind], f, where)
		}
	}
}

func add(m map[string]*harness.Finding, key, where string) {
	f := m[key]
	if f == nil {
		f = &harness.Finding{}
		m[key] = f
	}
	f.Add(where)
}
