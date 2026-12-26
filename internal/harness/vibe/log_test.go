package vibe

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

// logged returns a session kept as a log that has one turn in its first
// checkpoint.
func logged(t testing.TB, home string) *vibestore.Store {
	t.Helper()
	s := solo(t, home, func(x *vibestore.Session) { x.Log = true })
	s.Turn("eins", "eins!")
	s.Publish(t)
	return s
}

func usageOf(t testing.TB, recs []model.Record) (in, out int64) {
	t.Helper()
	for _, m := range metas(recs) {
		if u, ok := ParseSessionUsage(m.Raw); m.Type == MetaSession && ok {
			return u.InputTokens, u.OutputTokens
		}
	}
	return 0, 0
}

// A log reads as the generations of the same history do, whatever records
// bring it to that state.
func TestLogLayout(t *testing.T) {
	publish := func(s *vibestore.Store, t testing.TB) { s.Publish(t) }
	appendTurn := func(s *vibestore.Store, t testing.TB) { s.Append(t) }
	for _, tt := range []struct {
		name  string
		write func(*vibestore.Store, testing.TB) // how the log learns of the second turn
		then  func(s *vibestore.Store, write func())
	}{
		{"checkpoint", publish, nil},
		{"delta appends", appendTurn, nil},
		{"whole state", func(s *vibestore.Store, t testing.TB) { s.Advance(t) }, nil},
		{"new log", func(s *vibestore.Store, t testing.TB) { s.StartLog(t) }, nil},
		{"delta replaces and removes", appendTurn, func(s *vibestore.Store, write func()) {
			e := s.Tool("file_system.bash", map[string]any{"command": "peile"}, "Nord")
			e["generationStatus"], e["state"] = "in_progress", map[string]any{"status": "running"}
			gone := s.Bash("sleep 1", "")
			write()
			e["generationStatus"], e["state"] = "completed", map[string]any{"status": "completed", "outputText": "Nord"}
			s.Rewind(gone["id"].(string))
		}},
		{"delta sets the history", appendTurn, func(s *vibestore.Store, write func()) {
			u := s.User("drei")
			s.Answer("drei!")
			write()
			s.Summarize(u["id"].(string), true, "Bisher zwei.")
		}},
		{"relocation", appendTurn, func(s *vibestore.Store, write func()) {
			s.Relocate("/home/mara/wetterwarte")
			s.Turn("drei", "drei!")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			read := func(log bool) []model.Record {
				home := t.TempDir()
				s := solo(t, home, func(x *vibestore.Session) { x.Log = log })
				s.Turn("eins", "eins!")
				s.Publish(t)
				write := func() {
					if log {
						tt.write(s, t)
					} else {
						s.Publish(t)
					}
				}
				s.Turn("zwei", "zwei!")
				write()
				if tt.then != nil {
					tt.then(s, write)
					write()
				}
				recs, _ := parse(t, adapter(home), s.Dir(), 0)
				return recs
			}
			got, want := read(true), read(false)
			equalLines(t, lines(got), lines(want))
			if g, w := merged(got), merged(want); g != w {
				t.Errorf("session = %+v\nwant      %+v", g, w)
			}
			gi, go_ := usageOf(t, got)
			wi, wo := usageOf(t, want)
			if gi != wi || go_ != wo || gi == 0 {
				t.Errorf("tokens = %d/%d, want %d/%d", gi, go_, wi, wo)
			}
		})
	}
}

// What a running turn appends is read from the cursor on.
func TestLogCursor(t *testing.T) {
	home := t.TempDir()
	s := logged(t, home)
	for i := range 6 { // more than one chunk
		s.Turn("frage", "antwort")
		if i%2 == 0 {
			s.Publish(t)
		}
	}
	s.Publish(t)
	a := adapter(home)
	_, end := parse(t, a, s.Dir(), 0)
	s.Turn("zwei", "zwei!")
	s.Append(t)
	recs, next := parse(t, a, s.Dir(), end)
	equalLines(t, lines(recs), []string{"message human/typed: zwei", "message agent: zwei!"})

	// A delta may name an entry that is in a chunk read long ago.
	first := s.Entry(0)
	first["updatedAt"] = first["updatedAt"].(int64) + 1
	s.Append(t)
	recs, _ = parse(t, a, s.Dir(), next)
	equalLines(t, lines(recs), nil)
}

