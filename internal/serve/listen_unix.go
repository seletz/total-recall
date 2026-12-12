//go:build unix

package serve

import (
	"net"
	"sync"
	"syscall"
)

// umaskMu serializes the umask change, which is process-wide.
var umaskMu sync.Mutex

// listenPrivate creates the socket with umask 0177, so it is 0600 from
// the start: no other user can connect between bind and chmod.
func listenPrivate(path string) (net.Listener, error) {
	umaskMu.Lock()
	defer umaskMu.Unlock()
	old := syscall.Umask(0o177)
	defer syscall.Umask(old)
	return net.Listen("unix", path)
}
