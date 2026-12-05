package cli

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/seletz/total-recall/internal/central"
	"github.com/seletz/total-recall/internal/model"
	"github.com/seletz/total-recall/internal/store"
)

// selfSigned writes a throwaway certificate for 127.0.0.1 and returns
// the paths and a pool that trusts it.
func selfSigned(t *testing.T, dir string) (certFile, keyFile string, roots *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "receive test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certFile, keyFile = filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	roots = x509.NewCertPool()
	roots.AddCert(cert)
	return certFile, keyFile, roots
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

// runCtx runs the CLI like run, with a context and the experimental
// variable set to exp.
func (e *testEnv) runCtx(ctx context.Context, exp string, args ...string) result {
	var out, errb bytes.Buffer
	app := &App{
		Stdout: &out, Stderr: &errb, Args: args, Home: cmp.Or(e.home, e.dir), Context: ctx,
		Hostname: func() (string, error) { return "central", nil },
		Getenv: func(k string) string {
			switch k {
			case "TOTAL_RECALL_CONFIG":
				return e.configPath
			case ExperimentalEnv:
				return exp
			}
			return ""
		},
		Now: func() time.Time { return e.now },
	}
	code := Main(app)
	return result{code: code, stdout: out.String(), stderr: errb.String()}
}

// TestReceiveUsage: refusals before anything listens.
func TestReceiveUsage(t *testing.T) {
	e := newTestEnv(t)
	hosts := filepath.Join(e.dir, "hosts")
	if err := os.WriteFile(hosts, []byte("host-a "+central.HashToken("token-a")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, exp string
		args      []string
		want      string
	}{
		{"feature off", "", []string{"receive", "--no-tls", "--hosts", hosts}, "experimental"},
		{"other feature only", "other", []string{"receive", "--no-tls", "--hosts", hosts}, "experimental"},
		{"neither TLS nor --no-tls", "sync", []string{"receive", "--hosts", hosts}, "--tls-cert"},
		{"cert without key", "sync", []string{"receive", "--tls-cert", "c.pem", "--hosts", hosts}, "--tls-cert"},
		{"TLS and --no-tls", "sync", []string{"receive", "--no-tls", "--tls-cert", "c", "--tls-key", "k", "--hosts", hosts}, "--tls-cert"},
		{"no hosts file", "other,sync", []string{"receive", "--no-tls", "--hosts", filepath.Join(e.dir, "none")}, "hosts file"},
		{"missing cert files", "sync", []string{"receive", "--tls-cert", "c.pem", "--tls-key", "k.pem", "--hosts", hosts, "--listen", "127.0.0.1:0"}, "TLS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.runCtx(context.Background(), tc.exp, tc.args...)
			if r.code == 0 || !strings.Contains(r.stderr, tc.want) {
				t.Errorf("exit %d, stderr %q, want %q", r.code, r.stderr, tc.want)
			}
		})
	}
}

// TestReceiveEndToEnd: receive serves HTTPS with a throwaway
// certificate, a host delivers, the central archive holds its rows, a
// host added to the hosts file while running is accepted, and the
// command stops cleanly when its context ends.
func TestReceiveEndToEnd(t *testing.T) {
	e := newTestEnv(t)
	cert, key, roots := selfSigned(t, e.dir)
	hosts := filepath.Join(e.dir, "hosts")
	if err := os.WriteFile(hosts, []byte("host-a "+central.HashToken("token-a")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	addr := freeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan result, 1)
	go func() {
		done <- e.runCtx(ctx, "sync", "receive", "--listen", addr, "--hosts", hosts, "--tls-cert", cert, "--tls-key", key)
	}()
	hc := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	cl := func(tok string) *central.Client { return &central.Client{URL: "https://" + addr, Token: tok, HTTP: hc} }
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := cl("").Health(context.Background()); err == nil {
			break
		}
		select {
		case r := <-done:
			t.Fatalf("receive ended: exit %d\n%s", r.code, r.stderr)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("receive does not answer")
		}
		time.Sleep(20 * time.Millisecond)
	}

	deliver := func(prefix, token string) (store.ImportResult, error) {
		src, err := store.Open(filepath.Join(t.TempDir(), "host.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = src.Close() }()
		ev := model.Event{ID: "claude:" + prefix + "-e1", SessionID: "claude:" + prefix + "-s1", TS: time.Date(2026, 10, 1, 8, 0, 0, 0, time.UTC),
			Kind: model.KindMessage, Role: "user", Actor: model.ActorHuman, Text: "hello from " + prefix}
		if err := src.WriteBatch(context.Background(), store.SourceState{}, nil, []model.Event{ev}); err != nil {
			t.Fatal(err)
		}
		cs, err := src.Export(context.Background(), store.SyncState{}, 0)
		if err != nil {
			t.Fatal(err)
		}
		return cl(token).Send(context.Background(), cs)
	}
	if res, err := deliver("a", "token-a"); err != nil || res.Events != 1 {
		t.Fatalf("host-a: %+v, %v", res, err)
	}
	if _, err := deliver("b", "token-b"); err == nil {
		t.Fatal("host-b delivered before it was added")
	}
	// Add host-b while running (a new mtime and size).
	if err := os.WriteFile(hosts, []byte("host-a "+central.HashToken("token-a")+"\nhost-b "+central.HashToken("token-b")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if res, err := deliver("b", "token-b"); err != nil || res.Events != 1 {
		t.Fatalf("host-b after adding it: %+v, %v", res, err)
	}

	cancel()
	r := <-done
	if r.code != 0 {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
	if n := e.count(t, "SELECT count(*) FROM events"); n != 2 {
		t.Errorf("central events = %d, want 2", n)
	}
	log := e.logText(t)
	for _, want := range []string{"receive: listening on https://" + addr + " for 1 host, ", "receive: host-a: ", "receive: host-b: ", "unknown token", "receive: stopped"} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
}
