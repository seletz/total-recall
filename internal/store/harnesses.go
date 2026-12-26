package store

import (
	"context"
	"fmt"
)

// Harnesses are the harnesses of the archive's sessions, sorted; empty
// without sessions.
func (s *Store) Harnesses(ctx context.Context) ([]string, error) {
	rows, err := s.db().QueryContext(ctx, "SELECT DISTINCT harness FROM sessions ORDER BY harness")
	if err != nil {
		return nil, fmt.Errorf("store: harnesses: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, fmt.Errorf("store: harnesses: %w", err)
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
