package central

import (
	"net/http"
	"net/http/httptest"
)

// handlerTransport serves requests with a handler in this process: the
// whole protocol (token, have/need, push, the receiver's bookkeeping)
// without a network. The demo pool builds its central archive with it.
type handlerTransport struct{ h http.Handler }

// RoundTrip serves r with the handler.
func (t handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

// InProcess returns a client that talks to srv in this process with
// token; url only names the target in the client's state.
func InProcess(srv *Server, url, token string) *Client {
	return &Client{URL: url, Token: token, HTTP: &http.Client{Transport: handlerTransport{srv.Handler()}}}
}
