package central_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

const crossTask = "Bitte develop in den Branch mergen und die Tests laufen lassen"

// TestReclassifyAcrossHosts: a coordinator on host-b sends a task to a
// worker on host-a. Each host alone counts the worker's prompt as human;
// the receiver recognises it after the import, in whichever order the
// hosts deliver, and warns about a host whose clock is off.
func TestReclassifyAcrossHosts(t *testing.T) {
	at := func(s string) time.Time { return time.Date(2026, 10, 5, 20, 0, 0, 0, time.UTC).Add(mustDur(t, s)) }
	write := func(t *testing.T, events ...model.Event) *store.Store {
		s, err := store.Open(filepath.Join(t.TempDir(), "host.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		if err := s.WriteBatch(context.Background(), store.SourceState{}, nil, events); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, order := range []string{"coordinator first", "worker first"} {
		t.Run(order, func(t *testing.T) {
			ctx := context.Background()
			coordHost := write(t,
				model.Event{ID: "claude:c1", SessionID: "claude:coord", TS: at("0s"), Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, Text: "dispatch the work"},
				model.Event{ID: "claude:c2", SessionID: "claude:coord", TS: at("1m"), Kind: model.KindToolUse, Role: "assistant", Actor: model.ActorAgent, ToolName: "Bash",
					Text: `herdr agent prompt w1 "` + crossTask + `"`})
			workerHost := write(t,
				model.Event{ID: "claude:w1", SessionID: "claude:worker", TS: at("1m3s"), Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, Text: crossTask},
				model.Event{ID: "claude:w2", SessionID: "claude:worker", TS: at("2m"), Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, Text: "Und jetzt etwas anderes"})
			cs, err := store.Open(filepath.Join(t.TempDir(), "central.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cs.Close() }()
			deps := ingest.Deps{Store: cs, Adapters: []harness.Adapter{claude.New("")}}
			var log strings.Builder
			srv := &central.Server{Store: cs,
				Hosts: func() central.Hosts {
					return central.Hosts{central.HashToken("ta"): "host-a", central.HashToken("tb"): "host-b"}
				},
				Logf: func(f string, a ...any) { log.WriteString(strings.TrimSpace(fmtf(f, a...)) + "\n") },
				// The receiver's clock is 2 minutes behind the senders'.
				Now: func() time.Time { return time.Now().Add(-2 * time.Minute) },
				AfterImport: func(ctx context.Context, _ string, res store.ImportResult) (int, error) {
					from, _ := time.Parse(time.RFC3339Nano, res.From)
					to, _ := time.Parse(time.RFC3339Nano, res.To)
					return ingest.MarkDispatched(ctx, deps, from, to)
				}}
			ts := httptest.NewTLSServer(srv.Handler())
			defer ts.Close()
			push := func(s *store.Store, tok string) {
				var st central.State
				if _, err := central.Push(ctx, s, &central.Client{URL: ts.URL, Token: tok, HTTP: ts.Client()}, &st, central.PushOptions{}); err != nil {
					t.Fatal(err)
				}
			}
			if order == "coordinator first" {
				push(coordHost, "tb")
				push(workerHost, "ta")
			} else {
				push(workerHost, "ta")
				push(coordHost, "tb")
			}
			st, err := cs.Stats(ctx, store.StatsFilter{})
			if err != nil {
				t.Fatal(err)
			}
			// c1 and w2 stay human, w1 is the coordinator's.
			if st.Total.Human != 2 {
				t.Errorf("central human events = %d, want 2", st.Total.Human)
			}
			if !strings.Contains(log.String(), "1 reclassified") {
				t.Errorf("log:\n%s", log.String())
			}
			if !strings.Contains(log.String(), "WARNING: clock off by 2m0s") {
				t.Errorf("no clock warning:\n%s", log.String())
			}
		})
	}
}

func mustDur(t *testing.T, s string) time.Duration {
	t.Helper()
	d, err := time.ParseDuration(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func fmtf(f string, a ...any) string { return fmt.Sprintf(f, a...) }
