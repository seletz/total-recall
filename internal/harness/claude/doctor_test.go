package claude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/seletz/total-recall/internal/harness"
)

// writeTree writes files (relative path -> content) below a new temp dir.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func drUserLine(uuid, version, content string) string {
	return fmt.Sprintf(`{"type":"user","uuid":%q,"timestamp":"2026-10-01T10:00:00Z","sessionId":"s","cwd":"/w","version":%q,"message":{"role":"user","content":%s}}`,
		uuid, version, content)
}

func drAssistantLine(uuid, version, content string) string {
	return fmt.Sprintf(`{"type":"assistant","uuid":%q,"timestamp":"2026-10-01T10:00:01Z","sessionId":"s","cwd":"/w","version":%q,"message":{"id":"m","model":"x","role":"assistant","content":%s}}`,
		uuid, version, content)
}

func TestCheckFormatClean(t *testing.T) {
	a := New("testdata/projects")
	r, err := a.CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("demo fixtures not clean: %+v", r)
	}
	if r.Harness != "claude" || r.Sources == 0 || r.Lines == 0 {
		t.Errorf("report = %+v", r)
	}
}

func TestCheckFormatFindsDrift(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"-w/s.jsonl": drUserLine("u1", "2.1.9", `"hi"`) + "\n" +
			drAssistantLine("u2", "2.1.10", `[{"type":"text","text":"a"},{"type":"hologram"},{"type":"thinking","thinking":"x"}]`) + "\n" +
			drUserLine("u3", "2.1.10", `[{"type":"tool_result","tool_use_id":"t","content":[{"type":"text","text":"ok"},{"type":"smell"}]},{"type":"image"}]`) + "\n" +
			`{"type":"brand-new","sessionId":"s"}` + "\n" +
			`{"type":"brand-new"}` + "\n" +
			`{"type":"attachment","sessionId":"s"}` + "\n" +
			`{"type":"user","uuid":"u4","sessionId":"s","message":{"role":"user","content":"no time, no cwd"}}` + "\n" +
			`{"type":"custom-title","customTitle":"t"}` + "\n" +
			"not json\n" +
			`{"type":"user","partial`, // trailing partial line: not counted
	})
	a := New(dir)
	r, err := a.CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Clean() {
		t.Fatal("drift not detected")
	}
	if got := r.UnknownRecordTypes["brand-new"].Count; got != 2 {
		t.Errorf("unknown record type count = %d, want 2", got)
	}
	if len(r.UnknownRecordTypes) != 1 {
		t.Errorf("unknown record types = %v", r.UnknownRecordTypes)
	}
	if ex := r.UnknownRecordTypes["brand-new"].Example; ex == "" {
		t.Errorf("no example location")
	}
	wantBlocks := map[string]int64{"assistant/hologram": 1, "tool_result/smell": 1}
	gotBlocks := map[string]int64{}
	for k, v := range r.UnknownBlockTypes {
		gotBlocks[k] = v.Count
	}
	if !reflect.DeepEqual(gotBlocks, wantBlocks) {
		t.Errorf("unknown blocks = %v, want %v", gotBlocks, wantBlocks)
	}
	wantMissing := map[string]map[string]int64{
		"user":         {"timestamp": 1, "cwd": 1},
		"custom-title": {"sessionId": 1},
	}
	gotMissing := map[string]map[string]int64{}
	for typ, fields := range r.MissingFields {
		gotMissing[typ] = map[string]int64{}
		for f, v := range fields {
			gotMissing[typ][f] = v.Count
		}
	}
	if !reflect.DeepEqual(gotMissing, wantMissing) {
		t.Errorf("missing fields = %v, want %v", gotMissing, wantMissing)
	}
	if r.Malformed.Count != 1 {
		t.Errorf("malformed = %d, want 1", r.Malformed.Count)
	}
	if r.Lines != 9 {
		t.Errorf("lines = %d, want 9 (partial line excluded)", r.Lines)
	}
	wantVersions := []harness.VersionCount{{Version: "2.1.10", Count: 2}, {Version: "2.1.9", Count: 1}}
	if !reflect.DeepEqual(r.Versions, wantVersions) {
		t.Errorf("versions = %v, want %v", r.Versions, wantVersions)
	}
}

