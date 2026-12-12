package serve

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"time"
)

// maxSocketPath is the longest path of a Unix socket every platform
// accepts (sun_path is 104 bytes on macOS, 108 on Linux, with the NUL).
const maxSocketPath = 103

// ListenUnix listens on the Unix socket path with mode 0600, so only the
// owner can connect. The parent directory is created (0700) if missing. A
// socket left behind by a server that is gone is removed; one that still
// answers means serve runs already, an error, as is any other file at
// path. Closing the listener removes the socket.
func ListenUnix(path string) (net.Listener, error) {
	if len(path) > maxSocketPath {
		return nil, fmt.Errorf("serve: socket path %s is %d bytes, longer than the %d a Unix socket allows; choose a shorter one ([serve] socket or --socket)", path, len(path), maxSocketPath)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("serve: %w", err)
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&fs.ModeSocket == 0 {
			return nil, fmt.Errorf("serve: %s exists and is no socket; remove it or choose another path", path)
		}
		if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
			_ = c.Close()
			return nil, fmt.Errorf("serve: %s answers: serve runs already", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("serve: remove the stale socket: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("serve: %w", err)
	}
	ln, err := listenPrivate(path)
	if err != nil {
		return nil, fmt.Errorf("serve: %w", err)
	}
	// The umask already gave 0600 where there is one; make sure.
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("serve: %w", err)
	}
	return ln, nil
}
