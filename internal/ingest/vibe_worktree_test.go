package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/gitinfo"
	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/harness/vibe"
	"github.com/seletz/total-recall/internal/store"
	tf "github.com/seletz/total-recall/internal/testfixture"
	"github.com/seletz/total-recall/internal/testfixture/vibestore"
)

func vibeWorktree(repo string) string {
	sum := sha256.Sum256([]byte(repo + "/.git"))
	return "/home/mara/.vibe/worktrees/" + filepath.Base(repo) + "-" + hex.EncodeToString(sum[:])[:12] + "/quiet-otter"
}

const vibeID = "0c0a5500-0000-4000-8000-00000000c001"

// vibeSession writes a Vibe session that ran in cwd and ingests it.
func vibeSession(t *testing.T, e *env, cwd, repositoryRoot string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := vibestore.New(filepath.Join(home, "logs", "session"), vibestore.Session{ID: vibeID, Kind: "root", Cwd: cwd, RepositoryRoot: repositoryRoot})
	s.Turn("Kalibriere den Regensensor.", "Erledigt.")
	s.Publish(t)
	e.deps.Adapters = []harness.Adapter{claude.New(e.projects),
		vibe.New([]string{home}, vibe.WithClock(func() time.Time { return vibestore.Start.Add(time.Minute) }))}
	run(t, e, s.Dir())
}

// claudeSession ingests a Claude Code session that ran in cwd.
func claudeSession(t *testing.T, e *env, cwd string) {
	t.Helper()
	run(t, e, tf.WriteFile(t, e.projects, "-w/"+sid+".jsonl", tf.User(sid, "u1", "2026-10-01T10:00:00Z", cwd, "a").JSON()))
}

func vibeGit(t *testing.T, e *env) (root, remote string) {
	t.Helper()
	return e.str(t, "SELECT git_root FROM sessions WHERE id = 'vibe:"+vibeID+"'"),
		e.str(t, "SELECT git_remote_url FROM sessions WHERE id = 'vibe:"+vibeID+"'")
}

func TestDeletedVibeWorktree(t *testing.T) {
	const repo, remote = "/w/alpha", "https://github.com/o/alpha"
	for _, tc := range []struct {
		name         string
		known        bool   // another harness has a session in the repository
		hint         string // repository_root of Vibe's meta.json
		ancestor     string // the git repository an ancestor of the worktree is in
		noGit        bool
		root, remote string
	}{
		{name: "known from another session", known: true, root: repo, remote: remote},
		{name: "named by Vibe", hint: repo, root: repo, remote: remote},
		{name: "repository gone too", hint: "/w/gone/alpha", root: ""},
		{name: "unknown repository", root: ""},
		{name: "a repository around the Vibe home", known: true, ancestor: "/home/mara", root: repo, remote: remote},
		{name: "git resolution off", known: true, hint: repo, noGit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			cwd := vibeWorktree(repo)
			if tc.ancestor != "" {
				e.git.infos[cwd] = gitinfo.Info{Root: tc.ancestor}
			}
			if tc.known {
				claudeSession(t, e, repo)
			}
			e.deps.ResolveGit = !tc.noGit
			vibeSession(t, e, cwd, tc.hint)
			if root, url := vibeGit(t, e); root != tc.root || url != tc.remote {
				t.Errorf("git = %q %q, want %q %q", root, url, tc.root, tc.remote)
			}
		})
	}
}

// A repository that is gone itself is still the one Vibe named, as long as
// the hash of the worktree's path agrees.
func TestDeletedVibeWorktreeOfDeletedRepository(t *testing.T) {
	e := newEnv(t)
	vibeSession(t, e, vibeWorktree("/w/gone"), "/w/gone")
	if root, url := vibeGit(t, e); root != "/w/gone" || url != "" {
		t.Errorf("git = %q %q", root, url)
	}
}

// Sessions archived before their repository was known are mapped by
// ingest --regit: from a later session, or from what Vibe said about them.
func TestRegitDeletedVibeWorktree(t *testing.T) {
	const repo = "/w/alpha"
	for _, tc := range []struct {
		name  string
		hint  string
		later bool
	}{
		{name: "repository known later", later: true},
		{name: "from the archived meta record", hint: repo},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			cwd := vibeWorktree(repo)
			vibeSession(t, e, cwd, tc.hint)
			// As an earlier version left it.
			if _, err := e.st.SetSessionGit(ctx, cwd, "", ""); err != nil {
				t.Fatal(err)
			}
			// Forget the repository, so only the meta record still names it.
			forget := []string{cwd}
			if tc.hint != "" {
				forget = append(forget, repo) // cached when it was mapped
			}
			for _, d := range forget {
				if err := e.st.PutDir(ctx, store.DirInfo{Cwd: d}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.later {
				claudeSession(t, e, repo)
			}
			sum, err := Regit(ctx, e.deps)
			if err != nil {
				t.Fatal(err)
			}
			if root, url := vibeGit(t, e); root != repo || url != "https://github.com/o/alpha" {
				t.Errorf("git = %q %q", root, url)
			}
			if sum.Sessions != 1 {
				t.Errorf("summary = %+v", sum)
			}
			if got := e.str(t, "SELECT git_root FROM dirs WHERE cwd = '"+cwd+"'"); got != repo {
				t.Errorf("dirs = %q", got)
			}
			if sum, err := Regit(ctx, e.deps); err != nil || sum.Sessions != 0 {
				t.Errorf("second Regit = %+v %v", sum, err)
			}
		})
	}
}
