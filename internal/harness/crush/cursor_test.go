package crush

import "testing"

func TestCursorPacking(t *testing.T) {
	tests := []struct {
		cursor    int64
		msg, file int64
	}{
		{0, 0, 0},
		{17, 17, 0}, // a cursor from before #455: message rowid alone
		{packCursor(0, 0), 0, 0},
		{packCursor(6, 3), 6, 3},
		{packCursor(cursorMask, cursorMask), cursorMask, cursorMask},
	}
	for _, tt := range tests {
		m, f := unpackCursor(tt.cursor)
		if m != tt.msg || f != tt.file {
			t.Errorf("unpackCursor(%d) = %d, %d; want %d, %d", tt.cursor, m, f, tt.msg, tt.file)
		}
	}
	if a, b := packCursor(5, 9), packCursor(6, 0); a >= b {
		t.Errorf("cursor not monotonic in the message: %d >= %d", a, b)
	}
	if a, b := packCursor(5, 9), packCursor(5, 10); a >= b {
		t.Errorf("cursor not monotonic in the file: %d >= %d", a, b)
	}
}
