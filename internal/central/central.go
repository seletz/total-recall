// Package central delivers the local archives of a pool of hosts to one
// central archive (live sync, #369): a host pushes what is new in its
// local archive (store.Export) over HTTPS to the receiver, which writes it
// into the central archive (store.Import) under the host name its token
// stands for. The local archive is the buffer: while the receiver is out
// of reach nothing is lost, the next push delivers it.
//
// Protocol v1, every body JSON:
//
//	GET  /v1/health          no token; {"status":"ok","protocol":1,"schema":N}
//	POST /v1/blobs/missing   {"hashes":[...]} → {"missing":[...]}
//	POST /v1/push            zstd-compressed store.Changeset → store.ImportResult
//
// The token travels as "Authorization: Bearer <token>"; the receiver keeps
// only its SHA-256 (hosts file) and takes the host name from it, never
// from the request. A changeset of a newer schema is refused with 409: the
// central archive is updated first. A sender advances its state only
// after a 200, and a changeset delivered twice changes nothing.
package central

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/seletz/total-recall/internal/store"
)

// Protocol is the version of the protocol this package speaks.
const Protocol = 1

// Endpoints of protocol v1.
const (
	HealthPath  = "/v1/health"
	MissingPath = "/v1/blobs/missing"
	PushPath    = "/v1/push"
)

// DefaultMaxBody limits a compressed push body; a sender keeps its
// changesets below it (batches).
const DefaultMaxBody = 64 << 20

// maxMissing limits the hashes of one have/need request.
const maxMissing = 100000

// Errors of the client.
var (
	// ErrUnauthorized: the receiver does not know the token.
	ErrUnauthorized = errors.New("central: the receiver does not know this token")
	// ErrSchemaTooNew: the receiver's archive is older than the sender's;
	// the central archive is updated first.
	ErrSchemaTooNew = errors.New("central: the central archive has an older schema; update it first")
)

// HashToken returns the hex SHA-256 of a host token; the receiver keeps
// only hashes.
func HashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// Hosts maps the SHA-256 of a token (lower-case hex) to its host name.
type Hosts map[string]string

// ReadHosts reads a hosts file: one "<host> <sha256 hex of its token>"
// per line; "#" starts a comment. A host or a token listed twice is an
// error.
func ReadHosts(path string) (Hosts, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return parseHosts(path, f)
}

func parseHosts(name string, r io.Reader) (Hosts, error) {
	hosts := Hosts{}
	seen := map[string]int{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		fs := strings.Fields(line)
		if len(fs) == 0 {
			continue
		}
		if len(fs) != 2 || len(fs[1]) != 64 {
			return nil, fmt.Errorf("%s:%d: want \"<host> <sha256 hex of the token>\"", name, n)
		}
		host, hash := fs[0], strings.ToLower(fs[1])
		if _, err := hex.DecodeString(hash); err != nil {
			return nil, fmt.Errorf("%s:%d: the token hash is not hex", name, n)
		}
		if !store.ValidHost(host) {
			return nil, fmt.Errorf("%s:%d: invalid host name %q", name, n, host)
		}
		if _, ok := hosts[hash]; ok {
			return nil, fmt.Errorf("%s:%d: the same token as another host", name, n)
		}
		if prev, ok := seen[host]; ok {
			return nil, fmt.Errorf("%s:%d: host %s listed twice (line %d)", name, n, host, prev)
		}
		hosts[hash] = host
		seen[host] = n
	}
	return hosts, sc.Err()
}

// Server receives deliveries into a central archive.
type Server struct {
	Store *store.Store
	// Hosts returns the current token hashes; it is asked on every
	// request, so a changed hosts file takes effect without a restart.
	Hosts func() Hosts
	// MaxBody limits a compressed push body (default DefaultMaxBody).
	MaxBody int64
	// Logf receives one line per delivery and per refusal.
	Logf func(format string, args ...any)
	mu   sync.Mutex // SQLite has one writer; deliveries are serialized
}

// Health is the answer of the health endpoint.
type Health struct {
	Status   string `json:"status"`
	Protocol int    `json:"protocol"`
	Schema   int    `json:"schema"`
}

type missingRequest struct {
	Hashes []string `json:"hashes"`
}

type missingResponse struct {
	Missing []string `json:"missing"`
}

func (s *Server) logf(format string, args ...any) {
	if s.Logf != nil {
		s.Logf(format, args...)
	}
}

func (s *Server) maxBody() int64 {
	if s.MaxBody > 0 {
		return s.MaxBody
	}
	return DefaultMaxBody
}

// host returns the host the request's token stands for.
func (s *Server) host(r *http.Request) (string, bool) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || tok == "" || s.Hosts == nil {
		return "", false
	}
	want := []byte(HashToken(tok))
	found := ""
	for h, host := range s.Hosts() {
		if subtle.ConstantTimeCompare([]byte(h), want) == 1 {
			found = host
		}
	}
	return found, found != ""
}

// Handler serves protocol v1.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+HealthPath, s.health)
	mux.HandleFunc("POST "+MissingPath, s.auth(s.missing))
	mux.HandleFunc("POST "+PushPath, s.auth(s.push))
	return mux
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, Health{Status: "ok", Protocol: Protocol, Schema: s.Store.Version()})
}