func TestCheckFormatHonoursSkipRecordTypes(t *testing.T) {
	dir := writeTree(t, map[string]string{"-w/s.jsonl": `{"type":"brand-new","sessionId":"s"}` + "\n"})
	r, err := New(dir, WithSkipRecordTypes("brand-new")).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("configured skip type reported: %+v", r.UnknownRecordTypes)
	}
}

func TestCheckFormatCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New("testdata/projects").CheckFormat(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

// TestKnownBlockTypesMatchParser keeps the exported lists and the parser in
// sync: handled block types produce events, ignored ones do not.
func TestKnownBlockTypesMatchParser(t *testing.T) {
	a := New("")
	block := func(typ string) string {
		switch typ {
		case "tool_use":
			return `{"type":"tool_use","id":"t","name":"Bash","input":{"command":"ls"}}`
		case "tool_result":
			return `{"type":"tool_result","tool_use_id":"t","content":"ok"}`
		}
		return fmt.Sprintf(`{"type":%q,"text":"x"}`, typ)
	}
	for _, tc := range []struct {
		record  string
		handled []string
		ignored []string
		line    func(string) string
	}{
		{"user", HandledUserBlockTypes(), IgnoredUserBlockTypes(), func(b string) string { return drUserLine("u", "1", "["+b+"]") }},
		{"assistant", HandledAssistantBlockTypes(), IgnoredAssistantBlockTypes(), func(b string) string { return drAssistantLine("u", "1", "["+b+"]") }},
	} {
		for _, typ := range tc.handled {
			if evs := parseLine(t, a, tc.line(block(typ))); len(evs) != 1 {
				t.Errorf("%s block %q is listed as handled but produced %d events", tc.record, typ, len(evs))
			}
		}
		for _, typ := range tc.ignored {
			if evs := parseLine(t, a, tc.line(block(typ))); len(evs) != 0 {
				t.Errorf("%s block %q is listed as ignored but produced %d events", tc.record, typ, len(evs))
			}
		}
	}
	for _, typ := range IngestedRecordTypes() {
		if !ingested[typ] {
			t.Errorf("ingested type %q not used by the parser", typ)
		}
	}
	for _, typ := range SkippedRecordTypes() {
		if ingested[typ] {
			t.Errorf("type %q is both ingested and skipped", typ)
		}
	}
	for _, typ := range MetaRecordTypes() {
		if ingested[typ] || skipped[typ] {
			t.Errorf("type %q is a meta type and in another list", typ)
		}
	}
}

// TestCheckFormatKnowsMetaTypes: the types kept as meta records are known
// to the format check, and a skipped attachment subtype is not drift.
func TestCheckFormatKnowsMetaTypes(t *testing.T) {
	var lines string
	for _, typ := range MetaRecordTypes() {
		lines += `{"type":"` + typ + `","sessionId":"s"}` + "\n"
	}
	for _, sub := range SkippedAttachmentTypes() {
		lines += `{"type":"attachment","sessionId":"s","attachment":{"type":"` + sub + `"}}` + "\n"
	}
	dir := writeTree(t, map[string]string{"-w/s.jsonl": lines})
	r, err := New(dir).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("meta types reported as drift: %+v", r)
	}
}

// TestCheckFormatSessionOwner: Claude Code 2.1.317 writes session-owner
// records (account and organization, no timestamp) several times per
// session. They are known meta records and must not count as drift.
func TestCheckFormatSessionOwner(t *testing.T) {
	owner := `{"type":"session-owner","accountUuid":"acc00000-0000-4000-8000-000000000001","organizationUuid":"org00000-0000-4000-8000-000000000001","sessionId":"s"}`
	dir := writeTree(t, map[string]string{
		"-w/s.jsonl": owner + "\n" + drUserLine("u1", "2.1.317", `"hi"`) + "\n" + owner + "\n",
	})
	r, err := New(dir).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("session-owner reported as drift: %+v", r)
	}
	if r.Lines != 3 {
		t.Errorf("lines = %d, want 3", r.Lines)
	}
}

