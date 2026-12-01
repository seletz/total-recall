package crush

// The cursor of a Crush database holds two positions (#455): the rowid of
// the next message and the rowid of the next file version. They are packed
// into the int64 that ingest stores: bit 62 marks the packed form, bits
// 31–61 hold the message, bits 0–30 the file. A cursor without bit 62 is
// one of a version before files were read: a message rowid alone, the
// files start at 0.
const (
	cursorPacked = int64(1) << 62
	cursorBits   = 31
	cursorMask   = int64(1)<<cursorBits - 1
)

// packCursor packs the next message and the next file.
func packCursor(msg, file int64) int64 {
	return cursorPacked | (msg&cursorMask)<<cursorBits | file&cursorMask
}

// unpackCursor splits a cursor into the next message and the next file.
func unpackCursor(c int64) (msg, file int64) {
	if c&cursorPacked == 0 {
		return c, 0
	}
	c &^= cursorPacked
	return c >> cursorBits, c & cursorMask
}
