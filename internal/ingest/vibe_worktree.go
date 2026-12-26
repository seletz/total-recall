package ingest

import (
	"context"
	"maps"
	"slices"

	"github.com/seletz/total-recall/internal/gitinfo"
	"github.com/seletz/total-recall/internal/store"
)

// vibeDir corrects the git info d of cwd when cwd lies in a worktree of the
// Vibe CLI. Vibe deletes these, and git then knows nothing about them, or
// only about a repository around the Vibe home. The path names its main
// repository by a hash, which is looked up among the repositories of the
// archive and hint, the one Vibe named for the session.
func (r *runner) vibeDir(ctx context.Context, cwd, hint string, d store.DirInfo) (store.DirInfo, error) {
	if !gitinfo.IsVibeWorktree(cwd) {
		return d, nil
	}
	key := cwd + "\x00" + hint
	if m, ok := r.vibe[key]; ok {
		return m, nil
	}
	known, err := r.deps.Store.Repositories(ctx)
	if err != nil {
		return store.DirInfo{}, err
	}
	root := gitinfo.VibeWorktreeRepo(cwd, append(slices.Collect(maps.Keys(known)), hint))
	if root != "" && root != d.GitRoot {
		// The repository may be gone too; then the remote URL the archive
		// knows stays. git is asked, not the cache: ingest --regit comes
		// through here.
		remote := known[root]
		if main, err := r.deps.GitResolve(ctx, root); err == nil && main.Root == root {
			remote = main.RemoteURL
		}
		d = store.DirInfo{Cwd: cwd, GitRoot: root, GitRemoteURL: remote}
		if err := r.deps.Store.PutDir(ctx, d); err != nil {
			return store.DirInfo{}, err
		}
		r.dirs[cwd] = d
	}
	r.vibe[key] = d
	return d, nil
}
