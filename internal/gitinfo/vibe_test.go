package gitinfo

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

// bucket is the directory Vibe puts the worktrees of repo into.
func bucket(name, repo string) string {
	h := sha256.Sum256([]byte(repo + "/.git"))
	return name + "-" + hex.EncodeToString(h[:])[:12]
}

func TestVibeWorktreeRepo(t *testing.T) {
	const repo = "/home/mara/src/wetterwarte"
	repos := []string{"/home/mara/src/kompass", "/home/mara/work/wetterwarte", repo}
	wt := "/home/mara/.vibe/worktrees/"
	for _, tc := range []struct {
		name, cwd  string
		isWorktree bool
		want       string
	}{
		// printf %s /home/mara/src/wetterwarte/.git | shasum -a 256
		{"fixed hash", wt + "wetterwarte-0dc92af234b3/quiet-otter", true, repo},
		{"worktree", wt + bucket("wetterwarte", repo) + "/quiet-otter", true, repo},
		{"subdirectory", wt + bucket("wetterwarte", repo) + "/quiet-otter/web/static", true, repo},
		{"another Vibe home", "/srv/vibe-b/worktrees/" + bucket("wetterwarte", repo) + "/x", true, repo},
		{"name with a dash", wt + bucket("my-app", "/w/my-app") + "/x", true, ""},
		{"unknown repository", wt + bucket("globex", "/w/globex") + "/x", true, ""},
		{"hash of the other clone", wt + bucket("wetterwarte", "/elsewhere/wetterwarte") + "/x", true, ""},
		{"the bucket itself", wt + bucket("wetterwarte", repo), false, ""},
		{"no hash", wt + "wetterwarte/x", false, ""},
		{"not below worktrees", "/w/" + bucket("wetterwarte", repo) + "/x", false, ""},
		{"worktrunk", repo + "__worktrees/x", false, ""},
		{"empty", "", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsVibeWorktree(tc.cwd); got != tc.isWorktree {
				t.Errorf("IsVibeWorktree(%q) = %v", tc.cwd, got)
			}
			if got := VibeWorktreeRepo(tc.cwd, repos); got != tc.want {
				t.Errorf("VibeWorktreeRepo(%q) = %q, want %q", tc.cwd, got, tc.want)
			}
		})
	}
}
