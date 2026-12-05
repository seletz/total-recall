package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/seletz/total-recall/internal/harness/cowork"
)

// coworkDataCheck is the setup line "data cowork": whether Claude
// Desktop's sessions directory is where harness.cowork.dir says, and how
// many of its sessions have a local transcript (#499). Newer sessions ran
// in the cloud and have none; that is no error, only a hint.
func coworkDataCheck(opts SetupEnv) Check {
	dir := opts.Config.Harness.Cowork.Dir
	shown := tildeHome(dir, opts.Home)
	c := Check{Name: "data cowork"}
	fi, err := os.Stat(dir)
	switch {
	case dir == "" || errors.Is(err, fs.ErrNotExist):
		c.OK, c.Warn, c.Text = true, true, shown+" not found; is Claude Desktop installed and dir right?"
		return c
	case err != nil:
		c.Text = shown + ": " + err.Error()
		return c
	case !fi.IsDir():
		c.Text = shown + " is not a directory"
		return c
	}
	sessions, local, err := cowork.New(dir).Count()
	if err != nil {
		c.Text = shown + ": " + err.Error()
		return c
	}
	noun := "sessions"
	if sessions == 1 {
		noun = "session"
	}
	c.OK = true
	if local == 0 {
		c.Warn = true
		c.Text = fmt.Sprintf("%s: %d %s, none with a local transcript (newer Cowork sessions run in the cloud)", shown, sessions, noun)
		return c
	}
	c.Text = fmt.Sprintf("%s: %d %s, %d with a local transcript", shown, sessions, noun, local)
	return c
}
