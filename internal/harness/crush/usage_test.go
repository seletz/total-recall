package crush

import "testing"

func TestParseSessionUsage(t *testing.T) {
	tests := []struct {
		raw  string
		want SessionUsage
		ok   bool
	}{
		{`{"id":"s1","prompt_tokens":48200,"completion_tokens":5310,"cost":0.21}`, SessionUsage{0.21, 48200, 5310}, true},
		{`{"id":"s1","cost":0}`, SessionUsage{}, true},
		{`{"id":"s1"}`, SessionUsage{}, false},
		{`not json`, SessionUsage{}, false},
	}
	for _, tt := range tests {
		got, ok := ParseSessionUsage(tt.raw)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ParseSessionUsage(%s) = %+v, %v", tt.raw, got, ok)
		}
	}
}

// TestSessionMetaCarriesUsage: the session meta record the adapter emits
// is what ParseSessionUsage reads.
func TestSessionMetaCarriesUsage(t *testing.T) {
	l := layout{t.TempDir()}
	buildFixture(t, l.dir)
	recs, _ := parseAll(t, l.adapter(), l.db("kompass"), 0)
	for _, r := range recs {
		for _, m := range r.Meta {
			if m.SessionID != "crush:s1" {
				continue
			}
			u, ok := ParseSessionUsage(m.Raw)
			if !ok || m.Type != MetaSession || u.ContextTokens != 1200 || u.LastOutputTokens != 300 {
				t.Errorf("usage of %s = %+v, %v", m.Raw, u, ok)
			}
			return
		}
	}
	t.Error("no session meta record for crush:s1")
}
