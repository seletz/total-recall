//go:build unix

package tomledit

import (
	"os"
	"syscall"
)

// linkCount returns the number of hard links of the file.
func linkCount(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Nlink)
	}
	return 1
}
