package star

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/seletz/total-recall/internal/model"
)

// Unknown is what the star stores for a value outside the value set of its
// column, e.g. a kind that a newer total-recall writes.
const Unknown = "unknown"

// valueSet is the closed value set of one archive column as ingest writes
// it ("" stands for NULL). models/staging/stg_event.sql maps the same
// lists, tests/accepted_values.sql accepts them plus Unknown; a test keeps
// all three in step with internal/model.
type valueSet struct {
	Column string
	Values []string
}

var valueSets = []valueSet{
	{"actor", []string{string(model.ActorHuman), string(model.ActorAgent), string(model.ActorPeer), string(model.ActorAutomation), string(model.ActorTool), ""}},
	{"input_kind", []string{string(model.InputTyped), string(model.InputPasted), string(model.InputBash), string(model.InputRemote), ""}},
	{"kind", []string{string(model.KindMessage), string(model.KindToolUse), string(model.KindToolResult), string(model.KindSystem), string(model.KindMeta)}},
}

// UnknownValue is a value of the archive outside its column's value set:
// its events are loaded with Unknown in that column.
type UnknownValue struct {
	Column string `json:"column"`
	Value  string `json:"value"`
	Events int    `json:"events"`
}

// String is the warning of the build output.
func (u UnknownValue) String() string {
	return fmt.Sprintf("%d events with %s %q, loaded as %s", u.Events, u.Column, u.Value, Unknown)
}

// unknownValues lists the values outside the value sets among the new
// events of the archive (seq > from, read with SQLite: readArchive), by
// column and value. One pass over the new events: the rows with a value
// outside any set, grouped by the three columns, then split by column.
func unknownValues(ctx context.Context, q querier, from int64) ([]UnknownValue, error) {
	cols := make([]string, len(valueSets))
	var outside []string
	for i, s := range valueSets {
		quoted := make([]string, len(s.Values))
		for j, v := range s.Values {
			quoted[j] = "'" + sqlText(v) + "'"
		}
		cols[i] = "COALESCE(" + s.Column + ", '')"
		outside = append(outside, cols[i]+" NOT IN ("+strings.Join(quoted, ", ")+")")
	}
	query := fmt.Sprintf(`SELECT %s, count(*) FROM events
WHERE seq > ? AND julianday(ts) IS NOT NULL AND (%s)
GROUP BY %s`, strings.Join(cols, ", "), strings.Join(outside, " OR "), strings.Join(cols, ", "))
	rows, err := q.QueryContext(ctx, query, from)
	if err != nil {
		return nil, fmt.Errorf("unknown values: %w", err)
	}
	defer func() { _ = rows.Close() }()
	counts := map[[2]string]int{}
	for rows.Next() {
		vals := make([]string, len(valueSets))
		var n int
		dest := make([]any, 0, len(vals)+1)
		for i := range vals {
			dest = append(dest, &vals[i])
		}
		if err := rows.Scan(append(dest, &n)...); err != nil {
			return nil, fmt.Errorf("unknown values: %w", err)
		}
		for i, s := range valueSets {
			if !slices.Contains(s.Values, vals[i]) {
				counts[[2]string{s.Column, vals[i]}] += n
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("unknown values: %w", err)
	}
	var out []UnknownValue
	for _, s := range valueSets {
		var vals []string
		for k := range counts {
			if k[0] == s.Column {
				vals = append(vals, k[1])
			}
		}
		slices.Sort(vals)
		for _, v := range vals {
			out = append(out, UnknownValue{Column: s.Column, Value: v, Events: counts[[2]string{s.Column, v}]})
		}
	}
	return out, nil
}

// querier runs queries that return rows.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}
