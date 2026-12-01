package crush

import "encoding/json"

// MetaSession is the type of the meta record that keeps a Crush session
// row (tokens, cost, todos).
const MetaSession = "session"

// SessionUsage is what Crush keeps about the model use of a session: it
// stores no tokens per message, only three numbers in the session row
// (internal/agent, updateSessionUsage in Crush v0.104.0).
type SessionUsage struct {
	// Cost is the sum over the session in US dollars (sessions.cost; Crush
	// adds the cost of every step).
	Cost float64
	// ContextTokens is the input of the last step: the context the model
	// saw then, including cached tokens (sessions.prompt_tokens; every step
	// overwrites it).
	ContextTokens int64
	// LastOutputTokens is the output of the last step
	// (sessions.completion_tokens; every step overwrites it).
	LastOutputTokens int64
}

// ParseSessionUsage reads the usage from the line of a session meta
// record (the session row as JSON). ok is false for a line that is no
// session row.
func ParseSessionUsage(raw string) (u SessionUsage, ok bool) {
	var row struct {
		Cost             *float64 `json:"cost"`
		PromptTokens     int64    `json:"prompt_tokens"`
		CompletionTokens int64    `json:"completion_tokens"`
	}
	if err := json.Unmarshal([]byte(raw), &row); err != nil || row.Cost == nil {
		return u, false
	}
	return SessionUsage{Cost: *row.Cost, ContextTokens: row.PromptTokens, LastOutputTokens: row.CompletionTokens}, true
}
