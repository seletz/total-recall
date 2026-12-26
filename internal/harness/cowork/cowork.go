// Package cowork reads the sessions of Cowork, the agent mode of Claude
// Desktop, from before Cowork moved them to the cloud: per session a
// metadata file local_<id>.json and next to it a directory local_<id>/
// with a Claude Code configuration of its own, whose projects dir holds
// the transcripts in Claude Code's format.
//
//	<dir>/<account>/<org>/local_<id>.json
//	<dir>/<account>/<org>/local_<id>/.claude/projects/<key>/<session>.jsonl
//	<dir>/<account>/<org>/agent/local_ditto_<id>{.json,/.claude/projects/…}
//
// The transcripts are parsed by the Claude Code adapter under the harness
// name "cowork"; the metadata adds the session's title. The metadata also
// holds the system prompt, the first message, the account name and the
// e-mail address: they are never read into the archive. Cowork runs no
// hooks; `ingest --all` reads the sessions. Everything is read only.
package cowork

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/harness/claude"
	"github.com/seletz/total-recall/internal/model"
)

// HarnessName is the short name used in session and event IDs.
const HarnessName = "cowork"

// sessionPrefix starts the name of a session's metadata file and
// directory (local_<id>, local_ditto_<id>).
const sessionPrefix = "local_"

// Adapter reads Cowork sessions below a local-agent-mode-sessions
// directory. It is safe for concurrent use.
type Adapter struct {
	dir    string
	claude *claude.Adapter
}

// New returns an adapter for the sessions below dir (DefaultDir); opts
// configure the Claude Code parser (tool result caps, actor prefixes).
func New(dir string, opts ...claude.Option) *Adapter {
	opts = append(opts, claude.WithHarnessName(HarnessName))
	return &Adapter{dir: dir, claude: claude.New(dir, opts...)}
}

// DefaultDir returns where Claude Desktop keeps the Cowork sessions for
// the home directory home on the platform goos: macOS below Application
// Support, Windows below %APPDATA% (appData); "" where Claude Desktop does
// not run.
func DefaultDir(goos, home, appData string) string {
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Claude", "local-agent-mode-sessions")
	case "windows":
		if appData == "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(appData, "Claude", "local-agent-mode-sessions")
	}
	return ""
}

// Name implements harness.Adapter.
func (a *Adapter) Name() string { return HarnessName }

// Dir is the directory the adapter reads.
func (a *Adapter) Dir() string { return a.dir }

// Sources implements harness.Adapter: every transcript (*.jsonl, subagents
// included) in the projects dir of every session that has a metadata
// file, as absolute paths in lexical order. A missing directory yields no
// sources; a session without transcripts (one that ran in the cloud) none
// either.
func (a *Adapter) Sources() ([]string, error) {
	if a.dir == "" {
		return nil, nil
	}
	sessions, err := a.sessionDirs()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range sessions {
		projects := filepath.Join(s, ".claude", "projects")
		err := filepath.WalkDir(projects, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if p == projects && errors.Is(err, fs.ErrNotExist) {
					return fs.SkipAll
				}
				return err
			}
			if !d.IsDir() && strings.HasSuffix(d.Name(), ".jsonl") {
				out = append(out, p)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("cowork: walk %s: %w", projects, err)
		}
	}
	sort.Strings(out)
	return out, nil
}

// sessionDirs returns the directory of every session below dir that has
// a metadata file: <account>/<org>/local_* and <account>/<org>/agent/local_*.
func (a *Adapter) sessionDirs() ([]string, error) {
	metas, err := a.metaFiles()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range metas {
		d := strings.TrimSuffix(m, ".json")
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			out = append(out, d)
		}
	}
	return out, nil
}

