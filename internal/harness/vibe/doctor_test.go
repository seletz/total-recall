package vibe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

var _ harness.FormatChecker = (*Adapter)(nil)

func check(t *testing.T, home string) harness.FormatReport {
	t.Helper()
	r, err := adapter(home).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCheckFormatClean(t *testing.T) {
	home := t.TempDir()
	vibestore.Demo(t, filepath.Join(home, "logs", "session"))
	r := check(t, home)
	if !r.Clean() || r.Harness != "vibe" || r.Sources != 3 || r.Lines == 0 || len(r.Versions) != 0 || len(r.Notes) != 0 {
		t.Errorf("report = %+v, unknown %v %v, missing %v", r, r.UnknownRecordTypes, r.UnknownBlockTypes, r.MissingFields)
	}
	for k, n := range r.Skipped {
		if n != 0 {
			t.Errorf("skipped %s = %d", k, n)
		}
	}
}

// Every value Vibe 3.2.8 declares is known, seen in a session or not.
func TestCheckFormatDeclaredValues(t *testing.T) {
	home := t.TempDir()
	s := solo(t, home, nil)
	for _, st := range []string{"pending", "running", "blocked", "completed", "failed", "cancelled", "skipped"} {
		s.Tool("t", nil, "")["state"] = map[string]any{"status": st}
	}
	for _, k := range []string{"tool", "shell", "file_edit", "file_search", "file_read", "todo", "file_write", "user_question",
		"web_search", "web_fetch", "skill", "subagent", "worktree", "process", "scratchpad"} {
		s.Tool("t", nil, "")["detail"] = map[string]any{"kind": k, "toolName": "t"}
	}
	s.Add(vibestore.Entry{"type": "callback", "id": "cb"})
	s.Add(vibestore.Entry{"type": "message", "id": "m", "role": "system", "content": []any{}}) // no source
	s.Publish(t)
	if r := check(t, home); !r.Clean() {
		t.Errorf("unknown %v %v, missing %v", r.UnknownRecordTypes, r.UnknownBlockTypes, r.MissingFields)
	}
}

func TestCheckFormatFindsDrift(t *testing.T) {
	home := t.TempDir()
	vibestore.Drift(t, filepath.Join(home, "logs", "session"))
	r := check(t, home)
	wantKeys(t, "record types", r.UnknownRecordTypes, "hologram", "layout log", "store_format_minor 12")
	wantKeys(t, "block types", r.UnknownBlockTypes, "effect.state.status/paused", "message/video")
	if f := r.UnknownRecordTypes["hologram"]; f != nil && !strings.HasSuffix(f.Example, vibestore.DriftID+":hologram-1") {
		t.Errorf("example = %q", f.Example)
	}
	if len(r.MissingFields) != 0 || r.Malformed.Count != 0 || r.Clean() {
		t.Errorf("report = %+v", r)
	}
	want := map[string]int64{"old_format": 1, "imported": 1, "target_runtime": 1, "newer_format": 1}
	for k, n := range want {
		if r.Skipped[k] != n {
			t.Errorf("skipped %s = %d, want %d", k, r.Skipped[k], n)
		}
	}
	got, err := adapter(home).Skipped()
	if err != nil || got != (Skipped{OldFormat: 1, Imported: 1, Target: 1, NewerFormat: 1}) {
		t.Errorf("Skipped = %+v, %v", got, err)
	}
}

func wantKeys(t *testing.T, what string, m map[string]*harness.Finding, want ...string) {
	t.Helper()
	var got []string
	for k := range m {
		got = append(got, k)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestCheckFormatOfOneSession(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, s *vibestore.Store)
		check func(t *testing.T, r harness.FormatReport)
	}{
		{"missing fields", func(t *testing.T, s *vibestore.Store) {
			e := s.Tool("t", nil, "")
			e["detail"], e["state"] = map[string]any{}, map[string]any{}
			delete(e, "generationStatus")
			s.Add(vibestore.Entry{"type": "message", "id": "m"})
			s.Add(vibestore.Entry{"type": "checkpoint", "id": "c"})
			s.Add(vibestore.Entry{"type": "agent_result", "id": "a"})
			s.Add(vibestore.Entry{"id": "typeless"})
			s.Publish(t)
		}, func(t *testing.T, r harness.FormatReport) {
			for typ, fields := range map[string][]string{
				"effect": {"detail.kind", "detail.toolName", "generationStatus", "state.status"}, "message": {"content", "role"},
				"checkpoint": {"kind"}, "agent_result": {"outcome"}, "entry": {"type"},
			} {
				wantKeys(t, typ, r.MissingFields[typ], fields...)
			}
		}},
		{"unknown values", func(t *testing.T, s *vibestore.Store) {
			s.Add(vibestore.Entry{"type": "message", "id": "m", "role": "narrator", "source": "telepathy", "content": []any{}})
			s.Tool("t", nil, "")["detail"] = map[string]any{"kind": "teleport", "toolName": "t"}
			s.Add(vibestore.Entry{"type": "agent_result", "id": "a", "outcome": "vanished"})
			s.Add(vibestore.Entry{"type": "reasoning", "id": "r", "generationStatus": "paused"})
			s.Publish(t)
		}, func(t *testing.T, r harness.FormatReport) {
			wantKeys(t, "block types", r.UnknownBlockTypes, "agent_result.outcome/vanished", "effect.detail.kind/teleport",
				"message.role/narrator", "message.source/telepathy", "reasoning.generationStatus/paused")
		}},
		{"field of another type", func(t *testing.T, s *vibestore.Store) {
			s.Add(vibestore.Entry{"type": "message", "id": "m", "role": "user", "content": "plain text"})
			s.Publish(t)
		}, func(t *testing.T, r harness.FormatReport) {
			if r.Malformed.Count != 1 {
				t.Errorf("malformed = %+v", r.Malformed)
			}
		}},
		{"time of another type", func(t *testing.T, s *vibestore.Store) {
			s.Add(vibestore.Entry{"type": "message", "id": "m", "createdAt": "today"})
			s.Publish(t)
		}, func(t *testing.T, r harness.FormatReport) {
			if r.Malformed.Count != 1 || !strings.Contains(r.Malformed.Example, soloID) {
				t.Errorf("malformed = %+v", r.Malformed)
			}
		}},
		{"other store format", func(t *testing.T, s *vibestore.Store) {
			s.Turn("eins", "eins!")
			s.Publish(t)
			vibestore.SetCurrent(t, s.Dir(), map[string]any{"store_format": "mistral.vibe.unified-session-store/v2"})
		}, func(t *testing.T, r harness.FormatReport) {
			wantKeys(t, "record types", r.UnknownRecordTypes, "store_format mistral.vibe.unified-session-store/v2")
		}},
		{"no generation", func(t *testing.T, s *vibestore.Store) {
			s.Turn("eins", "eins!")
			s.Publish(t)
			vibestore.SetCurrent(t, s.Dir(), map[string]any{"generation": nil})
		}, func(t *testing.T, r harness.FormatReport) {
			wantKeys(t, "CURRENT", r.MissingFields["CURRENT"], "generation")
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			tt.setup(t, solo(t, home, nil))
			tt.check(t, check(t, home))
		})
	}
}

func TestCheckFormatNotes(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string // below the home; {else} is a directory outside
		want  []string          // one substring per note
	}{
		{"defaults", map[string]string{"config.toml": "[session_logging]\nenabled = true\n"}, nil},
		{"logging off", map[string]string{"config.toml": "[session_logging]\nenabled = false\n"}, []string{"enabled = false"}},
		{"config.toml wins", map[string]string{"config.toml": "[session_logging]\nenabled = true\n",
			"config.d/a.toml": "[session_logging]\nenabled = false\n"}, nil},
		{"moved", map[string]string{"config.d/a.toml": "[session_logging]\nsave_dir = '{else}'\n"}, []string{"save_dir moved to "}},
		{"moved to where it was", map[string]string{"config.toml": "[session_logging]\nsave_dir = '{home}/logs/session'\n"}, nil},
		{"relative", map[string]string{"config.toml": "[session_logging]\nsave_dir = 'logs'\n"}, []string{"relative"}},
		{"broken", map[string]string{"config.toml": "[[["}, []string{"cannot be read"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home, other := t.TempDir(), t.TempDir()
			for name, body := range tt.files {
				p := filepath.Join(home, name)
				if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
					t.Fatal(err)
				}
				body = strings.NewReplacer("{else}", other, "{home}", home).Replace(body)
				if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r := check(t, home)
			ok := len(r.Notes) == len(tt.want)
			for i := 0; ok && i < len(tt.want); i++ {
				ok = strings.Contains(r.Notes[i], tt.want[i])
			}
			if !ok || !r.Clean() {
				t.Errorf("notes = %q, want %q", r.Notes, tt.want)
			}
		})
	}
}

func TestCheckFormatCancelled(t *testing.T) {
	home := t.TempDir()
	vibestore.Demo(t, filepath.Join(home, "logs", "session"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := adapter(home).CheckFormat(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}
