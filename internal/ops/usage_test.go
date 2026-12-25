package ops

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

func TestLoadSessionUsage(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	metas := []model.Meta{
		{ID: "crush:m1", SessionID: "crush:s1", Type: "session", Raw: `{"id":"s1","prompt_tokens":100,"completion_tokens":7,"cost":0.01}`},
		{ID: "crush:m2", SessionID: "crush:s1", Type: "session", Raw: `{"id":"s1","prompt_tokens":900,"completion_tokens":40,"cost":0.05}`},
		{ID: "vibe:m1", SessionID: "vibe:s1", Type: "session", Raw: `{"id":"s1","token_usage":{"inputTokens":1200,"cachedInputTokens":1000,"outputTokens":80}}`},
		{ID: "vibe:m2", SessionID: "vibe:s1", Type: "session", Raw: `{"id":"s1","token_usage":{"inputTokens":2400,"cachedInputTokens":2000,"outputTokens":160}}`},
		{ID: "vibe:m3", SessionID: "vibe:s2", Type: "session", Raw: `{"id":"s2"}`},
	}
	if _, err := st.WriteBatchOpts(ctx, store.SourceState{}, nil, nil, store.WriteOptions{Meta: metas}); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		sid  string
		want *SessionUsage
	}{
		{"crush:s1", &SessionUsage{Harness: "crush", Cost: 0.05, ContextTokens: 900, LastOutputTokens: 40}},
		{"crush:s2", nil},
		{"vibe:s1", &SessionUsage{Harness: "vibe", Sums: true, InputTokens: 2400, CachedInputTokens: 2000, OutputTokens: 160}},
		{"vibe:s2", nil},
		{"claude:s1", nil},
	}
	for _, tt := range tests {
		got, err := LoadSessionUsage(ctx, st, tt.sid)
		if err != nil {
			t.Fatal(err)
		}
		if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
			t.Errorf("LoadSessionUsage(%s) = %+v, want %+v", tt.sid, got, tt.want)
		}
	}
}
