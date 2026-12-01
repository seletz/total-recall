package opencode

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/seletz/total-recall/internal/blobref"
	"github.com/seletz/total-recall/internal/model"
)

// mediaPrefix starts a reference to a row of OpenCode's blob table:
// "media:<hex sha256 of the bytes>", the same hash total-recall uses.
const mediaPrefix = "media:"

// inlineRule accepts a file attachment that carries its bytes in the row
// (Prompt.FileAttachment: "data" as base64 next to "mime").
func inlineRule(f blobref.Fields) (string, string, bool) {
	if f["data"] != "" && f["mime"] != "" {
		return "data", f["mime"], true
	}
	return "", "", false
}

// attachments takes inline file data out of raw (replaced by blob
// references) and adds to every object naming a blob row by "uri":
// "media:<hash>" a member "blob": "blob:sha256:<hash>" with the bytes from
// the blob table as attachment. The attachments come in document order.
func (r *reader) attachments(raw string) (string, []model.Attachment, error) {
	line := []byte(raw)
	var all []blobref.Attachment
	if strings.Contains(raw, `"data"`) {
		out, atts, err := blobref.Extract(line, inlineRule)
		if err == nil {
			line, all = out, append(all, atts...)
		}
	}
	if strings.Contains(raw, `"`+mediaPrefix) {
		var rerr error
		out, atts, err := blobref.Annotate(line, func(_ string, f blobref.Fields) (string, string, []byte, bool) {
			hash, ok := strings.CutPrefix(f["uri"], mediaPrefix)
			if !ok || f["blob"] != "" || rerr != nil {
				return "", "", nil, false
			}
			var mime string
			var data []byte
			err := r.tx.QueryRowContext(r.ctx, `SELECT mime, data FROM blob WHERE hash = ?`, hash).Scan(&mime, &data)
			if err == sql.ErrNoRows {
				return "", "", nil, false // already removed: the reference stays
			}
			if err != nil {
				rerr = err
				return "", "", nil, false
			}
			if f["mime"] != "" {
				mime = f["mime"]
			}
			return "blob", mime, data, true
		})
		if rerr != nil {
			return raw, nil, rerr
		}
		if err == nil {
			line, all = out, append(all, atts...)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return pathKey(all[i].Path) < pathKey(all[j].Path) })
	out := make([]model.Attachment, 0, len(all))
	for _, a := range all {
		out = append(out, model.Attachment{SHA256: a.SHA256, MediaType: a.MediaType, Data: a.Data})
	}
	return string(line), out, nil
}

var indexRE = regexp.MustCompile(`\[(\d+)\]`)

// pathKey makes JSON paths with array indexes sort in document order.
func pathKey(p string) string {
	return indexRE.ReplaceAllStringFunc(p, func(m string) string {
		n, _ := strconv.Atoi(m[1 : len(m)-1])
		return fmt.Sprintf("[%09d]", n)
	})
}

// fileRef is what a placeholder needs of a file object.
type fileRef struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Data string `json:"data"`
	URI  string `json:"uri"`
	Mime string `json:"mime"`
}

// hash returns the blob hash a file object refers to, or "".
func (f fileRef) hash() string {
	if h, ok := strings.CutPrefix(f.URI, mediaPrefix); ok {
		return h
	}
	if f.Data != "" {
		if b, err := base64.StdEncoding.DecodeString(f.Data); err == nil {
			return blobref.Hash(b)
		}
	}
	return ""
}

// placeholder is the text of an attached file: "[image image/png 1.2 KiB]"
// when its data is an attachment, else "[image image/png]".
func placeholder(f fileRef, sizes map[string]int) string {
	kind := "file"
	switch {
	case strings.HasPrefix(f.Mime, "image/"):
		kind = "image"
	case f.Mime == "application/pdf":
		kind = "document"
	}
	if f.Mime == "" {
		return "[" + kind + "]"
	}
	if n, ok := sizes[f.hash()]; ok {
		return "[" + kind + " " + f.Mime + " " + sizeLabel(n) + "]"
	}
	return "[" + kind + " " + f.Mime + "]"
}

func sizes(atts []model.Attachment) map[string]int {
	m := make(map[string]int, len(atts))
	for _, a := range atts {
		m[a.SHA256] = len(a.Data)
	}
	return m
}

// placeholders is one placeholder line per file of a user message.
func placeholders(files []json.RawMessage, atts []model.Attachment) string {
	sz := sizes(atts)
	var lines []string
	for _, raw := range files {
		var f fileRef
		if json.Unmarshal(raw, &f) == nil {
			lines = append(lines, placeholder(f, sz))
		}
	}
	return strings.Join(lines, "\n")
}

// contentText is the readable text of a tool result: its text items and a
// placeholder per file item.
func contentText(content []json.RawMessage, atts []model.Attachment) string {
	sz := sizes(atts)
	var parts []string
	for _, raw := range content {
		var c fileRef
		if json.Unmarshal(raw, &c) != nil {
			continue
		}
		switch c.Type {
		case "text":
			parts = append(parts, c.Text)
		case "file":
			parts = append(parts, placeholder(c, sz))
		}
	}
	return strings.Join(parts, "\n")
}

// sizeLabel formats a byte count for a placeholder: "29 B", "1.2 KiB", "3.4 MiB".
func sizeLabel(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return strconv.Itoa(n) + " B"
}