func (s *Server) auth(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, ok := s.host(r)
		if !ok {
			s.logf("receive: refused %s %s from %s: unknown token", r.Method, r.URL.Path, r.RemoteAddr)
			http.Error(w, "unknown token", http.StatusUnauthorized)
			return
		}
		next(w, r, host)
	}
}

func (s *Server) missing(w http.ResponseWriter, r *http.Request, host string) {
	var req missingRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 80*maxMissing)).Decode(&req); err != nil {
		s.refuse(w, host, "bad body", err, bodyStatus(err))
		return
	}
	if len(req.Hashes) > maxMissing {
		s.refuse(w, host, "too many hashes", fmt.Errorf("%d, at most %d", len(req.Hashes), maxMissing), http.StatusRequestEntityTooLarge)
		return
	}
	miss, err := s.Store.MissingBlobs(r.Context(), req.Hashes)
	if err != nil {
		s.refuse(w, host, "missing blobs", err, http.StatusInternalServerError)
		return
	}
	writeJSON(w, missingResponse{Missing: miss})
}

func (s *Server) push(w http.ResponseWriter, r *http.Request, host string) {
	limit := s.maxBody()
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		s.refuse(w, host, "bad body", err, bodyStatus(err))
		return
	}
	dec, err := zstd.NewReader(bytes.NewReader(body), zstd.WithDecoderMaxMemory(uint64(8*limit)), zstd.WithDecoderConcurrency(1))
	if err != nil {
		s.refuse(w, host, "decoder", err, http.StatusInternalServerError)
		return
	}
	defer dec.Close()
	var cs store.Changeset
	if err := json.NewDecoder(dec).Decode(&cs); err != nil {
		s.refuse(w, host, "bad body", err, http.StatusBadRequest)
		return
	}
	start := time.Now()
	s.mu.Lock()
	res, err := s.Store.Import(r.Context(), host, cs)
	s.mu.Unlock()
	if err != nil {
		code := http.StatusUnprocessableEntity
		if errors.Is(err, store.ErrChangesetTooNew) {
			code = http.StatusConflict
		}
		s.refuse(w, host, "import", err, code)
		return
	}
	s.logf("receive: %s: %d bytes, %d sessions, %d events, %d meta records, %d memory versions, %d blobs new, %d renamed in %s",
		host, len(body), res.Sessions, res.Events, res.Meta, res.Memory, res.Blobs, res.Renamed, time.Since(start).Round(time.Millisecond))
	writeJSON(w, res)
}

func (s *Server) refuse(w http.ResponseWriter, host, what string, err error, code int) {
	s.logf("receive: %s: refused (%d): %s: %v", host, code, what, err)
	http.Error(w, what+": "+err.Error(), code)
}

func bodyStatus(err error) int {
	var mb *http.MaxBytesError
	if errors.As(err, &mb) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Client talks to a receiver.
type Client struct {
	URL   string // base URL, e.g. https://archive.example:8787
	Token string
	// HTTP is the client to use; nil = a client with a 60 s timeout and
	// the system's CAs.
	HTTP *http.Client
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 60 * time.Second}
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, hdr map[string]string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.URL, "/")+path, body)
	if err != nil {
		return err
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return fmt.Errorf("central: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		err := fmt.Errorf("central: %s %s: %s: %s", method, path, resp.Status, strings.TrimSpace(string(msg)))
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return fmt.Errorf("%w (%v)", ErrUnauthorized, err)
		case http.StatusConflict:
			return fmt.Errorf("%w (%v)", ErrSchemaTooNew, err)
		}
		return err
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("central: %s %s: %w", method, path, err)
	}
	return nil
}

// Health asks the receiver whether it is up and which schema it has.
func (c *Client) Health(ctx context.Context) (Health, error) {
	var h Health
	err := c.do(ctx, http.MethodGet, HealthPath, nil, nil, &h)
	return h, err
}

// Missing returns the hashes of hashes the central archive lacks.
func (c *Client) Missing(ctx context.Context, hashes []string) ([]string, error) {
	if len(hashes) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(missingRequest{Hashes: hashes})
	if err != nil {
		return nil, err
	}
	var res missingResponse
	if err := c.do(ctx, http.MethodPost, MissingPath, bytes.NewReader(b), map[string]string{"Content-Type": "application/json"}, &res); err != nil {
		return nil, err
	}
	return res.Missing, nil
}

// Encode returns cs as the body of a push: zstd-compressed JSON.
func Encode(cs store.Changeset) ([]byte, error) {
	var body bytes.Buffer
	enc, err := zstd.NewWriter(&body, zstd.WithEncoderLevel(zstd.SpeedDefault), zstd.WithEncoderConcurrency(1))
	if err != nil {
		return nil, err
	}
	if err := json.NewEncoder(enc).Encode(cs); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}

// Send delivers one changeset and returns what the receiver wrote.
func (c *Client) Send(ctx context.Context, cs store.Changeset) (store.ImportResult, error) {
	var res store.ImportResult
	body, err := Encode(cs)
	if err != nil {
		return res, err
	}
	err = c.do(ctx, http.MethodPost, PushPath, bytes.NewReader(body),
		map[string]string{"Content-Type": "application/zstd"}, &res)
	return res, err
}
