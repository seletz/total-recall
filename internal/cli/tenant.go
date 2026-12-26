package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/logfile"
	"github.com/seletz/total-recall/internal/ops"
	"github.com/seletz/total-recall/internal/store"
	"github.com/seletz/total-recall/internal/tenant"
)

// TenantListJSON is the output of `tenant list --json`.
type TenantListJSON struct {
	// Tenants are the configured tenants and those with sessions (set by
	// hand to a name the config does not know), by name.
	Tenants []TenantJSON `json:"tenants"`
	// Review counts the sessions on the review list, Unassigned those not
	// assigned at all, Sessions every session; the tenants, Review and
	// Unassigned add up to Sessions.
	Review     int64 `json:"review"`
	Unassigned int64 `json:"unassigned"`
	Sessions   int64 `json:"sessions"`
}

// TenantJSON is one tenant of `tenant list --json`.
type TenantJSON struct {
	Name     string `json:"name"`
	Sessions int64  `json:"sessions"`
	// Configured: a [[tenant]] rule or a tenant of [[account]] names it.
	Configured bool `json:"configured"`
}

// TenantStateJSON is the tenant assignment of a session.
type TenantStateJSON struct {
	Tenant           NullString `json:"tenant"`
	TenantSource     NullString `json:"tenant_source"`
	ReviewReason     NullString `json:"review_reason"`
	ReviewCandidates []string   `json:"review_candidates"`
}

// TenantChangeJSON is the output of `tenant set|unset --json`: the
// assignment after the change and Before it.
type TenantChangeJSON struct {
	SessionID string `json:"session_id"`
	TenantStateJSON
	Before TenantStateJSON `json:"before"`
}

// TenantRecomputeJSON is the output of `tenant recompute --json`.
type TenantRecomputeJSON struct {
	// Configured is false without any [[tenant]] rule or tenant in
	// [[account]]: the recompute then takes every assignment back that is
	// not manual.
	Configured bool `json:"configured"`
	// Checked sessions were resolved, Changed of them got another
	// assignment, Manual were left alone (set by hand).
	Checked int `json:"checked"`
	Changed int `json:"changed"`
	Manual  int `json:"manual"`
	// MemoryChecked and MemoryChanged count the projects with memory.
	MemoryChecked int `json:"memory_checked"`
	MemoryChanged int `json:"memory_changed"`
}

func tenantState(s store.SessionInfo) TenantStateJSON {
	return TenantStateJSON{Tenant: NullString(s.Tenant), TenantSource: NullString(s.TenantSource),
		ReviewReason: NullString(s.TenantReview), ReviewCandidates: append([]string{}, s.TenantCandidates...)}
}

