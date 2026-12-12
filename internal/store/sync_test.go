package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/blobref"
	"github.com/seletz/total-recall/internal/model"
)

// syncPNG is a synthetic "image" (any bytes; image/png is stored as is).
var syncPNG = []byte("\x89PNG synthetic image for the sync tests")

// fillHost writes a small synthetic host archive: two sessions with
// events, an image attachment, meta records with a JSON blob, a dir and a
// memory file with two versions and a deletion of another.
func fillHost(t *testing.T, s *Store, prefix string) {
	t.Helper()
	sess := []model.Session{
		{ID: "claude:" + prefix + "-s1", Harness: "claude", NativeID: prefix + "-s1", Name: "first", Cwd: "/work/" + prefix, GitBranch: "main"},
		{ID: "claude:" + prefix + "-s2", Harness: "claude", NativeID: prefix + "-s2", ParentID: "claude:" + prefix + "-s1", AgentName: "helper", Cwd: "/work/" + prefix},
	}
	img := model.Attachment{SHA256: blobref.Hash(syncPNG), MediaType: "image/png", Data: syncPNG}
	e1 := ev("claude:"+prefix+"-e1", sess[0].ID, "2026-10-01T08:00:00Z", model.ActorHuman, model.KindMessage, "user", "hello "+prefix)
	e1.InputKind = model.InputTyped
	e1.Attachments = []model.Attachment{img}
	e1.Raw = `{"img":"blob:sha256:` + img.SHA256 + `"}`
	e2 := ev("claude:"+prefix+"-e2", sess[0].ID, "2026-10-01T08:00:05Z", model.ActorAgent, model.KindMessage, "assistant", "hi")
	e2.Model, e2.TokensIn, e2.TokensOut, e2.TokensCacheRead = "model-x", 100, 20, 60
	e3 := ev("claude:"+prefix+"-e3", sess[1].ID, "2026-10-01T23:30:00Z", model.ActorAgent, model.KindToolUse, "assistant", "ls")
	e3.ToolName = "Bash"
	shape := []byte(`{"tools":["Bash"]}`)
	m1 := metaRecord("claude:"+prefix+"-m1", sess[0].ID, "api-request-shape", `{"shape":"blob:sha256:`+blobref.Hash(shape)+`"}`)
	m1.Attachments = []model.Attachment{{SHA256: blobref.Hash(shape), MediaType: "application/json", Data: shape}}
	m2 := metaRecord("claude:"+prefix+"-m2", sess[1].ID, "mode", `{"mode":"normal"}`)
	if _, err := s.WriteBatchOpts(ctx, SourceState{Path: "/src/a.jsonl", Harness: "claude", Size: 9, Offset: 9}, sess,
		[]model.Event{e1, e2, e3}, WriteOptions{Meta: []model.Meta{m1, m2}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutDir(ctx, DirInfo{Cwd: "/work/" + prefix, GitRoot: "/work/" + prefix, GitRemoteURL: "https://git.invalid/" + prefix, ResolvedAt: ts("2026-10-01T08:00:00Z")}); err != nil {
		t.Fatal(err)
	}
	for i, ch := range [][]MemoryChange{
		{{Path: "MEMORY.md", Size: 5, MTime: ts("2026-10-01T09:00:00Z"), Content: []byte("one " + prefix)},
			{Path: "old.md", Size: 3, MTime: ts("2026-10-01T09:00:00Z"), Content: []byte("old")}},
		{{Path: "MEMORY.md", Size: 7, MTime: ts("2026-10-02T09:00:00Z"), Content: []byte("two " + prefix)},
			{Path: "old.md", Deleted: true}},
	} {
		if _, err := s.WriteMemory(ctx, MemoryUpdate{Harness: "claude", Key: "-work-" + prefix, Cwd: "/work/" + prefix,
			Observed: ts(fmt.Sprintf("2026-10-0%dT10:00:00Z", i+1)), Changes: ch}); err != nil {
			t.Fatal(err)
		}
	}
}

// dump lists the content of an archive without local keys (seq, ids of
// sources, files and projects), sorted, to compare archives.
func dump(t *testing.T, s *Store) map[string][]string {
	t.Helper()
	qs := map[string]string{
		"sessions": "SELECT " + sessionCols + " FROM sessions",
		"events": `SELECT e.id, e.session_id, e.ts, e.ts_local, e.kind, e.role, e.actor, e.input_kind, e.text, e.tool_name, e.model, e.tokens_in, e.tokens_out,
			e.tokens_cache_read, e.tokens_cache_write, src.path, e.source_offset, hex(e.raw), e.raw_truncated FROM events e LEFT JOIN sources src ON src.id = e.source_id`,
		"meta":        `SELECT m.id, m.session_id, m.ts, m.type, src.path, m.source_offset, hex(m.raw) FROM session_meta m LEFT JOIN sources src ON src.id = m.source_id`,
		"event_blobs": "SELECT * FROM event_blobs",
		"meta_blobs":  "SELECT * FROM meta_blobs",
		"blobs":       "SELECT sha256, media_type, bytes, encoding, hex(data) FROM blobs",
		"dirs":        "SELECT * FROM dirs",
		"memory": `SELECT p.harness, p.root, p.key, p.cwd, f.path, f.sha256, f.size, f.mtime, v.ts, v.observed_at, v.sha256, v.bytes
			FROM memory_versions v JOIN memory_files f ON f.id = v.file_id JOIN memory_projects p ON p.id = f.project_id`,
		"memory_fts": "SELECT f.path, t.text FROM memory_fts t JOIN memory_files f ON f.id = t.rowid",
		"fts":        "SELECT e.id FROM events_fts JOIN events e ON e.seq = events_fts.rowid WHERE events_fts MATCH 'hello OR hi OR ls'",
	}
	out := map[string][]string{}
	for name, q := range qs {
		rows, err := s.db().QueryContext(ctx, q)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			out[name] = append(out[name], fmt.Sprintf("%v", vals))
		}
		_ = rows.Close()
		sort.Strings(out[name])
	}
	return out
}

// deliver exports everything new since st in batches of limit, plays
// have/need against dst and imports each batch as host; it returns the
// new state and the summed result.
func deliver(t *testing.T, src, dst *Store, host string, st SyncState, limit int) (SyncState, ImportResult) {
	t.Helper()
	var sum ImportResult
	for range 100 {
		cs, err := src.Export(ctx, st, limit)
		if err != nil {
			t.Fatal(err)
		}
		if cs.Done(st) {
			return st, sum
		}
		if cs.Empty() {
			st.Commit(cs)
			continue
		}
		need, err := dst.MissingBlobs(ctx, cs.BlobHashes())
		if err != nil {
			t.Fatal(err)
		}
		if err := src.FillBlobs(ctx, &cs, need); err != nil {
			t.Fatal(err)
		}
		// Over the wire as JSON.
		b, err := json.Marshal(cs)
		if err != nil {
			t.Fatal(err)
		}
		var got Changeset
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		res, err := dst.Import(ctx, host, got)
		if err != nil {
			t.Fatal(err)
		}
		sum.Add(res)
		st.Commit(cs)
	}
	t.Fatal("export does not end")
	return st, sum
}

// TestExportImportRoundTrip: a host archive delivered into an empty one,
// in one changeset or in batches, gives the same rows (ts_local in the
// receiver's zone, here the same), the blobs, the memory with its history
// and index, and the dirs; a second delivery sends nothing.
func TestExportImportRoundTrip(t *testing.T) {
	for _, limit := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("limit=%d", limit), func(t *testing.T) {
			host, _ := openTestStore(t)
			fillHost(t, host, "a")
			central, _ := openTestStore(t)
			st, res := deliver(t, host, central, "host-a", SyncState{}, limit)
			want := ImportResult{Sessions: 2, Events: 3, Meta: 2, Memory: 4, Blobs: 5,
				From: "2026-10-01T08:00:00.000Z", To: "2026-10-01T23:30:00.000Z"}
			if res != want {
				t.Errorf("result = %+v, want %+v", res, want)
			}
			a, b := dump(t, host), dump(t, central)
			for name := range a {
				if strings.Join(a[name], "\n") != strings.Join(b[name], "\n") {
					t.Errorf("%s differs:\nhost    %v\ncentral %v", name, a[name], b[name])
				}
			}
			cs, err := host.Export(ctx, st, limit)
			if err != nil || !cs.Empty() {
				t.Errorf("second export = %+v, %v", cs, err)
			}
		})
	}
}

