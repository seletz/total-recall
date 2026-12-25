package demo

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/gitinfo"
	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/harness/claudeai"
	"github.com/seletz/total-recall/internal/harness/cowork"
	"github.com/seletz/total-recall/internal/harness/crush"
	"github.com/seletz/total-recall/internal/harness/opencode"
	"github.com/seletz/total-recall/internal/harness/vibe"
	"github.com/seletz/total-recall/internal/ingest"
	"github.com/seletz/total-recall/internal/store"
)

// PoolHosts are the hosts of the demo pool: host-a is the notebook of the
// fictional developer, host-b an agent box that runs the generated
// sessions of the kompass worktree and of wetterwarte. kompass is worked
// on from both. The written-out conversations (see Query) stay on host-a:
// a coordinator there hands prompts to workers in the worktree, and a
// prompt is only recognised as a peer's when both sessions are in the same
// archive.
var PoolHosts = []string{"host-a", "host-b"}

// CentralHost is the host name of the demo pool's central archive; it
// ingests nothing itself.
const CentralHost = "central"

// CentralURL is the receiver the demo hosts push to (in process; the
// name only appears in their push state).
const CentralURL = "https://central.example:8787"

// Pool is a built demo pool.
type Pool struct {
	// All is the archive of every transcript of the pool on one machine:
	// the reference the hosts add up to.
	All string
	// Central is the central archive of the live sync: the archives of
	// the hosts delivered to it with push and receive (in process, the
	// whole protocol without a network), with the reclassification across
	// hosts. Its numbers are those of All; its own host is CentralHost.
	Central string
	// Hosts are the archives of the hosts, in the order of PoolHosts.
	Hosts []PoolArchive
}

// PoolArchive is the archive of one host of the pool.
type PoolArchive struct {
	Host, Path string
	Summary
}

// PoolAt is the demo pool BuildPool built into dir before (`go run
// ./tools/demo -pool DIR`), for readers that do not need its summaries:
// the paths of All, Central and the hosts, each of which must exist. The
// summaries of the hosts are zero.
func PoolAt(dir string) (Pool, error) {
	p := Pool{All: filepath.Join(dir, "all.db"), Central: filepath.Join(dir, "central.db")}
	for _, h := range PoolHosts {
		p.Hosts = append(p.Hosts, PoolArchive{Host: h, Path: filepath.Join(dir, h+".db")})
	}
	paths := []string{p.All, p.Central}
	for _, h := range p.Hosts {
		paths = append(paths, h.Path)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err != nil {
			return p, fmt.Errorf("demo: pool %s: %w", dir, err)
		}
	}
	return p, nil
}

// PoolArchiveID is the fixed archive ID of the pool archive name (a host
// of PoolHosts, or "all").
func PoolArchiveID(name string) string {
	switch name {
	case "host-a":
		return "de00000000000000000000000000b00a"
	case "host-b":
		return "de00000000000000000000000000b00b"
	case CentralHost:
		return "de00000000000000000000000000b0cc"
	}
	return "de00000000000000000000000000b0ff"
}

// hostOf returns the host of the pool s ran on (see PoolHosts).
func hostOf(s session) string {
	if s.num > 0 && (s.cwd == kompassWorktree.cwd || s.cwd == wetterwarte.cwd) {
		return "host-b"
	}
	return "host-a"
}

