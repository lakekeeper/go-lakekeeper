// Package testutil is the httptest harness for façade and command tests: a
// test server, a *client.Client pointed at it, and a recorder for the
// requests the server receives.
//
// Façade tests must live in package client_test (pkg/client importing this
// package from an internal test would be an import cycle).
package testutil

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/lakekeeper/go-lakekeeper/pkg/client"
)

// NewServer starts an httptest server serving the returned mux and returns
// the server's base URL. The server is closed when the test ends. Use it
// directly when the code under test builds its own client, as lkctl commands
// do (pass the URL as --base-url).
func NewServer(t *testing.T) (*http.ServeMux, string) {
	t.Helper()
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return mux, server.URL
}

// FailingTokenEndpoint starts an OAuth token endpoint that fails every
// request with status, which must be 4xx or 5xx, and returns its URL. A 401
// carries the OAuth error invalid_client and any other 4xx but 429 carries
// invalid_request; a 429 or 5xx has no body, as from an overloaded or broken
// server. The server is closed when the test ends.
func FailingTokenEndpoint(t *testing.T, status int) string {
	t.Helper()
	if status < http.StatusBadRequest {
		t.Fatalf("FailingTokenEndpoint: status %d is not a failure", status)
	}
	var body string
	switch {
	case status == http.StatusUnauthorized:
		body = `{"error":"invalid_client"}`
	case status < http.StatusInternalServerError && status != http.StatusTooManyRequests:
		body = `{"error":"invalid_request"}`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if body != "" {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server.URL
}

// TokenRequests records the form values and headers of the token requests a
// TokenEndpoint receives. It is safe for concurrent use.
type TokenRequests struct {
	mu      sync.Mutex
	forms   []url.Values
	headers []http.Header
}

// Len returns how many token requests were received.
func (r *TokenRequests) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.forms)
}

// All returns the form values of every token request, oldest first.
func (r *TokenRequests) All() []url.Values {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]url.Values(nil), r.forms...)
}

// Last returns the form values of the most recent token request. It fails
// the test immediately if no request was received.
func (r *TokenRequests) Last(t *testing.T) url.Values {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.forms) == 0 {
		t.Fatal("token endpoint received no request")
	}
	return r.forms[len(r.forms)-1]
}

// Headers returns copies of the headers of every token request, oldest
// first.
func (r *TokenRequests) Headers() []http.Header {
	r.mu.Lock()
	defer r.mu.Unlock()
	headers := make([]http.Header, len(r.headers))
	for i, h := range r.headers {
		headers[i] = h.Clone()
	}
	return headers
}

// LastHeader returns a copy of the headers of the most recent token request.
// It fails the test immediately if no request was received.
func (r *TokenRequests) LastHeader(t *testing.T) http.Header {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.headers) == 0 {
		t.Fatal("token endpoint received no request")
	}
	return r.headers[len(r.headers)-1].Clone()
}

// add records a request's form and header and returns how many requests
// were received.
func (r *TokenRequests) add(form url.Values, header http.Header) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.forms = append(r.forms, form)
	r.headers = append(r.headers, header.Clone())
	return len(r.forms)
}

// tokenEndpointConfig holds the TokenEndpointOption settings.
type tokenEndpointConfig struct {
	refreshToken string
	idToken      func(n int) string
}

// TokenEndpointOption changes the responses of a TokenEndpoint.
type TokenEndpointOption func(*tokenEndpointConfig)

// WithTokenRefreshToken adds the refresh token rt to every response.
func WithTokenRefreshToken(rt string) TokenEndpointOption {
	return func(c *tokenEndpointConfig) { c.refreshToken = rt }
}

// WithTokenIDToken adds an id_token to every response: idToken(n) for the
// n-th request, counted from 1.
func WithTokenIDToken(idToken func(n int) string) TokenEndpointOption {
	return func(c *tokenEndpointConfig) { c.idToken = idToken }
}

