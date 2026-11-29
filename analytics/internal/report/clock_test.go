package report

import "testing"

// TestClock: work time shows whole minutes, cut off like total-recall
// stats --worktime (FormatSpan), never rounded up.
func TestClock(t *testing.T) {
	for _, tc := range []struct {
		seconds int64
		want    string
	}{
		{0, "0:00"},
		{59, "0:00"},
		{60, "0:01"},
		{29*60 + 59, "0:29"},
		{29*60 + 30, "0:29"},
		{3599, "0:59"},
		{3600, "1:00"},
		{7199, "1:59"},
		{21*3600 + 33*60 + 45, "21:33"},
		{192*3600 + 4*60, "192:04"},
	} {
		if got := Clock(tc.seconds); got != tc.want {
			t.Errorf("Clock(%d) = %q, want %q", tc.seconds, got, tc.want)
		}
	}
}

// TestClockHours: the TUI sums hours as floats; ClockHours gives the same
// text as Clock of the seconds, despite float error.
func TestClockHours(t *testing.T) {
	for _, s := range []int64{0, 59, 60, 3599, 3600, 7199, 77625, 691440, 1} {
		var sum float64
		// sum in parts, as the table does
		for _, p := range []int64{s / 3, s / 3, s - 2*(s/3)} {
			sum += float64(p) / 3600
		}
		if got, want := ClockHours(sum), Clock(s); got != want {
			t.Errorf("ClockHours(%d s as %v h) = %q, want %q", s, sum, got, want)
		}
	}
}
