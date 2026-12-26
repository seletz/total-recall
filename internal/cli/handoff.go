package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/handoff"
	"github.com/seletz/total-recall/internal/redact"
)

// HandoffJSON is the output of `handoff --json`: the parts of the
// document, redacted and uncut. Harnesses add up to Sessions.
type HandoffJSON struct {
	Project string `json:"project"`
	// Tenant is the one tenant of the sessions, null when they have none.
	Tenant      NullString           `json:"tenant"`
	Directories []string             `json:"directories"` // latest session first
	Remote      NullString           `json:"remote"`
	Sessions    int                  `json:"sessions"` // top-level sessions
	Harnesses   []HandoffHarnessJSON `json:"harnesses"`
	FirstStart  NullString           `json:"first_start"`
	LastStart   NullString           `json:"last_start"`
	Window      HandoffWindowJSON    `json:"window"`
	Open        []HandoffOpenJSON    `json:"open"`
	Memory      HandoffMemoryJSON    `json:"memory"`
	// LatestSessions, Open, Files, Commands, Branches and Refs come from
	// the sessions of Window, the newest first.
	LatestSessions []HandoffSessionJSON `json:"latest_sessions"`
	Files          []HandoffFileJSON    `json:"files"`         // by count, highest first
	FilesOutside   int                  `json:"files_outside"` // changes of files outside of the project, not in Files
	Commands       []HandoffCommandJSON `json:"commands"`      // by count, highest first
	Branches       []string             `json:"branches"`
	Refs           []string             `json:"refs"`
	// SameRemote is set when the remote URL of the project is counted
	// under other projects too, else null.
	SameRemote *HandoffSameRemoteJSON `json:"same_remote"`
}

// HandoffSameRemoteJSON names the other projects with the remote URL of the
// project, whose history is not part of the overview, and the [[project]]
// block that joins them (it replaces that of Extends, else it is added).
type HandoffSameRemoteJSON struct {
	Remote  string             `json:"remote"`
	Others  []HandoffOtherJSON `json:"others"`
	Extends NullString         `json:"extends"`
	Rule    string             `json:"rule"`
}

// HandoffOtherJSON counts the sessions of one of them.
type HandoffOtherJSON struct {
	Project  string `json:"project"`
	Sessions int    `json:"sessions"`
}

// HandoffHarnessJSON counts the sessions of one harness.
type HandoffHarnessJSON struct {
	Harness  string `json:"harness"`
	Sessions int    `json:"sessions"`
}

// HandoffWindowJSON is the number of latest sessions looked at, and of
// their subagents.
type HandoffWindowJSON struct {
	Sessions  int `json:"sessions"`
	Subagents int `json:"subagents"`
}

// HandoffOpenJSON is a session that ends waiting for a reply: Reason is
// question (of the agent) or unanswered (message of the person).
type HandoffOpenJSON struct {
	SessionID string     `json:"session_id"`
	StartedAt NullString `json:"started_at"`
	Reason    string     `json:"reason"`
	Text      string     `json:"text"`
}

// HandoffMemoryJSON is the project memory. LeftOut is tenants when the
// project has sessions of several tenants (Files is 0 then), else null and
// Files is the sum of Notes, UserFiles, IndexOnly and Duplicates.
// OtherTenant files were left out with --tenant: their memory is not the
// tenant's.
type HandoffMemoryJSON struct {
	LeftOut   NullString        `json:"left_out"`
	Files     int               `json:"files"`
	Notes     []HandoffNoteJSON `json:"notes"`
	UserFiles int               `json:"user_files"` // of type user, not included
	IndexOnly int               `json:"index_only"` // indexes that only list the files
	// Duplicates have the name and content of a file counted before, in
	// another account or worktree.
	Duplicates  int `json:"duplicates"`
	OtherTenant int `json:"other_tenant"`
}

// HandoffNoteJSON is a memory file, newest version. Origins are its places
// when the project has memory in more than one.
type HandoffNoteJSON struct {
	Path        string              `json:"path"`
	Type        NullString          `json:"type"`
	Description NullString          `json:"description"`
	Origins     []HandoffOriginJSON `json:"origins"`
	Changed     string              `json:"changed"`
	SHA256      string              `json:"sha256"`
	Text        string              `json:"text"`
}

// HandoffOriginJSON is a place of project memory; Account is null unless
// the directory has memory in several projects dirs.
type HandoffOriginJSON struct {
	Path    string     `json:"path"`
	Account NullString `json:"account"`
}

// HandoffSessionJSON is one of the latest sessions with the first typed
// message of the person and the last one of the agent.
type HandoffSessionJSON struct {
	ID         string     `json:"id"`
	Harness    string     `json:"harness"`
	Name       string     `json:"name"`
	StartedAt  NullString `json:"started_at"`
	Asked      NullString `json:"asked"`
	LastAnswer NullString `json:"last_answer"`
}

// HandoffFileJSON counts the changes of a file by tool calls.
type HandoffFileJSON struct {
	Path  string `json:"path"`
	Count int    `json:"count"`
}

