package cli

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/seletz/total-recall/internal/config"
	"github.com/seletz/total-recall/internal/store"
)

// tempCount counts the temporary directories of the archive that are no
// project, and their sessions.
type tempCount struct{ paths, sessions int }

// tempHint counts them for doctor. Like setupHints it does not depend on
// the archive: a missing or outdated one counts nothing.
func tempHint(ctx context.Context, cfg *config.Config) (tempCount, error) {
	var c tempCount
	if _, err := os.Stat(cfg.DB); err != nil {
		return c, nil
	}
	res, err := cfg.ProjectResolver()
	if err != nil {
		return c, nil // reported as a config problem already
	}
	st, err := store.OpenReadOnly(cfg.DB, store.WithLocation(cfg.Location()))
	if err != nil {
		return c, nil
	}
	defer func() { _ = st.Close() }()
	if st.MigrationPending() {
		return c, nil
	}
	keys, err := st.ProjectKeys(ctx)
	if err != nil {
		return c, err
	}
	for _, k := range keys {
		if res.Key(k.Key, k.Dir, k.Remote) == "" {
			c.paths++
			c.sessions += k.Sessions
		}
	}
	return c, nil
}

func writeTempHint(w io.Writer, c tempCount) {
	verb := "belong"
	if c.sessions == 1 {
		verb = "belongs"
	}
	dirs := "temporary directories"
	if c.paths == 1 {
		dirs = "temporary directory"
	}
	_, _ = fmt.Fprintf(w, "hint: %s in %d %s %s to no project (temp_dirs; see `total-recall config projects`)\n\n",
		plural(c.sessions, "session"), c.paths, dirs, verb)
}