// TestExportImportRoots: the same project with memory in two projects
// dirs of a host (one per account, #530) stays two projects on the
// receiver, each with its root and its own files.
func TestExportImportRoots(t *testing.T) {
	host, _ := openTestStore(t)
	for _, root := range []string{"/home/a/.claude/projects", "/home/a/.claude-accounts/zweit/projects"} {
		if _, err := host.WriteMemory(ctx, MemoryUpdate{Harness: "claude", Root: root, Key: "-work-a", Cwd: "/work/a", Observed: ts("2026-10-01T10:00:00Z"),
			Changes: []MemoryChange{{Path: "MEMORY.md", Size: 4, MTime: ts("2026-10-01T09:00:00Z"), Content: []byte(root)}}}); err != nil {
			t.Fatal(err)
		}
	}
	central, _ := openTestStore(t)
	deliver(t, host, central, "host-a", SyncState{}, 1)
	a, b := dump(t, host), dump(t, central)
	if len(a["memory"]) != 2 || strings.Join(a["memory"], "\n") != strings.Join(b["memory"], "\n") {
		t.Errorf("memory differs:\nhost    %v\ncentral %v", a["memory"], b["memory"])
	}
	if n := countRows(t, central, "SELECT count(*) FROM memory_projects WHERE host = 'host-a' AND key = '-work-a'"); n != 2 {
		t.Errorf("projects on the receiver = %d, want 2", n)
	}
}