// HandoffCommandJSON counts the runs of a command.
type HandoffCommandJSON struct {
	Command string `json:"command"`
	Count   int    `json:"count"`
}

func handoffJSON(h *handoff.Handoff) HandoffJSON {
	out := HandoffJSON{Project: h.Project, Tenant: NullString(h.Tenant), Directories: append([]string{}, h.Directories...), Remote: NullString(h.Remote),
		Sessions: h.Sessions, Harnesses: []HandoffHarnessJSON{}, FirstStart: NullString(isoTime(h.First)), LastStart: NullString(isoTime(h.Last)),
		Window: HandoffWindowJSON(h.Window), Open: []HandoffOpenJSON{},
		Memory:         HandoffMemoryJSON{LeftOut: NullString(h.Memory.LeftOut), Files: h.Memory.Files, Notes: []HandoffNoteJSON{}, UserFiles: h.Memory.User, IndexOnly: h.Memory.IndexOnly, Duplicates: h.Memory.Duplicates, OtherTenant: h.Memory.OtherTenant},
		LatestSessions: []HandoffSessionJSON{}, Files: []HandoffFileJSON{}, FilesOutside: h.FilesOutside, Commands: []HandoffCommandJSON{},
		Branches: append([]string{}, h.Branches...), Refs: append([]string{}, h.Refs...)}
	if s := h.SameRemote; s != nil {
		out.SameRemote = &HandoffSameRemoteJSON{Remote: s.Remote, Others: []HandoffOtherJSON{}, Extends: NullString(s.Extends), Rule: s.Rule}
		for _, c := range s.Others {
			out.SameRemote.Others = append(out.SameRemote.Others, HandoffOtherJSON{c.Name, c.Count})
		}
	}
	for _, c := range h.Harnesses {
		out.Harnesses = append(out.Harnesses, HandoffHarnessJSON{c.Name, c.Count})
	}
	for _, x := range h.Open {
		out.Open = append(out.Open, HandoffOpenJSON{SessionID: x.SessionID, StartedAt: NullString(isoTime(x.Started)), Reason: x.By, Text: x.Text})
	}
	for _, n := range h.Memory.Notes {
		origins := []HandoffOriginJSON{}
		for _, x := range n.Origins {
			origins = append(origins, HandoffOriginJSON{Path: x.Path, Account: NullString(x.Account)})
		}
		out.Memory.Notes = append(out.Memory.Notes, HandoffNoteJSON{Path: n.Path, Type: NullString(n.Type), Description: NullString(n.Description),
			Origins: origins, Changed: isoTime(n.Changed), SHA256: n.SHA256, Text: n.Text})
	}
	for _, s := range h.Latest {
		out.LatestSessions = append(out.LatestSessions, HandoffSessionJSON{ID: s.ID, Harness: s.Harness, Name: s.Name, StartedAt: NullString(isoTime(s.Started)),
			Asked: NullString(s.Asked), LastAnswer: NullString(s.LastAnswer)})
	}
	for _, c := range h.Files {
		out.Files = append(out.Files, HandoffFileJSON{c.Name, c.Count})
	}
	for _, c := range h.Commands {
		out.Commands = append(out.Commands, HandoffCommandJSON{c.Name, c.Count})
	}
	return out
}

// handoffError gives an error of the generator its kind.
func handoffError(err error) error {
	switch {
	case errors.Is(err, handoff.ErrNoProject):
		return errKind(ErrKindNotFound, err)
	case errors.Is(err, handoff.ErrAmbiguous):
		return errKind(ErrKindAmbiguous, err)
	case errors.Is(err, handoff.ErrTenants):
		return usage(fmt.Errorf("%w; use --tenant NAME (`total-recall tenant review` lists the sessions without one)", err))
	case errors.Is(err, handoff.ErrBudget):
		return usage(fmt.Errorf("--max-bytes: %w", err))
	}
	return err
}

// outputRedactor masks texts of the archive again on the way out, with the
// rules of the configuration as they are now; nil when masking is off.
func outputRedactor(cfg *config.Config) (func(string) string, error) {
	if !cfg.Redact.Enabled {
		return nil, nil
	}
	r, err := redact.New(redact.Options{ExtraPatterns: cfg.Redact.ExtraPatterns, Allow: cfg.Redact.Allow})
	if err != nil {
		return nil, errKind(ErrKindConfig, err)
	}
	return r.Text, nil
}

