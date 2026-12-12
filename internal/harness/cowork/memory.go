package cowork

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
)

// Memory (#498). Cowork writes Claude Code's memory, but per session: the
// projects dir of every session (local_<id>/.claude/projects/<key>/memory)
// has its own, and an organization's agent keeps one in agent/memory. The
// adapter has one root, the sessions directory; a project's key is the
// path of its directory below it (the directory that holds memory/), so
// every session's memory is a project of its own and a session Claude
// Desktop removed loses its memory on the next scan, while Claude Code's
// memory is reconciled in its own root.

// agentDir is the directory of an organization's agent below it.
const agentDir = "agent"

// Memory implements harness.MemorySource: the memory of the projects of
// every session with a metadata file and of every organization's agent.
// ok is false when the sessions directory does not exist.
func (a *Adapter) Memory() ([]harness.MemoryProject, bool, error) {
	if a.dir == "" {
		return nil, false, nil
	}
	root, err := filepath.Abs(a.dir)
	if err != nil {
		return nil, false, err
	}
	if _, err := os.Stat(root); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, fmt.Errorf("cowork: memory: %w", err)
	}
	resolved, err := a.memoryRoot()
	if err != nil {
		return nil, true, err
	}
	sessions, err := a.sessionDirs()
	if err != nil {
		return nil, true, err
	}
	var dirs []string
	for _, s := range sessions {
		projects, err := os.ReadDir(filepath.Join(s, ".claude", "projects"))
		if err != nil {
			continue
		}
		for _, p := range projects {
			if p.IsDir() {
				dirs = append(dirs, filepath.Join(s, ".claude", "projects", p.Name()))
			}
		}
	}
	agents, err := filepath.Glob(filepath.Join(root, "*", "*", agentDir))
	if err != nil {
		return nil, true, err
	}
	dirs = append(dirs, agents...)
	var out []harness.MemoryProject
	for _, d := range dirs {
		mdir := filepath.Join(d, "memory")
		if fi, err := os.Stat(mdir); err != nil || !fi.IsDir() {
			continue
		}
		files, err := claude.MemoryFiles(mdir)
		if err != nil {
			return nil, true, err
		}
		key, err := filepath.Rel(root, d)
		if err != nil {
			return nil, true, err
		}
		out = append(out, harness.MemoryProject{Key: filepath.ToSlash(key), Root: resolved, Files: files})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, true, nil
}

// MemoryRoots implements harness.MemoryRooter: the sessions directory,
// absolute and with symbolic links resolved.
func (a *Adapter) MemoryRoots() ([]string, error) {
	r, err := a.memoryRoot()
	if err != nil {
		return nil, err
	}
	return []string{r}, nil
}

// memoryRoot is the sessions directory, absolute and with symbolic links
// resolved.
func (a *Adapter) memoryRoot() (string, error) {
	root, err := filepath.Abs(a.dir)
	if err != nil {
		return "", err
	}
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("cowork: memory root: %w", err)
	}
	return r, nil
}

// MemoryCwd implements harness.MemorySource: the folder the user
// connected to the session the memory belongs to (meta.folder); "" for
// the agent's memory and for a session without folder. The candidates
// (working directories of archived sessions) do not help: keys of Cowork
// are no paths of working directories.
func (a *Adapter) MemoryCwd(key string, _ []string) string {
	if a.dir == "" || key == "" || strings.Contains("/"+key+"/", "/../") {
		return ""
	}
	root, err := filepath.Abs(a.dir)
	if err != nil {
		return ""
	}
	d := sessionDir(filepath.Join(root, filepath.FromSlash(key), "x.jsonl"))
	if d == "" {
		return ""
	}
	return readMeta(filepath.Join(d, ".claude", "x.jsonl")).folder()
}