// A writer that died mid-line leaves a line without a digest of its own, and
// one still writing a line without its newline; neither counts.
func TestLogTornLines(t *testing.T) {
	home := t.TempDir()
	s := logged(t, home)
	appendRaw(t, s.LogPath(), `{"payload":{"watermark":9},"previous_rec`+"\n")
	s.Turn("zwei", "zwei!")
	s.Append(t)
	appendRaw(t, s.LogPath(), `{"payload":{"delta":[`)
	recs, _ := parse(t, adapter(home), s.Dir(), 0)
	equalLines(t, lines(recs), []string{"message human/typed: eins", "message agent: eins!",
		"message human/typed: zwei", "message agent: zwei!"})
}

func appendRaw(t testing.TB, path, s string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, s...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A record that is lost, or a document that is missing, is damage: an error,
// and not the one for "no session yet".
func TestLogBroken(t *testing.T) {
	for _, tt := range []struct {
		name  string
		harm  func(t testing.TB, s *vibestore.Store)
		wants string
	}{
		{"sequence gap", func(t testing.TB, s *vibestore.Store) {
			s.Turn("zwei", "zwei!")
			s.Append(t)
			b, err := os.ReadFile(s.LogPath())
			if err != nil {
				t.Fatal(err)
			}
			all := strings.SplitAfter(string(b), "\n")
			// Drop the first record of the turn.
			all = append(all[:2], all[3:]...)
			if err := os.WriteFile(s.LogPath(), []byte(strings.Join(all, "")), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "sequence gap"},
		{"no documents", func(t testing.TB, s *vibestore.Store) {
			if err := os.RemoveAll(filepath.Join(s.Dir(), "documents")); err != nil {
				t.Fatal(err)
			}
		}, "incomplete"},
		{"no log", func(t testing.TB, s *vibestore.Store) {
			if err := os.RemoveAll(filepath.Join(s.Dir(), "logs")); err != nil {
				t.Fatal(err)
			}
		}, "incomplete"},
		{"no checkpoint", func(t testing.TB, s *vibestore.Store) {
			b, err := os.ReadFile(s.LogPath())
			if err != nil {
				t.Fatal(err)
			}
			first, _, _ := strings.Cut(string(b), "\n")
			if err := os.WriteFile(s.LogPath(), []byte(first+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "no checkpoint"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			s := logged(t, home)
			tt.harm(t, s)
			_, err := adapter(home).Parse(context.Background(), s.Dir(), 0, func(model.Record) error { return nil })
			if err == nil || errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), tt.wants) {
				t.Errorf("Parse = %v, want %q", err, tt.wants)
			}
		})
	}
}

// A record type this version does not know may change the history: the
// session is left for a later one, and doctor names the type.
func TestLogUnknownRecord(t *testing.T) {
	home := t.TempDir()
	s := logged(t, home)
	s.Record(t, "history_folded", map[string]any{})
	a := adapter(home)
	if recs, end := parse(t, a, s.Dir(), 5); len(recs) != 0 || end != 5 {
		t.Errorf("%d records, cursor %d", len(recs), end)
	}
	r := check(t, home)
	wantKeys(t, "record types", r.UnknownRecordTypes, "log record history_folded")
	if r.Skipped["newer_format"] != 1 {
		t.Errorf("skipped = %v", r.Skipped)
	}
}

func TestLogCheckFormatClean(t *testing.T) {
	home := t.TempDir()
	s := logged(t, home)
	s.Turn("zwei", "zwei!")
	s.Append(t)
	r := check(t, home)
	if len(r.UnknownRecordTypes)+len(r.UnknownBlockTypes)+len(r.MissingFields) != 0 || r.Malformed.Count != 0 {
		t.Errorf("drift: %+v", r)
	}
	if r.Sources != 1 || r.Lines != 4 {
		t.Errorf("sources %d, lines %d", r.Sources, r.Lines)
	}
}

// A whole state replaces the history, not the facts of the records before it.
func TestLogRelocationBeforeWholeState(t *testing.T) {
	home := t.TempDir()
	s := logged(t, home)
	s.Relocate("/home/mara/wetterwarte")
	s.Append(t)
	s.Turn("zwei", "zwei!")
	s.Advance(t)
	st, err := adapter(home).load(context.Background(), s.Dir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := st.runtime.Metadata.Cwd; got != "/home/mara/wetterwarte" {
		t.Errorf("cwd = %q", got)
	}
	if len(st.entries) != 5 {
		t.Errorf("%d entries", len(st.entries))
	}
}
