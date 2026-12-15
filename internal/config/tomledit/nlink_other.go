//go:build !unix

package tomledit

import "os"

// linkCount returns 1 where hard links cannot be counted.
func linkCount(os.FileInfo) uint64 { return 1 }
