package store

import (
	"slices"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/model"
)

func TestTokenStats(t *testing.T) {
	s, _ := openTestStore(t)
	sess, evs := sampleBatch()
	// e4: 10 in (6 read, 3 write, 1 fresh), 20 out. e5: 100 in (90 read, 0 write), 5 out, other model.
	// e2 gets counts only through SQL below (a row archived without raw: no split).
	evs[4].TokensIn, evs[4].TokensCacheRead, evs[4].TokensCacheWrite, evs[4].TokensOut, evs[4].Model = 100, 90, 0, 5, "m2"
	evs[4].TS = ts("2026-11-01T01:00:00Z") // the next local day
	if err := s.WriteBatch(ctx, SourceState{Path: "/src/a.jsonl", Harness: "claude"}, sess, evs); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db().ExecContext(ctx, "UPDATE events SET tokens_in = 50, tokens_out = 2, model = 'm1' WHERE id = 'claude:e2'"); err != nil {
		t.Fatal(err)
	}
	berlin, _ := time.LoadLocation("Europe/Berlin")
	got, err := s.TokenStats(ctx, StatsFilter{Location: berlin})
	if err != nil {
		t.Fatal(err)
	}
	// e4 = 10/6/3/20 (m1), e5 = 100/90/0/5 (m2), e2 = 50 unsplit/2 (m1).
	want := Tokens{Events: 3, Input: 160, Fresh: 11, CacheRead: 96, CacheWrite: 3, Unsplit: 50, Output: 27}
	if got.Total != want {
		t.Errorf("Total = %+v, want %+v", got.Total, want)
	}
	if got.Total.Input != got.Total.Fresh+got.Total.CacheRead+got.Total.CacheWrite+got.Total.Unsplit {
		t.Errorf("parts do not add up: %+v", got.Total)
	}
	if len(got.ByModel) != 2 || got.ByModel[0].Model != "m2" || got.ByModel[0].Input != 100 || got.ByModel[1].Model != "m1" || got.ByModel[1].Input != 60 {
		t.Errorf("ByModel = %+v (largest input first)", got.ByModel)
	}
	if len(got.ByDay) != 2 || got.ByDay[0].Day != "2026-10-31" || got.ByDay[0].Input != 60 || got.ByDay[1].Day != "2026-11-01" || got.ByDay[1].Input != 100 {
		t.Errorf("ByDay = %+v", got.ByDay)
	}
	// The range filters like Stats does.
	got, err = s.TokenStats(ctx, StatsFilter{Since: ts("2026-11-01T00:00:00Z"), Location: berlin})
	if err != nil || got.Total.Events != 1 || got.Total.Input != 100 {
		t.Errorf("filtered = %+v, %v", got.Total, err)
	}
	// Empty range: zero value, no nil-map trouble.
	got, err = s.TokenStats(ctx, StatsFilter{Since: ts("2030-01-01T00:00:00Z")})
	if err != nil || got.Total != (Tokens{}) || len(got.ByDay) != 0 {
		t.Errorf("empty = %+v, %v", got, err)
	}
}

// TestTokenStatsWithoutEventTokens: sessions with agent events but no token
// counts in the range are counted per harness (Crush keeps no tokens per
// event); sessions with counts, and sessions without agent events, are not.
func TestTokenStatsWithoutEventTokens(t *testing.T) {
	s, _ := openTestStore(t)
	sess, evs := sampleBatch() // claude:s1 has agent events with tokens below
	evs[4].TokensIn, evs[4].TokensOut = 10, 2
	if err := s.WriteBatch(ctx, SourceState{Path: "/src/a.jsonl", Harness: "claude"}, sess, evs); err != nil {
		t.Fatal(err)
	}
	agent := func(id, sid, at string) model.Event {
		return model.Event{ID: id, SessionID: sid, TS: ts(at), Kind: model.KindMessage, Role: model.RoleAssistant, Actor: model.ActorAgent, Text: "x"}
	}
	human := func(id, sid, at string) model.Event {
		return model.Event{ID: id, SessionID: sid, TS: ts(at), Kind: model.KindMessage, Role: model.RoleUser, Actor: model.ActorHuman, Text: "x"}
	}
	crushSess := []model.Session{{ID: "crush:a", Harness: "crush"}, {ID: "crush:b", Harness: "crush"}, {ID: "crush:c", Harness: "crush"}}
	crushEvs := []model.Event{
		agent("crush:a1", "crush:a", "2026-10-31T10:00:00Z"), agent("crush:a2", "crush:a", "2026-10-31T10:01:00Z"),
		agent("crush:b1", "crush:b", "2026-11-05T10:00:00Z"),
		human("crush:c1", "crush:c", "2026-10-31T11:00:00Z"), // no agent event: not counted
	}
	if err := s.WriteBatch(ctx, SourceState{Path: "/p/.crush/crush.db", Harness: "crush"}, crushSess, crushEvs); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		f    StatsFilter
		want []HarnessSessions
	}{
		{"all", StatsFilter{}, []HarnessSessions{{"crush", 2}}},
		{"range", StatsFilter{Until: ts("2026-11-01T00:00:00Z")}, []HarnessSessions{{"crush", 1}}},
		{"none", StatsFilter{Since: ts("2030-01-01T00:00:00Z")}, []HarnessSessions{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.TokenStats(ctx, tt.f)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.WithoutEventTokens, tt.want) {
				t.Errorf("WithoutEventTokens = %+v, want %+v", got.WithoutEventTokens, tt.want)
			}
		})
	}
}
