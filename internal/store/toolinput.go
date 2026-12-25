package store

import (
	"context"
	"fmt"
)

// ToolUses calls fn for every tool call of the harness in insertion order,
// with its raw record when there is one. It stops at the first error fn
// returns.
func (s *Store) ToolUses(ctx context.Context, harness string, fn func(ToolCall) error) error {
	rows, err := s.db().QueryContext(ctx, `SELECT e.id, e.session_id, COALESCE(e.text, ''), e.raw
		FROM events e JOIN sessions s ON s.id = e.session_id
		WHERE s.harness = ? AND e.kind = 'tool_use' ORDER BY e.seq`, harness)
	if err != nil {
		return fmt.Errorf("store: tool uses: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var c ToolCall
		var raw []byte
		if err := rows.Scan(&c.ID, &c.SessionID, &c.Text, &raw); err != nil {
			return fmt.Errorf("store: tool uses: %w", err)
		}
		if len(raw) > 0 {
			if c.Raw, err = rawText(raw); err != nil {
				return fmt.Errorf("store: tool uses: %s: %w", c.ID, err)
			}
		}
		if err := fn(c); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: tool uses: %w", err)
	}
	return nil
}

// TextChange sets the text of one event.
type TextChange struct{ ID, Text string }

// SetEventTexts applies the changes in one transaction; the full-text index
// and the change tracking follow. It is used by reindex --tool-input.
func (s *Store) SetEventTexts(ctx context.Context, changes []TextChange) error {
	if s.readOnly {
		return fmt.Errorf("store: read-only")
	}
	if len(changes) == 0 {
		return nil
	}
	tx, err := s.db().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `UPDATE events SET text = ? WHERE id = ? AND text IS NOT ?`)
	if err != nil {
		return fmt.Errorf("store: prepare: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	for _, c := range changes {
		if _, err := stmt.ExecContext(ctx, c.Text, c.ID, c.Text); err != nil {
			return fmt.Errorf("store: set event text %s: %w", c.ID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit: %w", err)
	}
	return nil
}
