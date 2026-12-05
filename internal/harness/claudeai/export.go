package claudeai

import (
	"encoding/json"
	"time"
)

// The data export of claude.ai (Settings, Privacy, Export data) is a ZIP
// with conversations.json, projects.json and users.json. Its format is not
// documented; the types below follow what exports contain and decode
// leniently: unknown fields are ignored here and reported by CheckFormat.

// conversation is one entry of conversations.json.
type conversation struct {
	UUID      string    `json:"uuid"`
	Name      string    `json:"name"`
	Summary   string    `json:"summary"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Account   *struct {
		UUID string `json:"uuid"`
	} `json:"account"`
	// Model is set by newer exports only.
	Model string `json:"model"`
	// ProjectUUID and Project refer to the chat's claude.ai project, where
	// an export has them (#501).
	ProjectUUID string      `json:"project_uuid"`
	Project     *projectRef `json:"project"`
	Messages    []message   `json:"chat_messages"`
}

// message is one entry of chat_messages.
type message struct {
	UUID string `json:"uuid"`
	// Text is the whole text of the message; Content splits it into
	// blocks (newer exports), which the adapter prefers.
	Text        string       `json:"text"`
	Content     []block      `json:"content"`
	Sender      string       `json:"sender"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
	Attachments []attachment `json:"attachments"`
	Files       []file       `json:"files"`
	// raw is the message as it stands in the export.
	raw json.RawMessage
}

// block is one content block of a message.
type block struct {
	Type           string          `json:"type"`
	Text           string          `json:"text"`
	Thinking       string          `json:"thinking"`
	Name           string          `json:"name"`
	Input          json.RawMessage `json:"input"`
	Content        json.RawMessage `json:"content"`
	IsError        bool            `json:"is_error"`
	StartTimestamp *time.Time      `json:"start_timestamp"`
	StopTimestamp  *time.Time      `json:"stop_timestamp"`
}

// attachment is a document the user added whose text claude.ai extracted.
type attachment struct {
	FileName         string `json:"file_name"`
	FileSize         int64  `json:"file_size"`
	FileType         string `json:"file_type"`
	ExtractedContent string `json:"extracted_content"`
}

// file is an uploaded file (an image, say); the export has its name only.
type file struct {
	FileName string `json:"file_name"`
}

// UnmarshalJSON keeps the raw message next to the decoded fields.
func (m *message) UnmarshalJSON(b []byte) error {
	type plain message
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*m = message(p)
	m.raw = append(json.RawMessage(nil), b...)
	return nil
}