// BuildPool writes the demo pool to dir: one archive per host
// (dir/<host>.db), the reference archive dir/all.db and the central
// archive dir/central.db the hosts deliver to (see Pool.Central),
// replacing existing ones. The pool holds the sessions of the demo archive, split by
// hostOf (see PoolHosts), with models and tokens on every agent record (see ModelLarge);
// the project memory and the file history are left out. A session is
// continued only on its own host, so a continuation to the other host is
// dropped there. The build is deterministic.
func BuildPool(ctx context.Context, dir string) (Pool, error) {
	p := Pool{All: filepath.Join(dir, "all.db"), Central: filepath.Join(dir, "central.db")}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return p, fmt.Errorf("demo: %w", err)
	}
	tmp, err := os.MkdirTemp("", "total-recall-pool-")
	if err != nil {
		return p, fmt.Errorf("demo: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	sessions := plan()
	host := map[string]string{}
	for _, s := range sessions {
		host[s.id] = hostOf(s)
	}
	write := func(name string, keep func(session) bool) (string, error) {
		projects := filepath.Join(tmp, name, "projects")
		for _, s := range sessions {
			if !keep(s) {
				continue
			}
			if name != "all" && s.continuedIn != "" && host[s.continuedIn] != name {
				s.continuedIn = ""
			}
			if err := writeSession(projects, s, style{usage: true}); err != nil {
				return "", err
			}
		}
		return projects, nil
	}
	projects, err := write("all", func(session) bool { return true })
	if err != nil {
		return p, err
	}
	// The Crush sessions ran on host-b, the agent box.
	crushAll, err := writeCrush(filepath.Join(tmp, "all"))
	if err != nil {
		return p, err
	}
	// The OpenCode sessions ran on host-a, the notebook.
	openCodeAll, err := writeOpenCode(filepath.Join(tmp, "all"))
	if err != nil {
		return p, err
	}
	// So did the Cowork sessions of Claude Desktop and the import of the
	// claude.ai export.
	coworkAll, err := writeCowork(filepath.Join(tmp, "all"))
	if err != nil {
		return p, err
	}
	aiAll, err := writeClaudeAI(filepath.Join(tmp, "all"))
	if err != nil {
		return p, err
	}
	// And the Vibe sessions.
	vibeAll, err := writeVibe(filepath.Join(tmp, "all"))
	if err != nil {
		return p, err
	}
	if _, err := ingestPool(ctx, p.All, "", PoolArchiveID("all"), projects, crushAll, openCodeAll, coworkAll, aiAll, vibeAll, filepath.Join(tmp, "locks-all")); err != nil {
		return p, err
	}
	for _, h := range PoolHosts {
		projects, err := write(h, func(s session) bool { return host[s.id] == h })
		if err != nil {
			return p, err
		}
		crushData := ""
		if h == "host-b" {
			if crushData, err = writeCrush(filepath.Join(tmp, h)); err != nil {
				return p, err
			}
		}
		openCodeDB, coworkDir, aiExport, vibeHome := "", "", "", ""
		if h == "host-a" {
			if openCodeDB, err = writeOpenCode(filepath.Join(tmp, h)); err != nil {
				return p, err
			}
			if coworkDir, err = writeCowork(filepath.Join(tmp, h)); err != nil {
				return p, err
			}
			if aiExport, err = writeClaudeAI(filepath.Join(tmp, h)); err != nil {
				return p, err
			}
			if vibeHome, err = writeVibe(filepath.Join(tmp, h)); err != nil {
				return p, err
			}
		}
		a := PoolArchive{Host: h, Path: filepath.Join(dir, h+".db")}
		if a.Summary, err = ingestPool(ctx, a.Path, h, PoolArchiveID(h), projects, crushData, openCodeDB, coworkDir, aiExport, vibeHome, filepath.Join(tmp, "locks-"+h)); err != nil {
			return p, err
		}
		p.Hosts = append(p.Hosts, a)
	}
	if err := buildCentral(ctx, p); err != nil {
		return p, err
	}
	return p, nil
}

// buildCentral writes the central archive of the pool: every host pushes
// its archive to a receiver in this process, which imports it and
// reclassifies across hosts after each changeset, as `receive` does.
// The receiver's clock and the senders' are Now, so the archive is
// deterministic.
func buildCentral(ctx context.Context, p Pool) error {
	for _, f := range []string{p.Central, p.Central + "-wal", p.Central + "-shm"} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("demo: %w", err)
		}
	}
	now := func() time.Time { return Now }
	cs, err := store.Open(p.Central, store.WithClock(now), store.WithHost(CentralHost))
	if err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	closed := false
	defer func() {
		if !closed {
			_ = cs.Close()
		}
	}()
	deps := ingest.Deps{Store: cs, Adapters: []harness.Adapter{claude.New("")}}
	hosts := central.Hosts{}
	for _, h := range PoolHosts {
		hosts[central.HashToken("demo-token-"+h)] = h
	}
	srv := &central.Server{Store: cs, Hosts: func() central.Hosts { return hosts }, Now: now,
		AfterImport: func(ctx context.Context, _ string, res store.ImportResult) (int, error) {
			from, _ := time.Parse(time.RFC3339Nano, res.From)
			to, _ := time.Parse(time.RFC3339Nano, res.To)
			return ingest.MarkDispatched(ctx, deps, from, to)
		}}
	for _, a := range p.Hosts {
		hs, err := store.Open(a.Path, store.WithClock(now))
		if err != nil {
			return fmt.Errorf("demo: %w", err)
		}
		c := central.InProcess(srv, CentralURL, "demo-token-"+a.Host)
		c.Now = now
		// The host keeps its position in its archive (push_state), as
		// `push` does; the Pool page of the TUI shows it.
		st := central.State{Target: CentralURL, ArchiveID: PoolArchiveID(a.Host), LastAttempt: Now}
		save := func(s central.State) error { return hs.SavePushState(ctx, s) }
		_, err = central.Push(ctx, hs, c, &st, central.PushOptions{Save: save})
		if err == nil {
			st.LastPush = Now
			err = save(st)
		}
		_ = hs.Close()
		if err != nil {
			return fmt.Errorf("demo: push %s: %w", a.Host, err)
		}
	}
	closed = true
	if err := cs.Close(); err != nil {
		return fmt.Errorf("demo: %w", err)
	}
	// The fixed archive id and a vacuum, as for the other archives.
	_, err = relocate(ctx, p.Central, PoolArchiveID(CentralHost))
	return err
}