// metaFiles returns the metadata file of every session below dir.
func (a *Adapter) metaFiles() ([]string, error) {
	root, err := filepath.Abs(a.dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, pattern := range []string{
		filepath.Join(root, "*", "*", sessionPrefix+"*.json"),
		filepath.Join(root, "*", "*", "agent", sessionPrefix+"*.json"),
	} {
		metas, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		out = append(out, metas...)
	}
	return out, nil
}

// Count returns how many sessions have a metadata file and how many of
// them have a local transcript; the others ran in the cloud (setup check).
func (a *Adapter) Count() (sessions, local int, err error) {
	if a.dir == "" {
		return 0, 0, nil
	}
	dirs, err := a.sessionDirs()
	if err != nil {
		return 0, 0, err
	}
	all, err := a.metaFiles()
	if err != nil {
		return 0, 0, err
	}
	srcs, err := a.Sources()
	if err != nil {
		return 0, 0, err
	}
	withTranscript := map[string]bool{}
	for _, p := range srcs {
		withTranscript[sessionDir(p)] = true
	}
	for _, d := range dirs {
		if withTranscript[d] {
			local++
		}
	}
	return len(all), local, nil
}

// Owns reports whether path is a transcript below the adapter's
// directory (ingest of a single file).
func (a *Adapter) Owns(path string) bool {
	if a.dir == "" {
		return false
	}
	root, err := filepath.Abs(a.dir)
	if err != nil {
		return false
	}
	p, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	return strings.HasPrefix(p, root+string(filepath.Separator)) && strings.HasSuffix(p, ".jsonl")
}

// meta is what the adapter reads of a session's local_<id>.json. Fields
// it does not name (system prompt, first message, account name, e-mail
// address, tool lists) are not decoded.
type meta struct {
	// CLISessionID is the session ID of the transcript.
	CLISessionID string `json:"cliSessionId"`
	// Title is the title Claude Desktop shows, renamed or generated.
	Title string `json:"title"`
	// Folders are the folders the user connected to the session; the
	// first is its project (folder).
	Folders []string `json:"userSelectedFolders"`
}

// folder returns the project folder of the session: the first connected
// folder, cleaned, if it is an absolute path outside the VM (/sessions/…)
// and outside Claude Desktop's own session data (…/local_<id>/outputs);
// "" otherwise.
func (m meta) folder() string {
	if len(m.Folders) == 0 {
		return ""
	}
	f := filepath.Clean(m.Folders[0])
	slash := filepath.ToSlash(f)
	switch {
	case !filepath.IsAbs(f) && !strings.HasPrefix(slash, "/"),
		slash == "/sessions" || strings.HasPrefix(slash, "/sessions/"),
		strings.Contains(slash, "/local-agent-mode-sessions/"):
		return ""
	}
	return f
}

// sessionDir returns the session directory (…/local_<id>) of a transcript
// path, or "" when path is not below one.
func sessionDir(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i := len(parts) - 1; i > 0; i-- {
		if parts[i] == ".claude" && strings.HasPrefix(parts[i-1], sessionPrefix) {
			return filepath.FromSlash(strings.Join(parts[:i], "/"))
		}
	}
	return ""
}

// readMeta reads the metadata of the session a transcript belongs to; a
// missing or unreadable file yields the zero meta.
func readMeta(path string) meta {
	var m meta
	d := sessionDir(path)
	if d == "" {
		return m
	}
	b, err := os.ReadFile(d + ".json")
	if err != nil {
		return m
	}
	_ = json.Unmarshal(b, &m)
	return m
}

// Parse implements harness.Adapter: the Claude Code parser under the name
// cowork. The title of the session's metadata becomes the name of its
// main session (the transcript whose session ID is the metadata's
// cliSessionId), so the archive shows the title Claude Desktop shows. The
// working directory of every session of the transcript, subagents
// included, is the folder the user connected (meta.folder): the cwd in
// the transcript is a path inside Cowork's VM and names no project (#497).
func (a *Adapter) Parse(ctx context.Context, path string, offset int64, emit func(model.Record) error) (int64, error) {
	m := readMeta(path)
	cwd := m.folder()
	return a.claude.Parse(ctx, path, offset, func(r model.Record) error {
		if m.Title != "" && r.Session.ParentID == "" && r.Session.NativeID == m.CLISessionID {
			r.Session.Name = m.Title
		}
		r.Session.Cwd = cwd
		return emit(r)
	})
}

// CheckFormat implements harness.FormatChecker: Claude Code's check over
// Cowork's transcripts (doctor --harness cowork).
func (a *Adapter) CheckFormat(ctx context.Context) (harness.FormatReport, error) {
	srcs, err := a.Sources()
	if err != nil {
		return harness.NewFormatReport(HarnessName), err
	}
	return a.claude.CheckFormatOf(ctx, srcs)
}

// Reclassify implements harness.Reclassifier with the rules of Claude Code.
func (a *Adapter) Reclassify(ev model.Event, subagent bool) (model.Actor, bool) {
	return a.claude.Reclassify(ev, subagent)
}

// InputKind implements harness.InputKinder with the rules of Claude Code.
func (a *Adapter) InputKind(ev model.Event) (model.InputKind, bool) {
	return a.claude.InputKind(ev)
}

// Branch implements harness.Brancher with the records of Claude Code.
func (a *Adapter) Branch(ev model.Event) (string, bool) {
	return a.claude.Branch(ev)
}

// ToolInput implements harness.ToolInputer with the rules of Claude Code.
func (a *Adapter) ToolInput(ev model.Event) (string, bool) {
	return a.claude.ToolInput(ev)
}