// TestImportIdempotent: a changeset delivered twice (the acknowledgement
// got lost) changes nothing the second time.
func TestImportIdempotent(t *testing.T) {
	host, _ := openTestStore(t)
	fillHost(t, host, "a")
	central, _ := openTestStore(t)
	cs, err := host.Export(ctx, SyncState{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.FillBlobs(ctx, &cs, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := central.Import(ctx, "host-a", cs); err != nil {
		t.Fatal(err)
	}
	before := dump(t, central)
	res, err := central.Import(ctx, "host-a", cs)
	if err != nil {
		t.Fatal(err)
	}
	if res != (ImportResult{}) {
		t.Errorf("second import = %+v, want nothing", res)
	}
	after := dump(t, central)
	for name := range before {
		if strings.Join(before[name], "\n") != strings.Join(after[name], "\n") {
			t.Errorf("%s changed on the second import", name)
		}
	}
}

// TestExportIncremental: after a delivery only new rows travel, a session
// renamed without new events comes again, and blobs the receiver holds
// are not filled (have/need).
func TestExportIncremental(t *testing.T) {
	host, _ := openTestStore(t)
	fillHost(t, host, "a")
	central, _ := openTestStore(t)
	st, _ := deliver(t, host, central, "host-a", SyncState{}, 0)

	// A rename only.
	if err := host.WriteBatch(ctx, SourceState{}, []model.Session{{ID: "claude:a-s1", Harness: "claude", Name: "renamed"}}, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := host.Export(ctx, st, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs.Sessions) != 1 || cs.Sessions[0].Name != "renamed" || len(cs.Events) != 0 {
		t.Errorf("rename changeset = %+v", cs)
	}
	st, _ = deliver(t, host, central, "host-a", st, 0)
	if got, _ := central.Session(ctx, "claude:a-s1"); got.Name != "renamed" {
		t.Errorf("central name = %q", got.Name)
	}

	// A new event with the image the central archive already holds.
	e := ev("claude:a-e4", "claude:a-s1", "2026-10-03T08:00:00Z", model.ActorHuman, model.KindMessage, "user", "again")
	e.Attachments = []model.Attachment{{SHA256: blobref.Hash(syncPNG), MediaType: "image/png", Data: syncPNG}}
	if err := host.WriteBatch(ctx, SourceState{}, nil, []model.Event{e}); err != nil {
		t.Fatal(err)
	}
	cs, err = host.Export(ctx, st, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs.Events) != 1 || len(cs.Sessions) != 1 || len(cs.Blobs) != 1 {
		t.Fatalf("changeset = %d events, %d sessions, %d blobs", len(cs.Events), len(cs.Sessions), len(cs.Blobs))
	}
	need, err := central.MissingBlobs(ctx, cs.BlobHashes())
	if err != nil || len(need) != 0 {
		t.Errorf("need = %v, %v", need, err)
	}
	if err := host.FillBlobs(ctx, &cs, need); err != nil {
		t.Fatal(err)
	}
	if cs.Blobs[0].Filled {
		t.Error("a blob the receiver has was filled")
	}
	res, err := central.Import(ctx, "host-a", cs)
	if err != nil || res.Events != 1 || res.Blobs != 0 {
		t.Errorf("import = %+v, %v", res, err)
	}
	if n := countRows(t, central, "SELECT count(*) FROM event_blobs WHERE event_id = 'claude:a-e4'"); n != 1 {
		t.Errorf("links of the new event = %d", n)
	}
}

// TestImportRefuses: a changeset is refused as a whole, nothing written,
// when a blob does not match its hash, a referenced blob is neither held
// nor sent, the schema is newer or the host name is invalid.
func TestImportRefuses(t *testing.T) {
	host, _ := openTestStore(t)
	fillHost(t, host, "a")
	base, err := host.Export(ctx, SyncState{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := host.FillBlobs(ctx, &base, nil); err != nil {
		t.Fatal(err)
	}
	clone := func() Changeset {
		b, _ := json.Marshal(base)
		var cs Changeset
		_ = json.Unmarshal(b, &cs)
		return cs
	}
	for _, tc := range []struct {
		name   string
		host   string
		change func(*Changeset)
		want   string
		is     error
	}{
		{"tampered blob", "host-a", func(cs *Changeset) {
			for i := range cs.Blobs {
				if cs.Blobs[i].MediaType == "image/png" {
					cs.Blobs[i].Data = []byte("other bytes")
				}
			}
		}, "does not match", nil},
		{"blob not sent", "host-a", func(cs *Changeset) {
			for i := range cs.Blobs {
				cs.Blobs[i].Data, cs.Blobs[i].Filled = nil, false
			}
		}, "neither held nor sent", nil},
		{"newer schema", "host-a", func(cs *Changeset) { cs.Schema = LatestSchemaVersion() + 1 }, "", ErrChangesetTooNew},
		{"invalid host", "host a/b", func(*Changeset) {}, "invalid host", nil},
		{"empty host", "", func(*Changeset) {}, "invalid host", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			central, _ := openTestStore(t)
			cs := clone()
			tc.change(&cs)
			_, err := central.Import(ctx, tc.host, cs)
			switch {
			case err == nil:
				t.Fatal("import succeeded")
			case tc.is != nil && !errors.Is(err, tc.is):
				t.Errorf("err = %v, want %v", err, tc.is)
			case tc.want != "" && !strings.Contains(err.Error(), tc.want):
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			for _, table := range []string{"sessions", "events", "session_meta", "blobs", "memory_versions"} {
				if n := countRows(t, central, "SELECT count(*) FROM "+table); n != 0 {
					t.Errorf("%s has %d rows after a refused import", table, n)
				}
			}
		})
	}
}

// TestImportTwoHosts: rows of two hosts land side by side; an event ID
// without a native ID (path and offset) that both hosts produced for
// different sessions is kept for both, the second as "<id>@<host>", and
// stays so on a second delivery.
func TestImportTwoHosts(t *testing.T) {
	central, _ := openTestStore(t)
	var res ImportResult
	for _, h := range []string{"a", "b"} {
		host, _ := openTestStore(t)
		fillHost(t, host, h)
		synthetic := ev("claude:0123456789abcdef0123456789abcdef01234567:42", "claude:"+h+"-s1", "2026-10-01T08:00:01Z", model.ActorAgent, model.KindSystem, "system", "sys "+h)
		if err := host.WriteBatch(ctx, SourceState{}, nil, []model.Event{synthetic}); err != nil {
			t.Fatal(err)
		}
		_, r := deliver(t, host, central, "host-"+h, SyncState{}, 0)
		res.Add(r)
		_, r = deliver(t, host, central, "host-"+h, SyncState{}, 0) // again, lost acknowledgement
		res.Add(r)
	}
	if res.Events != 8 || res.Sessions != 4 || res.Renamed != 1 {
		t.Errorf("result = %+v", res)
	}
	for q, want := range map[string]int{
		"SELECT count(*) FROM events":   8,
		"SELECT count(*) FROM sessions": 4,
		"SELECT count(*) FROM events WHERE id = 'claude:0123456789abcdef0123456789abcdef01234567:42' AND session_id = 'claude:a-s1'":        1,
		"SELECT count(*) FROM events WHERE id = 'claude:0123456789abcdef0123456789abcdef01234567:42@host-b' AND session_id = 'claude:b-s1'": 1,
		"SELECT count(*) FROM memory_projects": 2,
		"SELECT count(*) FROM dirs":            2,
	} {
		if got := countRows(t, central, q); got != want {
			t.Errorf("%s = %d, want %d", q, got, want)
		}
	}
}

// TestImportLocalTime: ts_local is computed in the receiver's zone.
func TestImportLocalTime(t *testing.T) {
	host, _ := openTestStore(t)
	fillHost(t, host, "a")
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	central, _ := openTestStore(t, WithLocation(ny))
	deliver(t, host, central, "host-a", SyncState{}, 0)
	var local string
	if err := central.db().QueryRowContext(ctx, "SELECT ts_local FROM events WHERE id = 'claude:a-e1'").Scan(&local); err != nil {
		t.Fatal(err)
	}
	if local != "2026-10-01T04:00:00.000-04:00" {
		t.Errorf("ts_local = %s", local)
	}
}

func TestValidHost(t *testing.T) {
	for name, want := range map[string]bool{
		"host-a": true, "agent_01.pool": true, "": false, "a b": false, "a:b": false, "a/b": false,
		strings.Repeat("x", 63): true, strings.Repeat("x", 64): false, "höst": false, "-a": false, ".a": false,
	} {
		if got := ValidHost(name); got != want {
			t.Errorf("ValidHost(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestExportChangedRows: rows that change after their delivery (reindex
// --actors, --rewrite-raw) travel again and are updated in place, with
// their blob links; a second delivery changes nothing, and the central
// archive ends equal to the host.
func TestExportChangedRows(t *testing.T) {
	for _, limit := range []int{0, 1} {
		t.Run(fmt.Sprintf("limit=%d", limit), func(t *testing.T) {
			host, _ := openTestStore(t)
			fillHost(t, host, "a")
			central, _ := openTestStore(t)
			st, _ := deliver(t, host, central, "host-a", SyncState{}, limit)

			if _, err := host.SetEventActors(ctx, []ActorChange{
				{ID: "claude:a-e1", Actor: model.ActorAutomation},
				{ID: "claude:a-e2", Actor: model.ActorPeer},
			}); err != nil {
				t.Fatal(err)
			}
			m := metaRecord("claude:a-m2", "claude:a-s2", "mode", `{"mode":"plan"}`)
			if _, err := host.WriteBatchOpts(ctx, SourceState{}, nil, nil, WriteOptions{Meta: []model.Meta{m}, RewriteRaw: true}); err != nil {
				t.Fatal(err)
			}
			st, res := deliver(t, host, central, "host-a", st, limit)
			if res.Updated != 3 || res.Events != 0 || res.Meta != 0 {
				t.Errorf("result = %+v, want 3 updated", res)
			}
			a, b := dump(t, host), dump(t, central)
			for _, name := range []string{"events", "meta", "sessions"} {
				if strings.Join(a[name], "\n") != strings.Join(b[name], "\n") {
					t.Errorf("%s differs:\nhost    %v\ncentral %v", name, a[name], b[name])
				}
			}
			if _, res = deliver(t, host, central, "host-a", st, limit); res != (ImportResult{}) {
				t.Errorf("third delivery = %+v", res)
			}
		})
	}
}

// TestExportPassAcrossBatches: a change during a pass that runs over
// several changesets is not lost: it comes with the next pass.
func TestExportPassAcrossBatches(t *testing.T) {
	host, _ := openTestStore(t)
	fillHost(t, host, "a")
	central, _ := openTestStore(t)
	st, _ := deliver(t, host, central, "host-a", SyncState{}, 0)
	if _, err := host.SetEventActors(ctx, []ActorChange{{ID: "claude:a-e1", Actor: model.ActorAutomation}, {ID: "claude:a-e2", Actor: model.ActorPeer}}); err != nil {
		t.Fatal(err)
	}
	// First changeset of the pass, limit 1: one changed event.
	cs, err := host.Export(ctx, st, 1)
	if err != nil || len(cs.Events) != 1 || cs.Next.Pass == nil {
		t.Fatalf("first batch = %d events, pass %+v, %v", len(cs.Events), cs.Next.Pass, err)
	}
	if _, err := central.Import(ctx, "host-a", cs); err != nil {
		t.Fatal(err)
	}
	st.Commit(cs)
	// A change during the pass, to the event just delivered.
	if _, err := host.SetEventActors(ctx, []ActorChange{{ID: "claude:a-e1", Actor: model.ActorHuman}}); err != nil {
		t.Fatal(err)
	}
	deliver(t, host, central, "host-a", st, 1)
	a, b := dump(t, host), dump(t, central)
	if strings.Join(a["events"], "\n") != strings.Join(b["events"], "\n") {
		t.Errorf("events differ:\nhost    %v\ncentral %v", a["events"], b["events"])
	}
}

// TestExportNeedsRevision: an archive before the change counter cannot
// be exported.
func TestExportNeedsRevision(t *testing.T) {
	p := filepath.Join(t.TempDir(), "old.db")
	openAtVersion(t, p, RevisionVersion-1)
	s, err := OpenReadOnly(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	if _, err := s.Export(ctx, SyncState{}, 0); !errors.Is(err, ErrSyncNeedsRevision) {
		t.Errorf("err = %v", err)
	}
}

// fakeRedactor masks the word "hello" (the synthetic secret of fillHost)
// and "normal".
type fakeRedactor struct{}

func (fakeRedactor) Text(s string) string {
	return strings.NewReplacer("hello", "«redacted»", "normal", "«redacted»").Replace(s)
}
func (r fakeRedactor) JSON(line string) (string, error) {
	if !json.Valid([]byte(line)) {
		return "", errors.New("not JSON")
	}
	return r.Text(line), nil
}

// TestImportCentralRules: the central rules mask text and raw lines of
// events and meta records on top of the host's; binary blobs are left
// out on request, with their links, while JSON and text blobs stay.
func TestImportCentralRules(t *testing.T) {
	for _, tc := range []struct {
		name        string
		opts        ImportOptions
		redacted    int
		refused     int
		blobs, imgs int
	}{
		{"none", ImportOptions{}, 0, 0, 5, 1},
		{"redact", ImportOptions{Redact: fakeRedactor{}}, 2, 0, 5, 1},
		{"refuse binary", ImportOptions{RefuseBinary: true}, 0, 1, 4, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, _ := openTestStore(t)
			fillHost(t, host, "a")
			cs, err := host.Export(ctx, SyncState{}, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := host.FillBlobs(ctx, &cs, nil); err != nil {
				t.Fatal(err)
			}
			central, _ := openTestStore(t)
			res, err := central.ImportWith(ctx, "host-a", cs, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if res.Redacted != tc.redacted || res.BlobsRefused != tc.refused || res.Blobs != tc.blobs || res.Events != 3 {
				t.Errorf("result = %+v", res)
			}
			hello := countRows(t, central, "SELECT count(*) FROM events WHERE text LIKE '%hello%' OR raw_text(raw) LIKE '%hello%'")
			normal := countRows(t, central, "SELECT count(*) FROM session_meta WHERE raw_text(raw) LIKE '%normal%'")
			if masked := tc.opts.Redact != nil; masked != (hello == 0 && normal == 0) {
				t.Errorf("hello in %d events, normal in %d meta records", hello, normal)
			}
			if n := countRows(t, central, "SELECT count(*) FROM event_blobs"); n != tc.imgs {
				t.Errorf("image links = %d, want %d", n, tc.imgs)
			}
			if n := countRows(t, central, "SELECT count(*) FROM meta_blobs"); n != 1 {
				t.Errorf("JSON blob links = %d", n)
			}
			again, err := central.ImportWith(ctx, "host-a", cs, tc.opts)
			if err != nil || again.Events != 0 || again.Blobs != 0 {
				t.Errorf("second import = %+v, %v", again, err)
			}
		})
	}
}

func TestBinaryBlob(t *testing.T) {
	for mt, want := range map[string]bool{"image/png": true, "application/pdf": true, "application/octet-stream": true,
		"text/plain": false, "text/markdown": false, "application/json": false} {
		if BinaryBlob(mt) != want {
			t.Errorf("BinaryBlob(%s) = %v", mt, !want)
		}
	}
}
