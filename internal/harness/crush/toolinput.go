package crush

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/seletz/total-recall/internal/model"
)

// toolInputKeys are the input fields that say what a call is about, in
// this order; the archive keeps the first there is (as for Claude Code, so
// that stats --tools --path finds a file whatever the harness).
var toolInputKeys = []string{"command", "file_path", "path", "url", "query", "pattern", "description", "prompt", "message", "skill"}

// toolInputText is the text of a call: the first well-known string field of
// the arguments Crush stores as JSON, else the compact JSON; arguments that
// are no JSON stay as they are.
func toolInputText(in string) string {
	var m map[string]any
	if json.Unmarshal([]byte(in), &m) == nil {
		for _, k := range toolInputKeys {
			if s, ok := m[k].(string); ok && s != "" {
				return s
			}
		}
	}
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(in)); err != nil {
		return in
	}
	return b.String()
}

// ToolInput implements harness.ToolInputer: the whole input of the tool call
// of event ev, from the message row in its raw record. The event ID ends
// with the index of the call among the parts of the message.
func (a *Adapter) ToolInput(ev model.Event) (string, bool) {
	i := strings.LastIndexByte(ev.ID, '#')
	if i < 0 || ev.Raw == "" {
		return "", false
	}
	n, err := strconv.Atoi(ev.ID[i+1:])
	if err != nil {
		return "", false
	}
	var msg struct {
		Parts []part `json:"parts"`
	}
	if json.Unmarshal([]byte(ev.Raw), &msg) != nil || n < 0 || n >= len(msg.Parts) || msg.Parts[n].Type != "tool_call" {
		return "", false
	}
	var d toolCallData
	if json.Unmarshal(msg.Parts[n].Data, &d) != nil {
		return "", false
	}
	return toolInputText(d.Input), true
}

// ToolText implements harness.ToolTexter: the text of the call as the
// adapter stores it now, from the raw record, else from the stored JSON of
// the arguments. Arguments that were cut cannot be read without raw.
func (a *Adapter) ToolText(ev model.Event) (string, bool) {
	if full, ok := a.ToolInput(ev); ok {
		return cut(full, a.toolInputMax), true
	}
	if !strings.HasPrefix(ev.Text, `{"`) {
		return ev.Text, true
	}
	if strings.HasSuffix(ev.Text, model.TruncMark) {
		return "", false
	}
	return cut(toolInputText(ev.Text), a.toolInputMax), true
}
