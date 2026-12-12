//go:build !unix

package serve

import "net"

// listenPrivate creates the socket; ListenUnix sets its mode right after.
func listenPrivate(path string) (net.Listener, error) { return net.Listen("unix", path) }