// configuredTenants are the tenant names of the config: the rules and the
// tenants of [[account]].
func configuredTenants(cfg *config.Config) []string {
	var out []string
	for _, t := range cfg.Tenants {
		out = append(out, t.Name)
	}
	for _, a := range cfg.AccountEntries {
		if a.Tenant != "" {
			out = append(out, a.Tenant)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (e *env) tenantCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "tenant",
		Short: "Tenants of the sessions: list, review list, assign by hand, recompute",
		Long: `Every session can belong to a tenant: a [[tenant]] rule assigns it (by
repository path, remote URL or project), else the tenant of the login
([[account]] tenant). Rules of several tenants make a session ambiguous, no
rule and no login tenant leave it without a match: both go on the review
list. A manual assignment wins over everything and stays until unset.
Without any tenant in the config nothing is assigned.

  tenant list               tenants with their sessions, the review list
  tenant review             the sessions on the review list, with reason
                            and candidates
  tenant set SESSION NAME   assign a session by hand
  tenant unset SESSION      drop the manual assignment, back to the rules
  tenant recompute          assign every session again with the current
                            config (never touches a manual assignment)`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.AddCommand(e.tenantListCmd(), e.tenantReviewCmd(), e.tenantSetCmd(), e.tenantUnsetCmd(), e.tenantRecomputeCmd())
	return c
}

func (e *env) tenantListCmd() *cobra.Command {
	var of outputFlags
	c := &cobra.Command{
		Use:   "list",
		Short: "Tenants with their number of sessions, and the review list",
		Args:  usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		counts, err := st.TenantCounts(cmd.Context())
		if err != nil {
			return err
		}
		out := TenantListJSON{Tenants: []TenantJSON{}, Review: counts.Review, Unassigned: counts.Unassigned}
		have := map[string]int64{}
		for _, t := range counts.Tenants {
			have[t.Name] = t.Sessions
			out.Sessions += t.Sessions
		}
		out.Sessions += counts.Review + counts.Unassigned
		names := configuredTenants(cfg)
		configured := map[string]bool{}
		for _, n := range names {
			configured[n] = true
		}
		for n := range have {
			if !configured[n] {
				names = append(names, n)
			}
		}
		slices.Sort(names)
		for _, n := range names {
			out.Tenants = append(out.Tenants, TenantJSON{Name: n, Sessions: have[n], Configured: configured[n]})
		}
		if o.format.IsJSON() {
			return o.object(out)
		}
		rows := make([][]string, 0, len(out.Tenants)+3)
		for _, t := range out.Tenants {
			note := ""
			if !t.Configured {
				note = "set by hand, not in the config"
			}
			rows = append(rows, []string{t.Name, strconv.FormatInt(t.Sessions, 10), note})
		}
		rows = append(rows, []string{store.TenantReviewKey, strconv.FormatInt(out.Review, 10), "tenant review lists them"})
		if out.Unassigned > 0 {
			rows = append(rows, []string{store.TenantNoneKey, strconv.FormatInt(out.Unassigned, 10), "not assigned yet"})
		}
		rows = append(rows, []string{"total", strconv.FormatInt(out.Sessions, 10), ""})
		if !cfg.HasTenants() {
			_, _ = fmt.Fprintln(o.errw, "no tenants configured ([[tenant]] or tenant in [[account]]): nothing is assigned")
		}
		return o.table([]string{"TENANT", "SESSIONS", ""}, rows)
	})
	of.register(c)
	return c
}

func (e *env) tenantReviewCmd() *cobra.Command {
	var of outputFlags
	var reason string
	c := &cobra.Command{
		Use:   "review",
		Short: "Sessions on the review list: no tenant, with the reason and the candidates",
		Long: `Lists the sessions without a tenant, newest first, with the reason:
ambiguous (rules of several tenants match; CANDIDATES are their tenants)
or no_match (no rule matches and the login names no tenant). Assign one
with tenant set SESSION NAME. Subagent sessions are included.`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		switch reason {
		case "", string(tenant.ReasonAmbiguous), string(tenant.ReasonNoMatch):
		default:
			return usagef("--reason must be ambiguous or no_match, got %q", reason)
		}
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		accounts, err := e.accountResolver(cfg)
		if err != nil {
			return err
		}
		st, err := e.openRead(cfg)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		list, err := st.Sessions(cmd.Context(), store.SessionFilter{Review: true})
		if err != nil {
			return err
		}
		if reason != "" {
			list = slices.DeleteFunc(list, func(s store.SessionInfo) bool { return s.TenantReview != reason })
		}
		if o.format.IsJSON() {
			out := make([]SessionJSON, 0, len(list))
			for _, s := range list {
				out = append(out, sessionJSON(s, accounts))
			}
			return writeList(o, out)
		}
		loc := cfg.Location()
		rows := make([][]string, 0, len(list))
		for _, s := range list {
			rows = append(rows, []string{startCell(s.StartedAt, loc), shortID(s.Session), s.ListName(), shortRepo(s.Repo()),
				s.TenantReview, strings.Join(s.TenantCandidates, ", ")})
		}
		return o.table([]string{"START", "ID", "NAME", "REPO", "REASON", "CANDIDATES"}, rows)
	})
	of.register(c)
	c.Flags().StringVar(&reason, "reason", "", "only this reason: ambiguous or no_match")
	return c
}

// tenantWrite opens the archive for writing, finds the session ref and
// runs fn on it; it reports the assignment before and after. A note fn
// returns replaces the "was" part: nothing changed, the note says why.
func (e *env) tenantWrite(cmd *cobra.Command, o *output, ref string, fn func(cfg *config.Config, st *store.Store, s store.SessionInfo) (string, error)) error {
	cfg, err := e.loadConfig()
	if err != nil {
		return err
	}
	log := logfile.New(cfg.LogPath(), e.app.Now)
	st, err := ops.OpenWrite(cfg, log)
	if err != nil {
		return errKind(ErrKindDB, err)
	}
	defer func() { _ = st.Close() }()
	before, err := st.FindSession(cmd.Context(), ref)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return errKind(ErrKindNotFound, fmt.Errorf("no session %q", ref))
	case errors.Is(err, store.ErrAmbiguous):
		return errKind(ErrKindAmbiguous, fmt.Errorf("%q matches several sessions; give more of the ID", ref))
	case err != nil:
		return err
	}
	note, err := fn(cfg, st, before)
	if err != nil {
		return err
	}
	after, err := st.FindSession(cmd.Context(), before.ID)
	if err != nil {
		return err
	}
	out := TenantChangeJSON{SessionID: after.ID, TenantStateJSON: tenantState(after), Before: tenantState(before)}
	if o.format.IsJSON() {
		if note != "" {
			_, _ = fmt.Fprintf(o.errw, "%s: %s\n", after.ID, note)
		}
		return o.object(out)
	}
	if note != "" {
		_, err = fmt.Fprintf(o.w, "%s: %s (%s)\n", after.ID, note, tenantLabel(after))
		return err
	}
	_, err = fmt.Fprintf(o.w, "%s: %s (was %s)\n", after.ID, tenantLabel(after), tenantLabel(before))
	return err
}

// tenantLabel describes an assignment in one line.
func tenantLabel(s store.SessionInfo) string {
	switch {
	case s.Tenant != "":
		return s.Tenant + " (" + s.TenantSource + ")"
	case s.TenantReview != "":
		l := "review: " + s.TenantReview
		if len(s.TenantCandidates) > 0 {
			l += " (" + strings.Join(s.TenantCandidates, ", ") + ")"
		}
		return l
	}
	return "not assigned"
}

