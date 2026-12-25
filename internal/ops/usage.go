package ops

import (
	"context"
	"strings"

	"github.com/seletz/total-recall/internal/harness/claudeai"
	"github.com/seletz/total-recall/internal/harness/cowork"
	"github.com/seletz/total-recall/internal/harness/crush"
	"github.com/seletz/total-recall/internal/harness/vibe"
	"github.com/seletz/total-recall/internal/store"
)

// SessionUsage is a harness's own account of the model use of a session,
// for harnesses that keep no tokens per event (Crush, #446; Vibe, #574).
type SessionUsage struct {
	Harness string
	// Sums says which numbers the harness keeps. Without it (Crush) they
	// are Cost, the sum over the session, and ContextTokens and
	// LastOutputTokens, the values of the last step. With it (Vibe) they
	// are the token sums over the session, and there is no cost.
	Sums             bool
	Cost             float64
	ContextTokens    int64
	LastOutputTokens int64
	// InputTokens is the whole input, CachedInputTokens the cached part.
	InputTokens       int64
	CachedInputTokens int64
	OutputTokens      int64
}

// LoadSessionUsage returns the usage the harness recorded for the session
// sessionID, nil when it has none (every harness with tokens per event).
func LoadSessionUsage(ctx context.Context, st *store.Store, sessionID string) (*SessionUsage, error) {
	name, _, _ := strings.Cut(sessionID, ":")
	var typ string
	switch name {
	case crush.HarnessName:
		typ = crush.MetaSession
	case vibe.HarnessName:
		typ = vibe.MetaSession
	default:
		return nil, nil
	}
	raw, ok, err := st.LatestMeta(ctx, sessionID, typ)
	if err != nil || !ok {
		return nil, err
	}
	if name == vibe.HarnessName {
		if u, ok := vibe.ParseSessionUsage(raw); ok {
			return &SessionUsage{Harness: name, Sums: true, InputTokens: u.InputTokens, CachedInputTokens: u.CachedInputTokens, OutputTokens: u.OutputTokens}, nil
		}
		return nil, nil
	}
	if u, ok := crush.ParseSessionUsage(raw); ok {
		return &SessionUsage{Harness: name, Cost: u.Cost, ContextTokens: u.ContextTokens, LastOutputTokens: u.LastOutputTokens}, nil
	}
	return nil, nil
}

// LoadForkedFrom returns the ID of the session that sessionID is a fork of,
// as the harness recorded it; "" when it is none. A fork is no subagent: it
// counts as a session of its own and has no parent (Vibe, #576).
func LoadForkedFrom(ctx context.Context, st *store.Store, sessionID string) (string, error) {
	if name, _, _ := strings.Cut(sessionID, ":"); name != vibe.HarnessName {
		return "", nil
	}
	raw, ok, err := st.LatestMeta(ctx, sessionID, vibe.MetaSession)
	if err != nil || !ok {
		return "", err
	}
	return vibe.ParseForkedFrom(raw), nil
}

// HarnessLabel is the display name of a harness in notes ("Crush").
func HarnessLabel(name string) string {
	switch name {
	case "claude":
		return "Claude Code"
	case crush.HarnessName:
		return "Crush"
	case vibe.HarnessName:
		return "Vibe"
	case cowork.HarnessName:
		return "Cowork"
	case claudeai.HarnessName:
		return "claude.ai"
	}
	return name
}
