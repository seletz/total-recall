package cli

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/seletz/total-recall/internal/gitinfo"
)

// handoffFile is the name of the file --save writes. Vibe reads it from a
// directory added with --add-dir only under this name.
const handoffFile = "AGENTS.md"

// handoffMark starts every handoff document; a file that starts otherwise
// is somebody else's and is not replaced.
const handoffMark = "# Handoff: "

// handoffHarnesses are the values of --harness.
var handoffHarnesses = []string{"crush", "opencode", "vibe", "claude"}

// handoffDirName is the folder of a project below handoff/. A chosen tenant
// has a folder of its own, so that the file of one tenant never turns into
// the one of another. A name that is no plain file name is made one, with a
// hash that keeps different names apart.
func handoffDirName(project, tenant string) string {
	clean := func(s string) string {
		out := strings.Map(func(r rune) rune {
			if r == '/' || r == '\\' || r == '@' || r == ':' || unicode.IsControl(r) {
				return '_'
			}
			return r
		}, s)
		if strings.HasPrefix(out, ".") {
			out = "_" + out[1:]
		}
		changed := out != s || out == ""
		if len(out) > 80 {
			out, changed = strings.ToValidUTF8(out[:80], ""), true
		}
		if changed {
			out = fmt.Sprintf("%s-%x", out, sha256.Sum256([]byte(s)))[:len(out)+9]
		}
		return out
	}
	if tenant == "" {
		return clean(project)
	}
	return clean(project) + "@" + clean(tenant)
}

// checkHandoffTarget refuses a path a handoff must not be written to: in a
// git repository a file git does not ignore there, and anywhere a file that
// is not an earlier handoff. path is absolute; nothing is changed.
func checkHandoffTarget(ctx context.Context, path string) error {
	if err := checkIgnored(ctx, path); err != nil {
		return err
	}
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return usagef("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, len(handoffMark))
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}
	if n > 0 && string(head[:n]) != handoffMark {
		return usagef("%s exists and is not a handoff; it is not replaced", path)
	}
	return nil
}

// checkIgnored refuses a path in a git repository that git does not ignore.
// When git cannot tell, and there is a repository, it refuses too.
func checkIgnored(ctx context.Context, path string) error {
	// The nearest existing directory, with links resolved: that is where
	// the file ends up.
	dir, rest := filepath.Dir(path), filepath.Base(path)
	for {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir, rest = parent, filepath.Join(filepath.Base(dir), rest)
	}
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	inside, err := gitAt(ctx, dir, "rev-parse", "--is-inside-work-tree")
	if err != nil {
		for d := dir; ; d = filepath.Dir(d) {
			if _, serr := os.Lstat(filepath.Join(d, ".git")); serr == nil {
				return usagef("%s is in a git repository, and git cannot tell whether it is ignored: %v", path, err)
			}
			if filepath.Dir(d) == d {
				return nil
			}
		}
	}
	if inside != "true" {
		return usagef("%s is inside the git directory of a repository", path)
	}
	_, err = gitAt(ctx, dir, "check-ignore", "-q", "--", filepath.Join(dir, rest))
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return usagef("%s is in a git repository that does not ignore it; the handoff quotes sessions and must not be committed", path)
	}
	if err != nil {
		return usagef("%s: git check-ignore: %v", path, err)
	}
	return nil
}

// gitAt runs git in dir, without the variables that point it elsewhere.
func gitAt(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, gitinfo.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "GIT_DIR=") || strings.HasPrefix(v, "GIT_WORK_TREE=") || strings.HasPrefix(v, "GIT_INDEX_FILE=")
	})
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// writeHandoff puts doc at path with mode 0600, in one step.
func writeHandoff(path, doc string) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".handoff-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	_, werr := f.WriteString(doc)
	if err := errors.Join(f.Chmod(0o600), werr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// handoffWiring are the lines that make a harness read the file. They are
// printed, never written: total-recall changes no file of a harness.
func handoffWiring(harness, file string) string {
	quoted := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
	switch harness {
	case "crush":
		return "Crush: add this line to .crushrc in the project (not the global one, the file would reach every project):\n\n" +
			"    option context-path " + quoted(file) + "\n"
	case "opencode":
		b, _ := json.Marshal(file)
		return "OpenCode: add to opencode.json in the project (not the global one, the file would reach every project):\n\n" +
			"    \"instructions\": [" + string(b) + "]\n"
	case "vibe":
		return "Vibe: start it in the project with:\n\n" +
			"    vibe --add-dir " + quoted(filepath.Dir(file)) + "\n"
	default:
		return "Claude Code: add this line to CLAUDE.local.md in the project (keep that file out of git), and allow the\n" +
			"import of the external file when Claude Code asks; until then it is silently skipped:\n\n" +
			"    @" + strings.ReplaceAll(file, " ", `\ `) + "\n"
	}
}
