//go:build realdata

// Sanity check against a local OpenCode database. Never run in CI; prints
// aggregate counts only (no content). The database is opened read-only:
//
//	OPENCODE_DB=~/.local/share/opencode/opencode.db go test -tags realdata -run TestRealData -v ./internal/harness/opencode/
package opencode

import (
	"context"
	"fmt"
	"os"
	"sort"
	"testing"

	"github.com/seletz/total-recall/internal/model"
)

func TestRealData(t *testing.T) {
	a := New(os.Getenv("OPENCODE_DB"))
	srcs, err := a.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if len(srcs) == 0 {
		t.Skip("no OpenCode database")
	}
	counts := map[string]int{}
	sessions := map[string]bool{}
	ids := map[string]bool{}
	dup, atts := 0, 0
	var tokIn, tokOut int64
	cursor, err := a.Parse(context.Background(), srcs[0], 0, func(r model.Record) error {
		if r.Session.ID != "" {
			sessions[r.Session.ID] = true
		}
		for _, e := range r.Events {
			if ids[e.ID] {
				dup++
			}
			ids[e.ID] = true
			counts[fmt.Sprintf("event %s/%s", e.Kind, e.Actor)]++
			atts += len(e.Attachments)
			tokIn += e.TokensIn
			tokOut += e.TokensOut
		}
		for _, m := range r.Meta {
			counts["meta "+m.Type]++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("%-40s %d", k, counts[k])
	}
	t.Logf("sessions %d, events %d, duplicate IDs %d, attachments %d, tokens in %d out %d, cursor %d",
		len(sessions), len(ids), dup, atts, tokIn, tokOut, cursor)
	rep, err := a.CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("doctor: clean=%v lines=%d unknown records=%d blocks=%d missing=%d malformed=%d",
		rep.Clean(), rep.Lines, len(rep.UnknownRecordTypes), len(rep.UnknownBlockTypes), len(rep.MissingFields), rep.Malformed.Count)
	for k := range rep.UnknownRecordTypes {
		t.Logf("  unknown record type %s", k)
	}
	for k := range rep.UnknownBlockTypes {
		t.Logf("  unknown block type %s", k)
	}
	if dup > 0 {
		t.Errorf("%d duplicate event IDs", dup)
	}
}
