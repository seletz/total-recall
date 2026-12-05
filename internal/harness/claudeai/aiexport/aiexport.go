// Package aiexport writes synthetic claude.ai data exports: conversations.json
// (and an empty projects.json and users.json next to it) shaped as
// claude.ai writes them, as a directory or a ZIP. Tests and the demo
// archive use it; nothing in it comes from a real export.
package aiexport

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Conversation is one chat.
type Conversation struct {
	UUID, Name, Summary string
	// Account is the UUID of the account ("" leaves it out).
	Account string
	// Model is the model of the conversation (newer exports; "" leaves it out).
	Model string
	// ProjectUUID refers to a claude.ai project ("" leaves it out).
	ProjectUUID      string
	Created, Updated time.Time
	Messages         []Message
}

// Message is one message; Sender is "human" or "assistant".
type Message struct {
	UUID, Sender string
	Created      time.Time
	// Text is the message text; for an assistant message Blocks, when
	// set, are its content blocks (Text then joins their texts).
	Text        string
	Blocks      []map[string]any
	Attachments []Attachment
	// Files are the names of uploaded files.
	Files []string
}

// Project is an entry of projects.json.
type Project struct {
	UUID, Name string
}

// Attachment is a document whose text claude.ai extracted.
type Attachment struct {
	Name, Type, Content string
}

// TextBlock is a text content block starting at at.
func TextBlock(text string, at time.Time) map[string]any {
	return map[string]any{"type": "text", "text": text, "start_timestamp": ts(at), "stop_timestamp": ts(at.Add(2 * time.Second)), "citations": []any{}}
}

// ToolUse is a tool use content block.
func ToolUse(name string, input map[string]any, at time.Time) map[string]any {
	return map[string]any{"type": "tool_use", "name": name, "input": input, "start_timestamp": ts(at), "stop_timestamp": ts(at)}
}

// ToolResult is a tool result content block with a text result.
func ToolResult(name, text string, at time.Time) map[string]any {
	return map[string]any{"type": "tool_result", "name": name, "is_error": false,
		"content": []any{map[string]any{"type": "text", "text": text}}, "start_timestamp": ts(at), "stop_timestamp": ts(at)}
}

// Thinking is a thinking content block.
func Thinking(text string, at time.Time) map[string]any {
	return map[string]any{"type": "thinking", "thinking": text, "start_timestamp": ts(at), "stop_timestamp": ts(at)}
}

func ts(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000000Z") }

// JSON renders the conversations as conversations.json.
func JSON(cs []Conversation) ([]byte, error) {
	out := make([]map[string]any, 0, len(cs))
	for _, c := range cs {
		msgs := make([]map[string]any, 0, len(c.Messages))
		for _, m := range c.Messages {
			atts := []map[string]any{}
			for _, a := range m.Attachments {
				atts = append(atts, map[string]any{"file_name": a.Name, "file_size": len(a.Content), "file_type": a.Type, "extracted_content": a.Content})
			}
			files := []map[string]any{}
			for _, f := range m.Files {
				files = append(files, map[string]any{"file_name": f})
			}
			content := m.Blocks
			text := m.Text
			if content == nil {
				content = []map[string]any{TextBlock(m.Text, m.Created)}
			} else if text == "" {
				for _, b := range content {
					if t, ok := b["text"].(string); ok && b["type"] == "text" {
						text += t
					}
				}
			}
			msgs = append(msgs, map[string]any{"uuid": m.UUID, "text": text, "content": content, "sender": m.Sender,
				"created_at": ts(m.Created), "updated_at": ts(m.Created), "attachments": atts, "files": files})
		}
		e := map[string]any{"uuid": c.UUID, "name": c.Name, "summary": c.Summary, "created_at": ts(c.Created), "updated_at": ts(c.Updated), "chat_messages": msgs}
		if c.Account != "" {
			e["account"] = map[string]any{"uuid": c.Account}
		}
		if c.Model != "" {
			e["model"] = c.Model
		}
		if c.ProjectUUID != "" {
			e["project_uuid"] = c.ProjectUUID
		}
		out = append(out, e)
	}
	return json.MarshalIndent(out, "", "  ")
}

// WriteDir writes the export as an unpacked directory dir, with the
// claude.ai projects ps in projects.json.
func WriteDir(dir string, cs []Conversation, ps ...Project) error {
	files, err := export(cs, ps)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// WriteZip writes the export as the ZIP claude.ai sends, with the
// claude.ai projects ps in projects.json.
func WriteZip(path string, cs []Conversation, ps ...Project) error {
	files, err := export(cs, ps)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, name := range []string{"conversations.json", "projects.json", "users.json"} {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			_ = f.Close()
			return err
		}
		if _, err := w.Write(files[name]); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func export(cs []Conversation, ps []Project) (map[string][]byte, error) {
	conv, err := JSON(cs)
	if err != nil {
		return nil, fmt.Errorf("aiexport: %w", err)
	}
	projects := make([]map[string]any, 0, len(ps))
	for _, p := range ps {
		projects = append(projects, map[string]any{"uuid": p.UUID, "name": p.Name, "description": "", "is_private": true, "docs": []any{}})
	}
	pj, err := json.MarshalIndent(projects, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("aiexport: %w", err)
	}
	return map[string][]byte{"conversations.json": conv, "projects.json": pj, "users.json": []byte("[]\n")}, nil
}
