//go:build realdata

// Sanity check against the local Cowork sessions of Claude Desktop. Never
// run in CI; prints aggregate counts only (no content, no titles). The
// files are only read:
//
//	go test -tags realdata -run TestRealData -v ./internal/harness/cowork/
//
// COWORK_DIR overrides the default directory.
package cowork

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/model"
)

func TestRealData(t *testing.T) {
	dir := os.Getenv("COWORK_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = DefaultDir(runtime.GOOS, home, os.Getenv("APPDATA"))
	}
	a := New(dir)
	srcs, err := a.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if len(srcs) == 0 {
		t.Skip("no Cowork sessions")
	}
	counts := map[string]int{}
	sessions, named, ids := map[string]bool{}, map[string]bool{}, map[string]bool{}
	withCwd, vmCwd, cwdMissing := map[string]bool{}, 0, map[string]bool{}
	dup, malformed := 0, 0
	for _, p := range srcs {
		if _, err := a.Parse(context.Background(), p, 0, func(r model.Record) error {
			sessions[r.Session.ID] = true
			if r.Session.Name != "" {
				named[r.Session.ID] = true
			}
			if c := r.Session.Cwd; c != "" {
				withCwd[r.Session.ID] = true
				if strings.HasPrefix(c, "/sessions") || strings.Contains(c, "local-agent-mode-sessions") {
					vmCwd++
				}
				if _, err := os.Stat(c); err != nil {
					cwdMissing[r.Session.ID] = true
				}
			}
			if !strings.HasPrefix(r.Session.ID, "cowork:") {
				malformed++
			}
			for _, e := range r.Events {
				if ids[e.ID] {
					dup++
				}
				ids[e.ID] = true
				counts[fmt.Sprintf("event %s/%s", e.Kind, e.Actor)]++
			}
			for _, m := range r.Meta {
				counts["meta "+m.Type]++
			}
			return nil
		}); err != nil {
			t.Fatalf("Parse: %v", err)
		}
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("%-40s %d", k, counts[k])
	}
	t.Logf("sources %d, sessions %d, with title %d, events %d, duplicate IDs %d, foreign session IDs %d",
		len(srcs), len(sessions), len(named), len(ids), dup, malformed)
	t.Logf("sessions with a project folder %d (folder no longer on disk: %d), records with a VM path as cwd %d",
		len(withCwd), len(cwdMissing), vmCwd)
	mem, ok, err := a.Memory()
	if err != nil {
		t.Fatal(err)
	}
	files, agents := 0, 0
	for _, p := range mem {
		files += len(p.Files)
		if strings.HasSuffix(p.Key, "/agent") {
			agents++
		}
	}
	t.Logf("memory: ok %v, %d projects (%d agents), %d files", ok, len(mem), agents, files)
	if dup != 0 || malformed != 0 || vmCwd != 0 {
		t.Error("duplicate event IDs or session IDs without the cowork prefix")
	}
}
