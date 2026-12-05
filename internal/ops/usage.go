package ops

import (
	"context"
	"strings"

	"github.com/seletz/total-recall/internal/harness/claudeai"
	"github.com/seletz/total-recall/internal/harness/cowork"
	"github.com/seletz/total-recall/internal/harness/crush"
	"github.com/seletz/total-recall/internal/store"
)

// SessionUsage is a harness's own account of the model use of a session,
// for harnesses that keep no tokens per event (Crush, #446). Cost is the
// sum over the session; ContextTokens and LastOutputTokens are the values
// of the last step, not sums.
type SessionUsage struct {
	Harness          string
	Cost             float64
	ContextTokens    int64
	LastOutputTokens int64
}

// LoadSessionUsage returns the usage the harness recorded for the session
// sessionID, nil when it has none (every harness with tokens per event).
func LoadSessionUsage(ctx context.Context, st *store.Store, sessionID string) (*SessionUsage, error) {
	if !strings.HasPrefix(sessionID, crush.HarnessName+":") {
		return nil, nil
	}
	raw, ok, err := st.LatestMeta(ctx, sessionID, crush.MetaSession)
	if err != nil || !ok {
		return nil, err
	}
	u, ok := crush.ParseSessionUsage(raw)
	if !ok {
		return nil, nil
	}
	return &SessionUsage{Harness: crush.HarnessName, Cost: u.Cost, ContextTokens: u.ContextTokens, LastOutputTokens: u.LastOutputTokens}, nil
}

// HarnessLabel is the display name of a harness in notes ("Crush").
func HarnessLabel(name string) string {
	switch name {
	case "claude":
		return "Claude Code"
	case crush.HarnessName:
		return "Crush"
	case cowork.HarnessName:
		return "Cowork"
	case claudeai.HarnessName:
		return "claude.ai"
	}
	return name
}
