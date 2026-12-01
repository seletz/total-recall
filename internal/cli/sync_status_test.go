package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/store"
)

// TestStatusAndDoctorSync: status shows the push targets with backlog
// and failures and the hosts that deliver; doctor turns failures,
// conflicts and a clock off into findings (exit 2). Without the live
// sync both stay as before.
func TestStatusAndDoctorSync(t *testing.T) {
	e := newTestEnv(t)
	e.mustRun(t, "ingest", "--all")
	plain := decode[StatusJSON](t, e.mustRun(t, "status", "--json"))
	if len(plain.Pushes) != 0 || len(plain.PoolHosts) != 0 || len(plain.SyncFindings) != 0 {
		t.Errorf("status without the live sync = %+v %+v %+v", plain.Pushes, plain.PoolHosts, plain.SyncFindings)
	}
	if r := e.run(t, "", "doctor"); strings.Contains(r.stdout+r.stderr, "live sync") {
		t.Errorf("doctor reports the live sync without one:\n%s%s", r.stdout, r.stderr)
	}

	st, err := store.Open(e.db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	skew := 3 * time.Minute
	if err := st.SavePushState(ctx, store.PushRecord{Target: "https://central.example:8787", ArchiveID: "x",
		LastPush: e.now.Add(-time.Hour), LastAttempt: e.now.Add(-time.Minute), Failures: 2, LastError: "central: connection refused"}); err != nil {
		t.Fatal(err)
	}
	if err := st.NoteDelivery(ctx, "host-b", e.now.Add(-time.Hour), &skew, store.ImportResult{Events: 4, Sessions: 1, Conflicts: 1}); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	out := decode[StatusJSON](t, e.mustRun(t, "status", "--json"))
	if len(out.Pushes) != 1 || out.Pushes[0].Failures != 2 || out.Pushes[0].Backlog.Events == 0 || string(out.Pushes[0].LastError) != "central: connection refused" {
		t.Errorf("pushes = %+v", out.Pushes)
	}
	if len(out.PoolHosts) != 1 || out.PoolHosts[0].Host != "host-b" || out.PoolHosts[0].Conflicts != 1 {
		t.Errorf("pool hosts = %+v", out.PoolHosts)
	}
	if len(out.SyncFindings) != 3 {
		t.Errorf("sync findings = %q", out.SyncFindings)
	}
	text := e.mustRun(t, "status")
	for _, want := range []string{"push", "https://central.example:8787", "2 failed attempts", "pool host", "host-b", "1 conflicts", "clock 3m0s"} {
		if !strings.Contains(text, want) {
			t.Errorf("status lacks %q:\n%s", want, text)
		}
	}
	r := e.run(t, "", "doctor")
	if r.code != 2 || !strings.Contains(r.stdout, "live sync:") || !strings.Contains(r.stdout, "clock off by 3m0s") {
		t.Errorf("doctor: exit %d\n%s\n%s", r.code, r.stdout, r.stderr)
	}
	rj := e.run(t, "", "doctor", "--json")
	reports := decode[[]DoctorReportJSON](t, rj.stdout)
	if rj.code != 2 || len(reports) == 0 || len(reports[0].SyncFindings) != 3 ||
		!strings.HasPrefix(reports[0].SyncFindings[0], "push to https://central.example:8787: 2 failed attempts") {
		t.Errorf("doctor --json: exit %d\n%s", rj.code, rj.stdout)
	}
}
