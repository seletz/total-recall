package activity

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/seletz/total-recall/internal/tui/tuitest"
)

// probe wraps the view in a test program so a test waits for the state
// it needs, never for painted output: the renderer skips frames under
// load and paints only the cells that changed since the last painted
// one, so a text on screen is no reliable signal (#485).
type probe struct {
	Model
	st *probeState
}

type probeState struct {
	gate    tuitest.Gate
	mu      sync.Mutex
	keys    int  // key presses handled
	settled bool // the wanted window is shown and no query is pending
	loaded  bool // a window has been shown
	loading int  // states rendering "loading" after the first window
}

func newProbe(m Model) probe { return probe{Model: m, st: &probeState{}} }

// Update records, after every message, the keys handled, whether the
// view has settled, and whether it renders a loading state once a window
// was shown: that checks every state the program passes through, not
// only the ones the renderer happened to paint.
func (p probe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := p.Model.Update(msg)
	p.Model = m.(Model)
	frame := strings.ToLower(tuitest.Frame(p.Model))
	p.st.mu.Lock()
	if _, ok := msg.(tea.KeyPressMsg); ok {
		p.st.keys++
	}
	if p.st.loaded && strings.Contains(frame, "loading") {
		p.st.loading++
	}
	p.st.settled = p.pending == nil && p.shown.loaded && p.shown.span == p.span
	p.st.loaded = p.st.loaded || p.shown.loaded
	p.st.mu.Unlock()
	p.st.gate.Notify()
	return p, cmd
}

// wait blocks until keys key presses have been handled and the view has
// settled on the window they ask for.
func (s *probeState) wait(t *testing.T, keys int) {
	t.Helper()
	s.gate.Wait(t, fmt.Sprintf("activity to settle after %d keys", keys), func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.keys >= keys && s.settled
	})
}

// loadingStates is the number of states that rendered a loading state
// after the first window was shown.
func (s *probeState) loadingStates() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loading
}
