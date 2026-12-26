package ingest

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/seletz/total-recall/internal/dispatch"
	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

// dispatchIndex indexes the tool calls of the archive from..to for the
// recognition of inputs another session typed in.
func dispatchIndex(ctx context.Context, d Deps, from, to time.Time) (*dispatch.Index, error) {
	if d.Dispatch.Window < 0 {
		return dispatch.NewIndex(nil, d.Dispatch), nil
	}
	calls, err := d.Store.ToolCalls(ctx, from, to)
	if err != nil {
		return nil, err
	}
	in := make([]dispatch.Call, len(calls))
	for i, c := range calls {
		in[i] = dispatch.Call{Session: c.SessionID, TS: c.TS, Text: fullToolInput(d, c)}
	}
	return dispatch.NewIndex(in, d.Dispatch), nil
}

// sentByAnother reports whether the human message m was typed in by another
// session: its text is the argument of a recent tool call of another session
// (Sent), or it is the session's first prompt and the session was started
// and handed its prompt by another session (Spawned). The ingest and reindex
// --actors both decide with it, from stored data that no later record changes:
// the branch is the one of the message's own raw line where the adapter a
// knows it (harness.Brancher).
func sentByAnother(ix *dispatch.Index, a harness.Adapter, m store.UserMessage) bool {
	if ix.Sent(m.SessionID, m.TS, m.Text) {
		return true
	}
	if m.EarlierPrompt {
		return false
	}
	branch := m.GitBranch
	if br, ok := a.(harness.Brancher); ok {
		if b, known := br.Branch(toEvent(m)); known {
			branch = b
		}
	}
	return ix.Spawned(m.SessionID, m.TS, branch, m.Cwd)
}

// fullToolInput returns the argument text of a tool call: the stored text,
// or, where that was cut, the whole input from the raw line (the adapter of
// the call's harness knows where it is). A call whose raw line is missing
// keeps the cut text.
func fullToolInput(d Deps, c store.ToolCall) string {
	if c.Raw == "" {
		return c.Text
	}
	name, _, _ := strings.Cut(c.ID, ":")
	for _, a := range d.Adapters {
		if ti, ok := a.(harness.ToolInputer); ok && a.Name() == name {
			if full, ok := ti.ToolInput(model.Event{ID: c.ID, Raw: c.Raw}); ok {
				return full
			}
		}
	}
	return c.Text
}

// markDispatched sets the actor automation (and no input kind) on the human
// inputs, within the time range this run wrote and the window after it, that
// another session sent. It looks both ways: a new input may match an old
// call, a new call an old input, as the order of the files is arbitrary.
func (r *runner) markDispatched(ctx context.Context) {
	if r.deps.Dispatch.Window < 0 || r.hi.IsZero() {
		return
	}
	n, err := MarkDispatched(ctx, r.deps, r.lo, r.hi)
	r.sum.Dispatched += n
	if err != nil {
		r.fail("dispatch", err)
	}
}

// MarkDispatched sets the actor automation (and no input kind) on the
// human inputs from from to the window after to that another session
// sent, looking at the tool calls from the window before from on. It
// returns how many inputs it changed. The ingest calls it for the time
// range it wrote; a central archive calls it after an import, when the
// sending session and the receiving one came from different hosts.
func MarkDispatched(ctx context.Context, d Deps, from, to time.Time) (int, error) {
	if d.Dispatch.Window < 0 || to.IsZero() {
		return 0, nil
	}
	w := d.Dispatch.Window
	if w == 0 {
		w = dispatch.DefaultWindow
	}
	ix, err := dispatchIndex(ctx, d, from.Add(-w-dispatch.FunctionLookback), to.Add(w))
	if err != nil {
		return 0, err
	}
	total := 0
	for _, a := range d.Adapters {
		var changes []store.ActorChange
		err := d.Store.UserMessagesBetween(ctx, a.Name(), from, to.Add(w), func(m store.UserMessage) error {
			if m.Actor != model.ActorHuman {
				return nil
			}
			if sentByAnother(ix, a, m) {
				changes = append(changes, store.ActorChange{ID: m.ID, Actor: model.ActorAutomation})
			}
			return nil
		})
		if err == nil && len(changes) > 0 {
			var n int64
			n, err = d.Store.SetEventActors(ctx, changes)
			total += int(n)
		}
		if err != nil {
			return total, fmt.Errorf("%s: %w", a.Name(), err)
		}
	}
	return total, nil
}