// TestCheckFormatContinuedIn: Claude Code 2.1.318 writes a continued-in
// record (the session this one was continued in) once at the end of a
// transcript. It is a known meta record and must not count as drift.
func TestCheckFormatContinuedIn(t *testing.T) {
	cont := `{"type":"continued-in","timestamp":"2026-11-04T07:00:00.000Z","sessionId":"s","continuedInSessionId":"bbbbbbbb-0000-4000-8000-000000000002"}`
	dir := writeTree(t, map[string]string{
		"-w/s.jsonl": drUserLine("u1", "2.1.318", `"hi"`) + "\n" + cont + "\n",
	})
	r, err := New(dir).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("continued-in reported as drift: %+v", r)
	}
	if r.Lines != 2 {
		t.Errorf("lines = %d, want 2", r.Lines)
	}
}

// TestCheckFormatHistorySuppression: Claude Code writes a
// history-suppression record (a cause and the account it was vetoed
// against, with a ts field instead of timestamp) in rare cases. It is a
// known meta record and must not count as drift.
func TestCheckFormatHistorySuppression(t *testing.T) {
	hs := `{"type":"history-suppression","sessionId":"s","cause":"chokepoint_veto","vetoedAgainstAccountUuid":"bbbbbbbb-0000-4000-8000-000000000002","ts":"2026-11-05T07:00:00.000Z"}`
	dir := writeTree(t, map[string]string{
		"-w/s.jsonl": drUserLine("u1", "2.1.318", `"hi"`) + "\n" + hs + "\n",
	})
	r, err := New(dir).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("history-suppression reported as drift: %+v", r)
	}
	if r.Lines != 2 {
		t.Errorf("lines = %d, want 2", r.Lines)
	}
}

// TestCheckFormatArtifactRecords: Claude Code writes three record types
// for artifacts (#229). doctor must not report any of them as unknown.
// The fixtures are synthetic.
func TestCheckFormatArtifactRecords(t *testing.T) {
	tests := []struct {
		name string
		line string
		keep bool // kept as a meta record (metaTypes), else skipped
	}{
		{"autoreact ledger", `{"type":"artifact-autoreact-ledger","v":1,"sessionId":"s","artifacts":{"a1":{"savedAt":1,"threads":[]}}}`, true},
		{"comment monitor", `{"type":"artifact-comment-monitor","v":1,"sessionId":"s","artifacts":{"a1":{"state":"armed","holderPid":1}}}`, false},
		{"frame link", `{"type":"frame-link","sessionId":"s","frameUrl":"https://example.invalid/artifact/x","title":"t","artifactCount":1,"timestamp":"2026-01-01T00:00:00.000Z"}`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			typ := strings.Split(strings.Split(tt.line, `"type":"`)[1], `"`)[0]
			if got := slices.Contains(MetaRecordTypes(), typ); got != tt.keep {
				t.Errorf("%s in metaTypes = %v, want %v", typ, got, tt.keep)
			}
			if got := slices.Contains(SkippedRecordTypes(), typ); got == tt.keep {
				t.Errorf("%s in skippedTypes = %v, want %v", typ, got, !tt.keep)
			}
			dir := writeTree(t, map[string]string{"-w/s.jsonl": tt.line + "\n"})
			r, err := New(dir).CheckFormat(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !r.Clean() {
				t.Errorf("%s reported as drift: %+v", typ, r)
			}
		})
	}
}

// TestCheckFormatWorkflowJournalLaunched: the workflow journal also holds
// a launched marker (#247). It is known to doctor and skipped on purpose.
// The fixture is synthetic.
func TestCheckFormatWorkflowJournalLaunched(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"launched marker", `{"type":"launched"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !slices.Contains(SkippedRecordTypes(), "launched") {
				t.Error("launched is not in skippedTypes")
			}
			dir := writeTree(t, map[string]string{"-w/s.jsonl": tt.line + "\n"})
			r, err := New(dir).CheckFormat(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !r.Clean() {
				t.Errorf("launched reported as drift: %+v", r)
			}
		})
	}
}

// TestCheckFormatForkContextRef: a forked subagent transcript starts with a
// fork-context-ref record (#292). It is known to doctor and kept as a meta
// record. The fixture is synthetic.
func TestCheckFormatForkContextRef(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"fork context ref", `{"type":"fork-context-ref","agentId":"agent-0001","parentSessionId":"00000000-0000-4000-8000-000000000001","parentLastUuid":"00000000-0000-4000-8000-000000000002","contextLength":123}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !slices.Contains(MetaRecordTypes(), "fork-context-ref") {
				t.Error("fork-context-ref is not in metaTypes")
			}
			dir := writeTree(t, map[string]string{"-w/s/subagents/agent-0001.jsonl": tt.line + "\n"})
			r, err := New(dir).CheckFormat(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !r.Clean() {
				t.Errorf("fork-context-ref reported as drift: %+v", r)
			}
		})
	}
}

