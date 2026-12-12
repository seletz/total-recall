package serve

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// TCP (#528): only by configuration, serve also listens on a loopback
// address. Every request there needs the token ("Authorization: Bearer
// <token>", compared in constant time as SHA-256 like the receiver of
// the live sync) and a Host header that names the listening address
// itself, so a web page in a browser cannot reach the API through a name
// that resolves to 127.0.0.1 (DNS rebinding).

// LoopbackAddr checks that addr ("host:port") is a loopback address
// (127.0.0.0/8, ::1 or localhost) with a port; serve never listens on
// another interface.
func LoopbackAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return fmt.Errorf("serve: listen %q: want host:port, e.g. 127.0.0.1:8788", addr)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("serve: listen %q: only a loopback address (127.0.0.1, ::1, localhost); the API is for this machine", addr)
}

// AllowedHosts returns the Host headers a request to the listener at
// addr (as bound, "127.0.0.1:8788") may carry: the address itself and
// localhost with the same port.
func AllowedHosts(addr string) []string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return []string{addr}
	}
	return []string{net.JoinHostPort(host, port), net.JoinHostPort("localhost", port)}
}

// Guard protects a handler on TCP: the Host header must be one of hosts
// (else forbidden) and the bearer token token (else unauthorized),
// compared as SHA-256 in constant time. Health needs the token too.
func (s *Server) Guard(next http.Handler, token string, hosts []string) http.Handler {
	want := sha256.Sum256([]byte(token))
	allowed := map[string]bool{}
	for _, h := range hosts {
		allowed[strings.ToLower(h)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[strings.ToLower(r.Host)] {
			s.fail(w, r, errorf(KindForbidden, "host %q is not allowed; use %s", r.Host, hosts[0]))
			return
		}
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		got := sha256.Sum256([]byte(strings.TrimSpace(tok)))
		if !ok || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="total-recall"`)
			s.fail(w, r, errorf(KindUnauthorized, "missing or wrong token (Authorization: Bearer <token from serve.token_file>)"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