// ingestPool ingests the transcripts below projects into a new archive at
// path the way Build does, without the project memory and the file
// history, as the archive id of host ("": none); with crushData also the
// Crush databases written by writeCrush there, with openCodeDB the OpenCode
// database written by writeOpenCode, with coworkDir the Cowork sessions
// written by writeCowork, with aiExport the claude.ai export written by
// writeClaudeAI, with vibeHome the Vibe sessions written by writeVibe.
func ingestPool(ctx context.Context, path, host, id, projects, crushData, openCodeDB, coworkDir, aiExport, vibeHome, locks string) (Summary, error) {
	for _, f := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			return Summary{}, fmt.Errorf("demo: %w", err)
		}
	}
	st, err := store.Open(path, store.WithClock(func() time.Time { return Now }), store.WithHost(host))
	if err != nil {
		return Summary{}, fmt.Errorf("demo: %w", err)
	}
	defer func() { _ = st.Close() }()
	git := Git()
	deps := ingest.Deps{
		Store:      st,
		Adapters:   []harness.Adapter{claude.New(projects)},
		StoreRaw:   true,
		StoreBlobs: true,
		ResolveGit: true,
		GitResolve: func(_ context.Context, cwd string) (gitinfo.Info, error) {
			if info, ok := git[cwd]; ok {
				return info, nil
			}
			return gitinfo.Info{}, gitinfo.ErrNotRepo
		},
		LockDir: locks,
	}
	moves := [][2]string{{projects, Projects}}
	if coworkDir != "" {
		deps.Adapters = append(deps.Adapters, cowork.New(coworkDir))
		moves = append(moves, [2]string{coworkDir, CoworkDir})
	}
	if aiExport != "" {
		deps.Adapters = append(deps.Adapters, claudeai.New([]string{aiExport}, claudeai.WithProjectFolders(claudeAIFolders())))
		moves = append(moves, [2]string{aiExport, ClaudeAIExport})
	}
	if vibeHome != "" {
		deps.Adapters = append(deps.Adapters, vibe.New([]string{vibeHome}, vibe.WithClock(func() time.Time { return Now })))
		moves = append(moves, [2]string{vibeHome, VibeHome})
	}
	if crushData != "" {
		deps.Adapters = append(deps.Adapters, crush.New(crushData, crush.WithClock(func() time.Time { return Now }), crush.WithFileHistory(true)))
		moves = append(moves, [2]string{filepath.Join(filepath.Dir(crushData), "crush"), Home + "/src"})
	}
	if openCodeDB != "" {
		deps.Adapters = append(deps.Adapters, opencode.New(openCodeDB, opencode.WithClock(func() time.Time { return Now })))
		moves = append(moves, openCodeMove(openCodeDB))
	}
	sum, err := ingest.All(ctx, deps)
	if err != nil {
		return Summary{}, fmt.Errorf("demo: ingest: %w", err)
	}
	if len(sum.Errors) > 0 {
		return Summary{}, fmt.Errorf("demo: ingest %s: %w", sum.Errors[0].Path, sum.Errors[0].Err)
	}
	if err := st.Close(); err != nil {
		return Summary{}, fmt.Errorf("demo: %w", err)
	}
	return relocate(ctx, path, id, moves...)
}
