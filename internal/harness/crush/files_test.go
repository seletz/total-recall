package crush

import (
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/blobref"
	"github.com/seletz/total-recall/internal/harness/crush/crushdb"
	"github.com/seletz/total-recall/internal/model"
)

// metas returns the meta records of type typ in recs.
func metas(recs []model.Record, typ string) []model.Meta {
	var out []model.Meta
	for _, r := range recs {
		for _, m := range r.Meta {
			if m.Type == typ {
				out = append(out, m)
			}
		}
	}
	return out
}

func addFiles(t testing.TB, db *crushdb.DB) {
	t.Helper()
	must(t, db.AddFile(crushdb.File{ID: "f1", SessionID: "s1", Path: "/src/kompass/tiles/loader.go", Content: "package tiles\n", Version: 0, CreatedAt: t0 + 3}))
	must(t, db.AddFile(crushdb.File{ID: "f2", SessionID: "s1", Path: "/src/kompass/tiles/loader.go", Content: "package tiles\n\nfunc Load() {}\n", Version: 1, CreatedAt: t0 + 7}))
	must(t, db.AddFile(crushdb.File{ID: "f3", SessionID: "s1", Path: "/src/kompass/tiles/x.bin", Content: "\xff\xfe\x00", Version: 0, CreatedAt: t0 + 8}))
}

// TestFileVersions: every row of files is a meta record file-history of
// its session; with file history the content is an attachment (text or
// binary) referenced by "blob" in the line, without it the line is the
// index alone; never the content inline (#455).
func TestFileVersions(t *testing.T) {
	tests := []struct {
		name  string
		opts  []Option
		atts  int // attachments over all file records
		blobs bool
	}{
		{"with file history", []Option{WithFileHistory(true)}, 3, true},
		{"without", nil, 0, false},
		{"over the cap", []Option{WithFileHistory(true), WithFileHistoryMaxBytes(16)}, 2, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := layout{t.TempDir()}
			buildFixture(t, l.dir)
			addFiles(t, reopen(t, l.db("kompass")))
			recs, end := parseAll(t, l.adapter(tt.opts...), l.db("kompass"), 0)
			fs := metas(recs, MetaFileHistory)
			if len(fs) != 3 {
				t.Fatalf("%d file records, want 3", len(fs))
			}
			atts := 0
			for _, m := range fs {
				atts += len(m.Attachments)
				if m.SessionID != "crush:s1" || !strings.HasPrefix(m.ID, "crush:file-") || strings.Contains(m.Raw, `"content"`) || !strings.Contains(m.Raw, `"path":"/src/kompass/tiles/`) {
					t.Errorf("file record %+v", m)
				}
				if len(m.Attachments) == 1 {
					a := m.Attachments[0]
					if a.SHA256 != blobref.Hash(a.Data) || !strings.Contains(m.Raw, `"blob":"`+blobref.Prefix+a.SHA256+`"`) {
						t.Errorf("attachment %s not referenced in %s", a.SHA256, m.Raw)
					}
				}
				if !tt.blobs && strings.Contains(m.Raw, `"blob"`) {
					t.Errorf("index-only record references a blob: %s", m.Raw)
				}
			}
			if atts != tt.atts {
				t.Errorf("%d attachments, want %d", atts, tt.atts)
			}
			if tt.name == "with file history" {
				if a := fs[2].Attachments[0]; a.MediaType != "application/octet-stream" || fs[0].Attachments[0].MediaType != "text/plain" {
					t.Errorf("media types %s / %s", fs[0].Attachments[0].MediaType, a.MediaType)
				}
			}
			if _, f := unpackCursor(end); f != 4 {
				t.Errorf("file cursor = %d, want 4", f)
			}
			// Nothing new: nothing again.
			again, end2 := parseAll(t, l.adapter(tt.opts...), l.db("kompass"), end)
			if len(metas(again, MetaFileHistory)) != 0 || len(events(again)) != 0 || end2 != end {
				t.Errorf("re-parse: %d file records, %d events, cursor %d → %d", len(metas(again, MetaFileHistory)), len(events(again)), end, end2)
			}
		})
	}
}

// TestFilesResumeAndLegacyCursor: a file added later comes from the cursor
// once; a cursor of a version before #455 (a message rowid alone) reads no
// message again but every file.
func TestFilesResumeAndLegacyCursor(t *testing.T) {
	l := layout{t.TempDir()}
	buildFixture(t, l.dir)
	db := reopen(t, l.db("kompass"))
	addFiles(t, db)
	a := l.adapter(WithFileHistory(true))
	_, end := parseAll(t, a, l.db("kompass"), 0)
	must(t, db.AddFile(crushdb.File{ID: "f4", SessionID: "c9", Path: "/src/kompass/tiles/loader_test.go", Content: "package tiles\n", CreatedAt: t0 + 20}))
	recs, end2 := parseAll(t, a, l.db("kompass"), end)
	if fs := metas(recs, MetaFileHistory); len(fs) != 1 || fs[0].ID != "crush:file-f4" || fs[0].SessionID != "crush:c9" || len(events(recs)) != 0 {
		t.Errorf("after a new file: %d file records %v, %d events", len(fs), fs, len(events(recs)))
	}
	if off, ok := recs[0].Offset(); !ok || off != packCursor(6, 4) {
		t.Errorf("record offset %d, want the cursor before the file", off)
	}
	if _, f := unpackCursor(end2); f != 5 {
		t.Errorf("file cursor %d, want 5", f)
	}
	legacy, _ := parseAll(t, a, l.db("kompass"), 6)
	if len(events(legacy)) != 0 || len(metas(legacy, MetaFileHistory)) != 4 {
		t.Errorf("legacy cursor 6: %d events, %d file records; want 0, 4", len(events(legacy)), len(metas(legacy, MetaFileHistory)))
	}
}

// TestTitleWithoutMessage: a title (or cost) Crush writes into the session
// row after the last message reaches the archive from the cursor, as
// session facts and a session meta record, without events (#455).
func TestTitleWithoutMessage(t *testing.T) {
	l := layout{t.TempDir()}
	buildFixture(t, l.dir)
	a := l.adapter()
	_, end := parseAll(t, a, l.db("kompass"), 0)
	db := reopen(t, l.db("kompass"))
	must(t, db.SetSessionUsage("s1", "Kacheln offline cachen", 2000, 400, 0.05, t0+30))
	recs, end2 := parseAll(t, a, l.db("kompass"), end)
	if len(events(recs)) != 0 || end2 != end {
		t.Fatalf("%d events, cursor %d → %d", len(events(recs)), end, end2)
	}
	var title string
	for _, r := range recs {
		if r.Session.ID == "crush:s1" {
			title = r.Session.AITitle
		}
	}
	ms := metas(recs, MetaSession)
	if title != "Kacheln offline cachen" || len(ms) == 0 {
		t.Fatalf("title %q, %d session records", title, len(ms))
	}
	if u, ok := ParseSessionUsage(ms[len(ms)-1].Raw); !ok || u.Cost != 0.05 {
		t.Errorf("usage %+v", u)
	}
	// A session untouched since before the last message is not repeated.
	for _, r := range recs {
		if r.Session.ID == "crush:w1" {
			t.Errorf("session of another database: %+v", r.Session)
		}
	}
}
