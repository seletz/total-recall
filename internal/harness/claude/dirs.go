package claude

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Several projects dirs (#530): Claude Code keeps the transcripts and the
// memory of a login in $CLAUDE_CONFIG_DIR/projects. Accounts with their
// own configuration directory have their own projects dir; the adapter
// reads all of them. The projects dir given to New comes first, the
// further ones (WithProjectsDirs) follow in their order; a dir that is
// the same directory as one before it (a symbolic link to it) is read
// once.

// WithProjectsDirs adds further projects dirs to the one given to New.
// Empty entries are ignored; "~" is not expanded here.
func WithProjectsDirs(dirs ...string) Option {
	return func(a *Adapter) {
		for _, d := range dirs {
			if d != "" {
				a.extra = append(a.extra, d)
			}
		}
	}
}

// ProjectsDir is one projects dir of the adapter.
type ProjectsDir struct {
	// Path is the dir as configured, absolute.
	Path string
	// Real is Path with symbolic links resolved; Path while it does not
	// exist.
	Real string
	// Exists reports whether the dir is there (a directory).
	Exists bool
	// Same lists the configured dirs after the first that are the same
	// directory (a symbolic link to it), absolute.
	Same []string
}

// walk is the path to walk: the target when the dir itself is a symbolic
// link (filepath.WalkDir does not follow one), else the path as
// configured, so the source paths stay as they were with one dir.
func (d ProjectsDir) walk() string {
	if fi, err := os.Lstat(d.Path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		return d.Real
	}
	return d.Path
}

// ProjectsDirs returns the projects dirs the adapter reads, the one given
// to New first; dirs that resolve to the same directory are one entry.
func (a *Adapter) ProjectsDirs() ([]ProjectsDir, error) { return a.projectsDirs() }

func (a *Adapter) projectsDirs() ([]ProjectsDir, error) {
	first := a.dir
	if first == "" {
		d, err := DefaultProjectsDir()
		if err != nil {
			return nil, err
		}
		first = d
	}
	var out []ProjectsDir
	byReal := map[string]int{}
	for _, d := range append([]string{first}, a.extra...) {
		abs, err := filepath.Abs(d)
		if err != nil {
			return nil, fmt.Errorf("claude: projects dir %s: %w", d, err)
		}
		pd := ProjectsDir{Path: abs, Real: abs}
		if fi, err := os.Stat(abs); err == nil && fi.IsDir() {
			pd.Exists = true
			if r, err := filepath.EvalSymlinks(abs); err == nil {
				pd.Real = r
			}
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("claude: projects dir: %w", err)
		}
		if i, ok := byReal[pd.Real]; ok {
			if out[i].Path != abs {
				out[i].Same = append(out[i].Same, abs)
			}
			continue
		}
		byReal[pd.Real] = len(out)
		out = append(out, pd)
	}
	return out, nil
}

// fileHistoryFor returns the directory of the backup copies for the
// transcript at path: the file-history directory next to the extra
// projects dir the transcript lies in, else the one of WithFileHistoryDir;
// "" when the file history is off.
func (a *Adapter) fileHistoryFor(path string) string {
	if a.fileHistory == "" || len(a.extra) == 0 {
		return a.fileHistory
	}
	dirs, err := a.projectsDirs()
	if err != nil {
		return a.fileHistory
	}
	for i, d := range dirs {
		if i == 0 {
			continue // the one of WithFileHistoryDir
		}
		for _, p := range append([]string{d.Path, d.Real}, d.Same...) {
			if strings.HasPrefix(path, p+string(filepath.Separator)) {
				return filepath.Join(filepath.Dir(p), "file-history")
			}
		}
	}
	return a.fileHistory
}

// Source reports whether path is a transcript in one of the adapter's
// projects dirs and returns it under the name Sources lists it, so a
// hook and ingest --all record the same source (#551). The payload of a
// hook names the transcript below the projects dir of the login that
// ran it: with its own CLAUDE_CONFIG_DIR that may be a symbolic link to
// a configured projects dir (or lie below a linked directory), so path
// is compared as given and with its links resolved.
func (a *Adapter) Source(path string) (string, bool) {
	if !strings.HasSuffix(path, ".jsonl") {
		return "", false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	dirs, err := a.projectsDirs()
	if err != nil {
		return "", false
	}
	real := resolveExisting(abs)
	for _, d := range dirs {
		for _, root := range append([]string{d.Path, d.Real}, d.Same...) {
			if rel, ok := below(abs, root); ok {
				return filepath.Join(d.walk(), rel), true
			}
		}
		if rel, ok := below(real, d.Real); ok {
			return filepath.Join(d.walk(), rel), true
		}
	}
	return "", false
}

// below returns path relative to dir when it lies below it.
func below(path, dir string) (string, bool) {
	rel, ok := strings.CutPrefix(path, dir+string(filepath.Separator))
	return rel, ok && rel != ""
}

// resolveExisting resolves the symbolic links of the longest existing
// prefix of the absolute path p and appends the rest: a hook may name a
// transcript that is not written yet.
func resolveExisting(p string) string {
	var rest []string
	for cur := p; ; {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(append([]string{r}, rest...)...)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = append([]string{filepath.Base(cur)}, rest...)
		cur = parent
	}
}

// FormerSources returns the names a transcript at path would have if its
// projects dir had been a symbolic link to one of the dirs before it
// (#558): an account that shared the standard projects dir through a link
// and has a directory of its own now leaves paths behind that no longer
// resolve to the file they named. Only the dirs before the one of path
// count, the order in which Sources prefers them; whether the file is
// really the same is for the caller to check. nil for a path in the first
// dir, in one that is still a link, or in none.
func (a *Adapter) FormerSources(path string) []string {
	if !strings.HasSuffix(path, ".jsonl") {
		return nil
	}
	dirs, err := a.projectsDirs()
	if err != nil {
		return nil
	}
	var before []string // the walked paths of the dirs passed
	for _, d := range dirs {
		if !d.Exists {
			continue
		}
		for _, root := range d.Same {
			if _, ok := below(path, root); ok {
				return nil
			}
		}
		for _, root := range []string{d.Path, d.Real} {
			if rel, ok := below(path, root); ok {
				var out []string
				for _, b := range before {
					out = append(out, filepath.Join(b, rel))
				}
				return out
			}
		}
		before = append(before, d.walk())
	}
	return nil
}
