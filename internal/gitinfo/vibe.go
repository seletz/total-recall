package gitinfo

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"regexp"
)

// vibeBucket is the name of the directory the Mistral Vibe CLI keeps the
// worktrees of one repository in (<vibe home>/worktrees/<bucket>/<name>):
// the name of the repository and the start of the SHA-256 of the path of
// its .git directory.
var vibeBucket = regexp.MustCompile(`^.+-([0-9a-f]{12})$`)

// IsVibeWorktree reports whether cwd lies in a worktree the Mistral Vibe
// CLI made. Vibe deletes it at the end of a session without changes, and
// its path does not say where the repository is.
func IsVibeWorktree(cwd string) bool {
	_, _, ok := vibeWorktree(cwd)
	return ok
}

// VibeWorktreeRepo returns the one of repos, paths of main repositories,
// that the Vibe worktree of cwd belongs to; "" for none. The match is by
// the hash in the path, so it never guesses.
func VibeWorktreeRepo(cwd string, repos []string) string {
	name, hash, ok := vibeWorktree(cwd)
	if !ok {
		return ""
	}
	for _, repo := range repos {
		if repo == "" || name != filepath.Base(repo)+"-"+hash {
			continue
		}
		sum := sha256.Sum256([]byte(filepath.Join(repo, ".git")))
		if hex.EncodeToString(sum[:])[:len(hash)] == hash {
			return repo
		}
	}
	return ""
}

// vibeWorktree finds the bucket of the worktree cwd lies in, and its hash.
func vibeWorktree(cwd string) (bucket, hash string, ok bool) {
	if cwd == "" {
		return "", "", false
	}
	for d := filepath.Clean(cwd); ; d = filepath.Dir(d) {
		parent := filepath.Dir(d)
		if parent == d {
			return "", "", false
		}
		if filepath.Base(filepath.Dir(parent)) != "worktrees" {
			continue
		}
		if m := vibeBucket.FindStringSubmatch(filepath.Base(parent)); m != nil {
			return m[0], m[1], true
		}
	}
}
