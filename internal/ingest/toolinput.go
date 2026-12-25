package ingest

import (
	"context"
	"time"

	"github.com/seletz/total-recall/internal/harness"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

// ToolInputSummary describes a ReindexToolInput run.
type ToolInputSummary struct {
	Examined  int // stored tool calls looked at
	Changed   int // calls whose text differs (written unless DryRun)
	Undecided int // calls whose arguments were cut and have no raw record
	DryRun    bool
	Duration  time.Duration
}

// ReindexToolInput recomputes the text of the stored tool calls of every
// adapter that implements harness.ToolTexter. With dryRun it only counts.
// It is idempotent.
func ReindexToolInput(ctx context.Context, d Deps, dryRun bool) (ToolInputSummary, error) {
	start := time.Now()
	sum := ToolInputSummary{DryRun: dryRun}
	for _, a := range d.Adapters {
		tt, ok := a.(harness.ToolTexter)
		if !ok {
			continue
		}
		var changes []store.TextChange
		err := d.Store.ToolUses(ctx, a.Name(), func(c store.ToolCall) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			sum.Examined++
			text, ok := tt.ToolText(model.Event{ID: c.ID, Text: c.Text, Raw: c.Raw})
			if !ok {
				sum.Undecided++
				return nil
			}
			if d.Redactor != nil {
				text = d.Redactor.Text(text)
			}
			if text != c.Text {
				sum.Changed++
				changes = append(changes, store.TextChange{ID: c.ID, Text: text})
			}
			return nil
		})
		if err != nil {
			return sum, err
		}
		if dryRun {
			continue
		}
		if err := d.Store.SetEventTexts(ctx, changes); err != nil {
			return sum, err
		}
	}
	sum.Duration = time.Since(start)
	return sum, nil
}