func (e *env) tenantSetCmd() *cobra.Command {
	var of outputFlags
	c := &cobra.Command{
		Use:   "set SESSION NAME",
		Short: "Assign a session to a tenant by hand (stays until tenant unset)",
		Long: `Assigns the session (full ID, native ID or a unique prefix) to the tenant
NAME by hand: tenant_source manual, off the review list. No ingest and no
recompute changes it; tenant unset gives it back to the rules. NAME is
letters, digits, '.', '_' and '-'; a name the config does not know is
allowed, with a warning. The reader of the old tenant (or of the review
list) gets an exit record.`,
		Args: usageArgs(cobra.ExactArgs(2)),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, args []string, o *output) error {
		name := args[1]
		if err := tenant.ValidName(name); err != nil {
			return usagef("%v", err)
		}
		return e.tenantWrite(cmd, o, args[0], func(cfg *config.Config, st *store.Store, s store.SessionInfo) (string, error) {
			if !slices.Contains(configuredTenants(cfg), name) {
				_, _ = fmt.Fprintf(o.errw, "warning: tenant %q is not configured ([[tenant]] or tenant in [[account]])\n", name)
			}
			return "", st.SetTenant(cmd.Context(), s.ID, name)
		})
	})
	of.register(c)
	return c
}

func (e *env) tenantUnsetCmd() *cobra.Command {
	var of outputFlags
	c := &cobra.Command{
		Use:   "unset SESSION",
		Short: "Drop the manual assignment of a session; the rules assign it again",
		Args:  usageArgs(cobra.ExactArgs(1)),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, args []string, o *output) error {
		return e.tenantWrite(cmd, o, args[0], func(cfg *config.Config, st *store.Store, s store.SessionInfo) (string, error) {
			if s.TenantSource != string(tenant.SourceManual) {
				return "no manual assignment, nothing to unset", nil
			}
			if err := st.UnsetTenant(cmd.Context(), s.ID); err != nil {
				return "", err
			}
			assign, err := ops.TenantAssigner(cfg)
			if err != nil {
				return "", errKind(ErrKindConfig, err)
			}
			if assign == nil {
				return "", nil
			}
			rev, err := st.Revision(cmd.Context())
			if err != nil {
				return "", err
			}
			_, err = st.AssignTenants(cmd.Context(), store.TenantScope{Since: rev.Revision}, assign)
			return "", err
		})
	})
	of.register(c)
	return c
}

func (e *env) tenantRecomputeCmd() *cobra.Command {
	var of outputFlags
	c := &cobra.Command{
		Use:   "recompute",
		Short: "Assign every session and project memory again with the current config (manual assignments stay)",
		Long: `Resolves the tenant of every session and of every project memory again with the current [[tenant]]
rules and [[account]] tenants and writes what changed; repeated with the
same config it changes nothing. Manual assignments stay, as do sessions a
central archive received from another host (that host assigns them).
Without any tenant in the config it takes back every assignment that is
not manual. Needed after a change of the rules: an ingest assigns only
the sessions it writes and those not assigned yet (and every project
memory).`,
		Args: usageArgs(cobra.NoArgs),
	}
	c.RunE = e.readRun(&of, func(cmd *cobra.Command, _ []string, o *output) error {
		cfg, err := e.loadConfig()
		if err != nil {
			return err
		}
		assign, err := ops.TenantAssigner(cfg)
		if err != nil {
			return errKind(ErrKindConfig, err)
		}
		out := TenantRecomputeJSON{Configured: assign != nil}
		if assign == nil {
			assign = func(store.TenantInput) store.TenantAssignment { return store.TenantAssignment{} }
		}
		log := logfile.New(cfg.LogPath(), e.app.Now)
		st, err := ops.OpenWrite(cfg, log)
		if err != nil {
			return errKind(ErrKindDB, err)
		}
		defer func() { _ = st.Close() }()
		res, err := st.AssignTenants(cmd.Context(), store.TenantScope{All: true}, assign)
		if err != nil {
			return err
		}
		mem, err := st.AssignMemoryTenants(cmd.Context(), assign)
		if err != nil {
			return err
		}
		out.Checked, out.Changed, out.Manual = res.Checked, res.Changed, res.Manual
		out.MemoryChecked, out.MemoryChanged = mem.Checked, mem.Changed
		if o.format.IsJSON() {
			return o.object(out)
		}
		if !out.Configured {
			_, _ = fmt.Fprintln(o.w, "no tenants configured ([[tenant]] or tenant in [[account]]): assignments other than manual taken back")
		}
		_, err = fmt.Fprintf(o.w, "%d sessions checked, %d changed, %d manual left alone\n%d memory projects checked, %d changed\n",
			out.Checked, out.Changed, out.Manual, out.MemoryChecked, out.MemoryChanged)
		return err
	})
	of.register(c)
	return c
}