// TestCheckFormatIsolationLatch: Claude Code 2.1.325 writes isolation-latch
// records with no timestamp and no text (#301). They are known to doctor and
// kept as meta records, for both observed sides. The fixtures are synthetic.
func TestCheckFormatIsolationLatch(t *testing.T) {
	tests := []struct {
		name string
		line string
	}{
		{"connectors", `{"type":"isolation-latch","side":"connectors","sessionId":"00000000-0000-4000-8000-000000000001"}`},
		{"web", `{"type":"isolation-latch","side":"web","sessionId":"00000000-0000-4000-8000-000000000001"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !slices.Contains(MetaRecordTypes(), "isolation-latch") {
				t.Error("isolation-latch is not in metaTypes")
			}
			dir := writeTree(t, map[string]string{"-w/s/abc.jsonl": tt.line + "\n"})
			r, err := New(dir).CheckFormat(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !r.Clean() {
				t.Errorf("isolation-latch reported as drift: %+v", r)
			}
		})
	}
}

// TestCheckFormatDataFlowAndDerivedFrom: Claude Code 2.1.33x writes
// data-flow-records (with and without snapshot), data-flow-incomplete and
// derived-from records (#353), 2.1.332 agent-setting (#424). They have no timestamp and no text. They are
// known to doctor and kept as meta records. The fixtures are synthetic.
func TestCheckFormatDataFlowAndDerivedFrom(t *testing.T) {
	const sid = "00000000-0000-4000-8000-000000000001"
	tests := []struct {
		name     string
		metaType string
		line     string
	}{
		{"data-flow-records with records", "data-flow-records", `{"type":"data-flow-records","v":1,"sessionId":"` + sid + `","records":[{"tool_name":"Read","event_id":"00000000-0000-4000-8000-000000000002"}]}`},
		{"data-flow-records snapshot", "data-flow-records", `{"type":"data-flow-records","v":1,"sessionId":"` + sid + `","records":[],"snapshot":true}`},
		{"data-flow-incomplete", "data-flow-incomplete", `{"type":"data-flow-incomplete","v":1,"sessionId":"` + sid + `"}`},
		{"derived-from", "derived-from", `{"type":"derived-from","v":1,"sessionId":"` + sid + `","sessions":[{"type":"session","id":"00000000-0000-4000-8000-000000000003","via":"fork"}]}`},
		{"agent-setting", "agent-setting", `{"type":"agent-setting","agentSetting":"claude","sessionId":"` + sid + `"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !slices.Contains(MetaRecordTypes(), tt.metaType) {
				t.Errorf("%s is not in metaTypes", tt.metaType)
			}
			dir := writeTree(t, map[string]string{"-w/s/abc.jsonl": tt.line + "\n"})
			r, err := New(dir).CheckFormat(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if !r.Clean() {
				t.Errorf("%s reported as drift: %+v", tt.metaType, r)
			}
		})
	}
}

// TestCheckFormatHookProgress: Claude Code 2.1.34 to 2.1.63 wrote a
// progress record for each hook run (data.type hook_progress), seen in the
// subagent transcripts of old Cowork sessions. It is a known meta record
// and must not count as drift, in a session and in a subagent. The
// fixture is synthetic.
func TestCheckFormatHookProgress(t *testing.T) {
	if !slices.Contains(MetaRecordTypes(), "progress") {
		t.Errorf("progress not in metaTypes")
	}
	pr := `{"parentUuid":"u1","isSidechain":true,"userType":"external","cwd":"/w","sessionId":"s","version":"2.1.34","gitBranch":"main","agentId":"a1","slug":"x","type":"progress","data":{"type":"hook_progress","hookEvent":"PostToolUse","hookName":"PostToolUse:Read","command":"true"},"parentToolUseID":"t1","toolUseID":"t1","timestamp":"2026-01-01T10:00:02Z","uuid":"p1"}`
	dir := writeTree(t, map[string]string{
		"-w/s.jsonl":                    drUserLine("u1", "2.1.34", `"hi"`) + "\n" + pr + "\n",
		"-w/s/subagents/agent-a1.jsonl": drUserLine("u2", "2.1.34", `"go"`) + "\n" + pr + "\n",
	})
	r, err := New(dir).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("progress reported as drift: %+v", r.UnknownRecordTypes)
	}
	if r.Sources != 2 || r.Lines != 4 {
		t.Errorf("sources, lines = %d, %d, want 2, 4", r.Sources, r.Lines)
	}
}

