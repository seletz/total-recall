package report

import (
	"fmt"
	"math"
)

// Clock renders seconds of work time as H:MM. It cuts off to whole
// minutes, as total-recall stats --worktime does, so both show the same
// minute.
func Clock(seconds int64) string {
	m := max(seconds, 0) / 60
	return fmt.Sprintf("%d:%02d", m/60, m%60)
}

// ClockHours is Clock of a work time summed as hours: it goes back to
// whole seconds first, so float error does not cost a minute.
func ClockHours(hours float64) string {
	return Clock(int64(math.Round(hours * 3600)))
}