func (e *env) handoffCmd() *cobra.Command {
	var of outputFlags
	var tenant string
	var maxBytes, sessions int
	var includeUser, save bool
	var outFile, harness string
	c := &cobra.Command{
		Use:   "handoff [PROJECT]",
		Short: "Overview of a project for the next agent: memory, latest sessions, open questions, files, commands",
		Long: `Write an overview of one project as Markdown, for an agent that takes the
project over, also one of another harness: the project memory, the latest
sessions with what was asked and answered last, what may be open, the files
changed and commands run most, branches and references. It is made from the
archive alone, without a model, and goes to stdout.

--save writes it to handoff/<project>/AGENTS.md next to the archive instead
(with --tenant: handoff/<project>@<tenant>/), --out FILE to that file; both
with mode 0600, and they print the path. In a git repository a file is only
written when git ignores it; there is no switch to override that. A file
that is not an earlier handoff is not replaced. --harness then prints the
lines that make that harness read the file; it writes none of them.

PROJECT is a name, path or remote URL, or a part of one, and must match
exactly one project; without it the project of the current directory.

The document contains quotes from sessions: do not commit it. Every text is
redacted once more with the current rules of the configuration. Memory files
of type user (notes about the person) are only counted. When the sessions
belong to several tenants, --tenant is required and the memory is left out.
With --tenant only memory that belongs to that tenant itself is included; the
other files are counted.

--max-bytes limits the document: entries that do not fit are left out as a
whole, counted, and named with the command that shows them. --json has the
same parts uncut.`,
		Args: usageArgs(cobra.MaximumNArgs(1)),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, args []string, o *output) error {
		if sessions < 1 {
			return usagef("--sessions must be at least 1")
		}
		if o.format.IsJSON() && cmd.Flags().Changed("max-bytes") {
			return usagef("--max-bytes limits the Markdown; JSON is never cut")
		}
		toFile := save || cmd.Flags().Changed("out")
		switch {
		case save && cmd.Flags().Changed("out"):
			return usagef("--save and --out exclude each other")
		case cmd.Flags().Changed("out") && outFile == "":
			return usagef("--out needs a file name")
		case toFile && o.format.IsJSON():
			return usagef("--save and --out write the Markdown, not JSON")
		case harness != "" && !slices.Contains(handoffHarnesses, harness):
			return usagef("--harness must be one of %s", strings.Join(handoffHarnesses, ", "))
		case harness != "" && !toFile:
			return usagef("--harness needs --save or --out")
		case harness == "vibe" && outFile != "" && filepath.Base(outFile) != handoffFile:
			return usagef("--harness vibe: Vibe reads the file only under the name %s", handoffFile)
		}
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		opts := handoff.Options{Home: cfg.Home, Tenant: tenant, Recent: sessions, IncludeUser: includeUser}
		if len(args) == 1 {
			opts.Project = args[0]
		}
		if opts.Project == "" && e.lock != nil {
			opts.Project = e.lock.project
		}
		if opts.Project == "" {
			if opts.Dir, err = e.app.Getwd(); err != nil {
				return err
			}
		}
		if opts.Resolver, err = cfg.ProjectResolver(); err != nil {
			return errKind(ErrKindConfig, err)
		}
		if opts.Redact, err = outputRedactor(cfg); err != nil {
			return err
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		h, err := handoff.Collect(cmd.Context(), st, opts)
		if err != nil {
			return handoffError(err)
		}
		if o.format.IsJSON() {
			return o.object(handoffJSON(h))
		}
		doc, err := h.Markdown(maxBytes, cfg.Location())
		if err != nil {
			return handoffError(err)
		}
		if !toFile {
			_, err = io.WriteString(o.w, doc)
			return err
		}
		tenantDir := ""
		if h.TenantChosen {
			tenantDir = h.Tenant
		}
		file := outFile
		if save {
			file = filepath.Join(filepath.Dir(cfg.DB), "handoff", handoffDirName(h.Project, tenantDir), handoffFile)
		}
		if !filepath.IsAbs(file) {
			wd, err := e.app.Getwd()
			if err != nil {
				return err
			}
			file = filepath.Join(wd, file)
		}
		if err := checkHandoffTarget(cmd.Context(), file); err != nil {
			return err
		}
		if err := writeHandoff(file, doc); err != nil {
			return err
		}
		if save {
			// The folders may be older than this run, with other rights.
			for _, dir := range []string{filepath.Dir(file), filepath.Dir(filepath.Dir(file))} {
				if err := os.Chmod(dir, 0o700); err != nil {
					return err
				}
			}
		}
		if _, err := fmt.Fprintln(o.w, file); err != nil || harness == "" {
			return err
		}
		_, err = fmt.Fprintf(o.w, "\n%s", handoffWiring(harness, file))
		return err
	})
	of.register(c)
	f := c.Flags()
	f.StringVar(&tenant, "tenant", "", "only the sessions of this tenant; required when the project has several")
	f.IntVar(&sessions, "sessions", handoff.DefaultRecent, "how many of the latest sessions to look at")
	f.IntVar(&maxBytes, "max-bytes", handoff.DefaultMaxBytes, "upper limit of the Markdown in bytes")
	f.BoolVar(&includeUser, "include-user", false, "include memory files of type user (notes about the person)")
	f.BoolVar(&save, "save", false, "write to handoff/<project>/AGENTS.md next to the archive and print the path")
	f.StringVar(&outFile, "out", "", "write to this file and print the path; in a git repository only if git ignores it")
	f.StringVar(&harness, "harness", "", "with --save or --out: print the lines that make crush, opencode, vibe or claude read the file")
	return c
}