// TestCheckFormatAPIRequestRoute: Claude Code 2.1.337 and later write an
// api-request-route record per API request: session, provider and the kind
// of credential, no timestamp, no text. It is a known meta record and must
// not count as drift. The fixture is synthetic.
func TestCheckFormatAPIRequestRoute(t *testing.T) {
	if !slices.Contains(MetaRecordTypes(), "api-request-route") {
		t.Errorf("api-request-route not in metaTypes")
	}
	rr := `{"type":"api-request-route","sessionId":"s","provider":"anthropic","credential":"login"}`
	dir := writeTree(t, map[string]string{
		"-w/s.jsonl": drUserLine("u1", "2.1.346", `"hi"`) + "\n" + rr + "\n" + rr + "\n",
	})
	r, err := New(dir).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("api-request-route reported as drift: %+v", r.UnknownRecordTypes)
	}
	if r.Sources != 1 || r.Lines != 3 {
		t.Errorf("sources, lines = %d, %d, want 1, 3", r.Sources, r.Lines)
	}
}

// TestCheckFormatRelocated: Claude Code 2.1.345 writes relocated records
// (session and an absolute path, no timestamp). They are known meta records
// and must not count as drift. The fixture is synthetic.
func TestCheckFormatRelocated(t *testing.T) {
	if !slices.Contains(MetaRecordTypes(), "relocated") {
		t.Errorf("relocated not in metaTypes")
	}
	rr := `{"type":"relocated","sessionId":"s","relocatedCwd":"/example/moved/here"}`
	dir := writeTree(t, map[string]string{
		"-w/s.jsonl": drUserLine("u1", "2.1.345", `"hi"`) + "\n" + rr + "\n" + rr + "\n",
	})
	r, err := New(dir).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("relocated reported as drift: %+v", r.UnknownRecordTypes)
	}
	if r.Sources != 1 || r.Lines != 3 {
		t.Errorf("sources, lines = %d, %d, want 1, 3", r.Sources, r.Lines)
	}
}

// TestCheckFormatCallStarted: Claude Code writes a call-started record per
// tool call, with the tool input. It is a known meta record: not drift, and
// kept even without a tool_use block (a call started and never written to
// the message), with no event. The fixture is synthetic.
func TestCheckFormatCallStarted(t *testing.T) {
	if !slices.Contains(MetaRecordTypes(), "call-started") {
		t.Errorf("call-started not in metaTypes")
	}
	cs := `{"type":"call-started","timestamp":"2026-10-02T10:00:01.000Z","sessionId":"` + sid + `","promptUuid":"p1","lastRowUuid":"u1","toolUseId":"toolu_synthetic","name":"Bash","input":{"command":"echo synthetic"}}`
	dir := writeTree(t, map[string]string{
		"-w/s.jsonl": drUserLine("u1", "2.1.346", `"hi"`) + "\n" + cs + "\n",
	})
	r, err := New(dir).CheckFormat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !r.Clean() {
		t.Errorf("call-started reported as drift: %+v", r.UnknownRecordTypes)
	}

	recs, _ := parseFile(t, New(""), writeFile(t, "p/"+sid+".jsonl", cs+"\n"), 0)
	if len(recs) != 1 || len(recs[0].Events) != 0 || len(recs[0].Meta) != 1 {
		t.Fatalf("records = %+v", recs)
	}
	if m := recs[0].Meta[0]; m.Type != "call-started" || m.Raw != cs {
		t.Errorf("meta = %+v", m)
	}
}