// TokenEndpoint starts an OAuth token endpoint that grants every request and
// returns its URL and a record of the requests' form values and headers.
// Each response carries a new access token ("token-1", "token-2", ...) of
// type Bearer, plus what opts add.
//
// lifetime, rounded down to whole seconds, is sent as expires_in; under a
// second sends none, so the SDK's auth sources cache the token for 5
// minutes, and a plain golang.org/x/oauth2 token source forever.
// golang.org/x/oauth2 treats a
// token as expired 10 seconds before its expiry, so a lifetime under 10
// seconds makes every use of the token fetch a new one: use it to force a
// second token request. The server is closed when the test ends.
func TokenEndpoint(t *testing.T, lifetime time.Duration, opts ...TokenEndpointOption) (string, *TokenRequests) {
	t.Helper()
	var cfg tokenEndpointConfig
	for _, opt := range opts {
		opt(&cfg)
	}
	reqs := &TokenRequests{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("TokenEndpoint: parse form: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		n := reqs.add(r.PostForm, r.Header)

		resp := map[string]any{
			"access_token": fmt.Sprintf("token-%d", n),
			"token_type":   "Bearer",
		}
		if secs := int64(lifetime / time.Second); secs > 0 {
			resp["expires_in"] = secs
		}
		if cfg.refreshToken != "" {
			resp["refresh_token"] = cfg.refreshToken
		}
		if cfg.idToken != nil {
			resp["id_token"] = cfg.idToken(n)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("TokenEndpoint: write response: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, reqs
}

// ServerMux starts a test server like NewServer and returns a *client.Client
// talking to it, with a static token and retries disabled. Register handlers
// on the mux (Respond, or mux.HandleFunc for custom behaviour) before calling
// the façade under test.
func ServerMux(t *testing.T) (*http.ServeMux, *client.Client) {
	t.Helper()
	mux, baseURL := NewServer(t)
	c, err := client.New(t.Context(), baseURL, "test-token", client.WithoutRetries())
	if err != nil {
		t.Fatal(err)
	}
	return mux, c
}

// CapturedRequest is a copy of a request the test server received, safe to
// read after the call under test has returned.
type CapturedRequest struct {
	Method string
	Path   string // URL path, without the query
	Query  url.Values
	Header http.Header
	Body   []byte
}

// RequestLog records the requests a handler registered with Respond receives.
// It is safe for concurrent use.
type RequestLog struct {
	mu   sync.Mutex
	reqs []CapturedRequest
}

// Len returns how many requests were received.
func (l *RequestLog) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.reqs)
}

// Last returns the most recent request. It fails the test immediately if no
// request was received.
func (l *RequestLog) Last(t *testing.T) CapturedRequest {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.reqs) == 0 {
		t.Fatal("test server received no request")
	}
	return l.reqs[len(l.reqs)-1]
}

func (l *RequestLog) add(r *http.Request) error {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reqs = append(l.reqs, CapturedRequest{
		Method: r.Method,
		Path:   r.URL.Path,
		Query:  r.URL.Query(),
		Header: r.Header.Clone(),
		Body:   body,
	})
	return nil
}

// Respond registers pattern (a ServeMux pattern such as
// "GET /management/v1/warehouse/{id}") on mux. Every matching request is
// recorded in the returned log and answered with status and body:
//
//   - nil: no body (for 204 responses or bodiless errors);
//   - string or []byte: written as is, with Content-Type application/json
//     (use it for literal JSON payloads and Lakekeeper error bodies);
//   - anything else: encoded as JSON.
func Respond(t *testing.T, mux *http.ServeMux, pattern string, status int, body any) *RequestLog {
	t.Helper()
	log := &RequestLog{}
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if err := log.add(r); err != nil {
			t.Errorf("read request body: %v", err)
		}
		if body == nil {
			w.WriteHeader(status)
			return
		}
		var payload []byte
		switch b := body.(type) {
		case string:
			payload = []byte(b)
		case []byte:
			payload = b
		default:
			var err error
			if payload, err = json.Marshal(b); err != nil {
				t.Errorf("encode response: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if _, err := w.Write(payload); err != nil {
			t.Errorf("write response: %v", err)
		}
	})
	return log
}
