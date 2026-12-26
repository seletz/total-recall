package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/project"
	"github.com/seletz/total-recall/internal/store"
)

// DoctorSplitJSON is a remote URL whose sessions are counted as several
// projects. Rule is the [[project]] block that makes them one; it replaces
// the block of the project Extends, else (null) it is added.
type DoctorSplitJSON struct {
	Remote   string             `json:"remote"`
	Projects []SplitProjectJSON `json:"projects"`
	Extends  NullString         `json:"extends"`
	Rule     string             `json:"rule"`
}

// SplitProjectJSON is one of these projects with the paths it has.
type SplitProjectJSON struct {
	Name string   `json:"name"`
	Keys []string `json:"keys"`
}

// splitRemotes are the repositories of the archive counted as several
// projects. Like setupHints it says nothing without a readable archive.
func splitRemotes(ctx context.Context, cfg *config.Config) ([]project.Split, error) {
	if _, err := os.Stat(cfg.DB); err != nil {
		return nil, nil
	}
	res, err := cfg.ProjectResolver()
	if err != nil {
		return nil, nil // reported as a config problem already
	}
	st, err := store.OpenReadOnly(cfg.DB)
	if err != nil {
		return nil, nil
	}
	defer func() { _ = st.Close() }()
	if st.MigrationPending() {
		return nil, nil
	}
	cat, err := project.LoadCatalog(ctx, st, res, cfg.Home)
	if err != nil {
		return nil, err
	}
	return cat.Splits(), nil
}

func writeSplitRemotes(w io.Writer, splits []project.Split) {
	_, _ = fmt.Fprintln(w, "same remote URL under several projects (hint, no finding):")
	for _, s := range splits {
		names := make([]string, len(s.Projects))
		for i, p := range s.Projects {
			names[i] = p.Name
		}
		how := "add this to config.toml"
		if s.Extends != "" {
			how = fmt.Sprintf("replace the [[project]] %q in config.toml with this", s.Extends)
		}
		_, _ = fmt.Fprintf(w, "  %s: %s\n  to count them as one, %s:\n\n%s\n", s.Remote, strings.Join(names, ", "), how, s.Rule)
	}
}

func doctorSplitsJSON(splits []project.Split) []DoctorSplitJSON {
	out := make([]DoctorSplitJSON, len(splits))
	for i, s := range splits {
		out[i] = DoctorSplitJSON{Remote: s.Remote, Extends: NullString(s.Extends), Rule: s.Rule, Projects: []SplitProjectJSON{}}
		for _, p := range s.Projects {
			out[i].Projects = append(out[i].Projects, SplitProjectJSON(p))
		}
	}
	return out
}
