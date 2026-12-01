package central

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/seletz/total-recall/internal/store"
)

// Errors of the hosts file operations.
var (
	ErrHostExists  = errors.New("central: the host is in the hosts file already")
	ErrHostUnknown = errors.New("central: the host is not in the hosts file")
	ErrInvalidHost = errors.New("central: invalid host name (1 to 63 letters, digits, '.', '_' or '-', starting with a letter or digit)")
)

// HostEntry is one host of the hosts file.
type HostEntry struct {
	Host string `json:"host"`
	// Hash is the SHA-256 of the token; the token itself is not kept.
	Hash string `json:"token_sha256"`
}

// NewToken returns a random host token: 32 bytes, base64url.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ListHosts returns the hosts of the file in file order; a missing file
// has none.
func ListHosts(path string) ([]HostEntry, error) {
	lines, err := readLines(path)
	if err != nil {
		return nil, err
	}
	if _, err := parseHosts(path, strings.NewReader(strings.Join(lines, "\n"))); err != nil {
		return nil, err
	}
	var out []HostEntry
	for _, l := range lines {
		if h, hash, ok := hostLine(l); ok {
			out = append(out, HostEntry{Host: h, Hash: hash})
		}
	}
	return out, nil
}

// AddHost adds host with a new token and returns the token: the only
// time it is shown.
func AddHost(path, host string) (string, error) {
	var tok string
	err := editHosts(path, func(lines []string) ([]string, error) {
		if !store.ValidHost(host) {
			return nil, ErrInvalidHost
		}
		if find(lines, host) >= 0 {
			return nil, fmt.Errorf("%w: %s", ErrHostExists, host)
		}
		var err error
		if tok, err = NewToken(); err != nil {
			return nil, err
		}
		return append(lines, host+" "+HashToken(tok)), nil
	})
	return tok, err
}

// RotateHost gives host a new token and returns it; the old one stops
// working with the next request.
func RotateHost(path, host string) (string, error) {
	var tok string
	err := editHosts(path, func(lines []string) ([]string, error) {
		i := find(lines, host)
		if i < 0 {
			return nil, fmt.Errorf("%w: %s", ErrHostUnknown, host)
		}
		var err error
		if tok, err = NewToken(); err != nil {
			return nil, err
		}
		lines[i] = host + " " + HashToken(tok)
		return lines, nil
	})
	return tok, err
}

// RemoveHost removes host: its token stops working with the next
// request. What it delivered stays in the central archive.
func RemoveHost(path, host string) error {
	return editHosts(path, func(lines []string) ([]string, error) {
		i := find(lines, host)
		if i < 0 {
			return nil, fmt.Errorf("%w: %s", ErrHostUnknown, host)
		}
		return append(lines[:i], lines[i+1:]...), nil
	})
}

// hostLine parses a line of the hosts file without its comment.
func hostLine(l string) (host, hash string, ok bool) {
	if i := strings.IndexByte(l, '#'); i >= 0 {
		l = l[:i]
	}
	fs := strings.Fields(l)
	if len(fs) != 2 {
		return "", "", false
	}
	return fs[0], strings.ToLower(fs[1]), true
}

func find(lines []string, host string) int {
	for i, l := range lines {
		if h, _, ok := hostLine(l); ok && h == host {
			return i
		}
	}
	return -1
}

func readLines(path string) ([]string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := strings.TrimSuffix(string(b), "\n")
	if s == "" {
		return nil, nil
	}
	return strings.Split(s, "\n"), nil
}

// editHosts changes the hosts file under an exclusive lock: read, check,
// change, check the result, write a temporary file with mode 0600 and
// rename it over the file (the receiver reads either version, never a
// part).
func editHosts(path string, change func([]string) ([]string, error)) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	lf, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = lf.Close() }()
	if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer func() { _ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN) }()
	lines, err := readLines(path)
	if err != nil {
		return err
	}
	if _, err := parseHosts(path, strings.NewReader(strings.Join(lines, "\n"))); err != nil {
		return err
	}
	lines, err = change(lines)
	if err != nil {
		return err
	}
	text := strings.Join(lines, "\n")
	if text != "" {
		text += "\n"
	}
	if _, err := parseHosts(path, strings.NewReader(text)); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(text), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
