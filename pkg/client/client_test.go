package client_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/apache/iceberg-go/catalog/rest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil/jwttest"
)

// recordingTransport records every request it forwards to Base (or
// http.DefaultTransport when Base is nil).
type recordingTransport struct {
	Base http.RoundTripper

	mu   sync.Mutex
	reqs []*http.Request
}

func (r *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.reqs = append(r.reqs, req.Clone(req.Context()))
	r.mu.Unlock()
	base := r.Base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

func (r *recordingTransport) requests() []*http.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*http.Request(nil), r.reqs...)
}

func TestNew_WithHTTPClient_TransportSeesBootstrapRequestsWithAuth(t *testing.T) {
	t.Parallel()
	mux, baseURL := testutil.NewServer(t)
	testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, serverInfoBody(false))
	testutil.Respond(t, mux, "POST /management/v1/bootstrap", http.StatusNoContent, nil)
	rt := &recordingTransport{}

	_, err := client.New(t.Context(), baseURL, "test-token",
		client.WithHTTPClient(&http.Client{Transport: rt}),
		client.WithInitialBootstrap(true, true, nil))

	require.NoError(t, err)
	reqs := rt.requests()
	require.Len(t, reqs, 2, "info and bootstrap must both go through the supplied transport")
	assert.Equal(t, "/management/v1/info", reqs[0].URL.Path)
	assert.Equal(t, "/management/v1/bootstrap", reqs[1].URL.Path)
	for _, r := range reqs {
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
	}
}

func TestNew_BaseURLNormalization(t *testing.T) {
	t.Parallel()
	for name, suffix := range map[string]string{
		"server root":                  "",
		"trailing slash":               "/",
		"management prefix":            "/management/v1",
		"management prefix with slash": "/management/v1/",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mux, root := testutil.NewServer(t)
			info := testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, serverInfoBody(true))
			c, err := client.New(t.Context(), root+suffix, "test-token", client.WithoutRetries())
			require.NoError(t, err)

			_, err = c.Server.Info(t.Context())

			require.NoError(t, err)
			assert.Equal(t, 1, info.Len(), "request must reach /management/v1/info")
			assert.Equal(t, root, c.BaseURL().String())
		})
	}
}

func TestNew_WithHTTPClient_DoesNotMutateSuppliedClient(t *testing.T) {
	t.Parallel()
	mux, baseURL := testutil.NewServer(t)
	testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, serverInfoBody(true))
	rt := &recordingTransport{}
	supplied := &http.Client{Transport: rt, Timeout: 7 * time.Second}

	c, err := client.New(t.Context(), baseURL, "test-token", client.WithHTTPClient(supplied))
	require.NoError(t, err)
	_, err = c.Server.Info(t.Context())
	require.NoError(t, err)

	assert.Same(t, rt, supplied.Transport, "Transport must not be replaced")
	assert.Equal(t, 7*time.Second, supplied.Timeout)
	assert.Nil(t, supplied.CheckRedirect)
	assert.Nil(t, supplied.Jar)
}

func TestNew_WithHTTPClient_NilFailsConstruction(t *testing.T) {
	t.Parallel()
	_, baseURL := testutil.NewServer(t)

	_, err := client.New(t.Context(), baseURL, "test-token", client.WithHTTPClient(nil))

	require.ErrorContains(t, err, "http client must not be nil")
}

func TestNew_WithHTTPClient_TimeoutCarriesOver(t *testing.T) {
	t.Parallel()
	mux, baseURL := testutil.NewServer(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	mux.HandleFunc("GET /management/v1/info", func(http.ResponseWriter, *http.Request) {
		select {
		case <-release:
		case <-time.After(5 * time.Second):
		}
	})
	c, err := client.New(t.Context(), baseURL, "test-token", client.WithoutRetries(),
		client.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}))
	require.NoError(t, err)

	_, err = c.Server.Info(t.Context())

	// The message varies ("Client.Timeout exceeded" or "context deadline
	// exceeded"), so assert the timeout itself.
	var netErr net.Error
	require.ErrorAs(t, err, &netErr)
	assert.True(t, netErr.Timeout(), "want a timeout error, got %v", err)
}

func TestNew_WithHTTPClient_PrivateCATLS(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, serverInfoBody(true))
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)

	t.Run("default transport rejects the certificate", func(t *testing.T) {
		t.Parallel()
		c, err := client.New(t.Context(), server.URL, "test-token", client.WithoutRetries())
		require.NoError(t, err)

		_, err = c.Server.Info(t.Context())

		var certErr *tls.CertificateVerificationError
		require.ErrorAs(t, err, &certErr)
	})

	t.Run("transport trusting the CA succeeds", func(t *testing.T) {
		t.Parallel()
		c, err := client.New(t.Context(), server.URL, "test-token", client.WithoutRetries(),
			client.WithHTTPClient(server.Client()))
		require.NoError(t, err)

		_, err = c.Server.Info(t.Context())

		require.NoError(t, err)
	})
}

// newCatalogTLSServer starts a TLS test server answering the Iceberg REST
// GET /catalog/v1/config request, and returns it with the request log.
func newCatalogTLSServer(t *testing.T) (*httptest.Server, *testutil.RequestLog) {
	t.Helper()
	mux := http.NewServeMux()
	config := testutil.Respond(t, mux, "GET /catalog/v1/config", http.StatusOK,
		map[string]any{"defaults": map[string]string{}, "overrides": map[string]string{}})
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	return server, config
}

func TestCatalogV1_UsesSuppliedTransport(t *testing.T) {
	t.Parallel()
	server, config := newCatalogTLSServer(t)
	c, err := client.New(t.Context(), server.URL, "test-token", client.WithoutRetries(),
		client.WithHTTPClient(server.Client()))
	require.NoError(t, err)

	_, err = c.CatalogV1(t.Context(), "project-1", "warehouse-1")

	require.NoError(t, err, "the catalog must trust the private CA of the supplied transport")
	got := config.Last(t)
	assert.Equal(t, "Bearer test-token", got.Header.Get("Authorization"))
	assert.Equal(t, "project-1/warehouse-1", got.Query.Get("warehouse"))
}

func TestCatalogV1_CallerTransportWins(t *testing.T) {
	t.Parallel()
	server, _ := newCatalogTLSServer(t)
	c, err := client.New(t.Context(), server.URL, "test-token", client.WithoutRetries(),
		client.WithHTTPClient(server.Client()))
	require.NoError(t, err)
	rt := &recordingTransport{Base: server.Client().Transport}

	_, err = c.CatalogV1(t.Context(), "project-1", "warehouse-1", rest.WithCustomTransport(rt))

	require.NoError(t, err)
	assert.NotEmpty(t, rt.requests(), "the caller's rest.WithCustomTransport must take precedence")
}

func TestCatalogV1_CallerTransportFactoryWins(t *testing.T) {
	t.Parallel()
	server, _ := newCatalogTLSServer(t)
	c, err := client.New(t.Context(), server.URL, "test-token", client.WithoutRetries(),
		client.WithHTTPClient(&http.Client{}))
	require.NoError(t, err)
	rt := &recordingTransport{Base: server.Client().Transport}
	factory := func(*tls.Config) (http.RoundTripper, func()) { return rt, nil }

	_, err = c.CatalogV1(t.Context(), "project-1", "warehouse-1", rest.WithTransportFactory(factory))

	require.NoError(t, err)
	assert.NotEmpty(t, rt.requests(), "the caller's rest.WithTransportFactory must take precedence")
}

func TestCatalogV1_CallerTLSConfigHonoured(t *testing.T) {
	t.Parallel()
	server, _ := newCatalogTLSServer(t)
	c, err := client.New(t.Context(), server.URL, "test-token", client.WithoutRetries(),
		client.WithHTTPClient(&http.Client{}))
	require.NoError(t, err)
	trustsServer := server.Client().Transport.(*http.Transport).TLSClientConfig

	_, err = c.CatalogV1(t.Context(), "project-1", "warehouse-1", rest.WithTLSConfig(trustsServer))

	require.NoError(t, err, "rest.WithTLSConfig must keep working alongside WithHTTPClient")
}

func TestNew_WithHTTPClient_RetriesThroughSuppliedTransport(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		opts     []client.Option
		wantReqs int
	}{
		{
			name:     "retries on",
			opts:     []client.Option{client.WithRetryMax(1), client.WithRetryWait(time.Millisecond, time.Millisecond)},
			wantReqs: 2,
		},
		{name: "WithoutRetries", opts: []client.Option{client.WithoutRetries()}, wantReqs: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mux, baseURL := testutil.NewServer(t)
			testutil.Respond(t, mux, "GET /management/v1/info", http.StatusServiceUnavailable, nil)
			rt := &recordingTransport{}
			opts := append([]client.Option{client.WithHTTPClient(&http.Client{Transport: rt})}, tc.opts...)
			c, err := client.New(t.Context(), baseURL, "test-token", opts...)
			require.NoError(t, err)

			_, err = c.Server.Info(t.Context())

			require.Error(t, err)
			assert.Len(t, rt.requests(), tc.wantReqs)
		})
	}
}

// sequenceAuthSource hands out a new token on every call, standing in for a
// source that refreshes.
type sequenceAuthSource struct {
	mu    sync.Mutex
	calls int
}

func (s *sequenceAuthSource) Init(context.Context) error { return nil }

func (s *sequenceAuthSource) next() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return fmt.Sprintf("token-%d", s.calls)
}

func (s *sequenceAuthSource) Header(context.Context) (string, string, error) {
	return "Authorization", "Bearer " + s.next(), nil
}

func (s *sequenceAuthSource) GetToken(context.Context) (string, error) { return s.next(), nil }

// The catalog asks the auth source for its header on every request, so a
// catalog that outlives its first token keeps working.
func TestCatalogV1_AsksAuthSourcePerRequest(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	config := testutil.Respond(t, mux, "GET /catalog/v1/config", http.StatusOK,
		map[string]any{"defaults": map[string]string{}, "overrides": map[string]string{}})
	namespaces := testutil.Respond(t, mux, "GET /catalog/v1/namespaces", http.StatusOK,
		map[string]any{"namespaces": []any{}})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	c, err := client.NewWithAuthSource(t.Context(), server.URL, &sequenceAuthSource{}, client.WithoutRetries())
	require.NoError(t, err)

	cat, err := c.CatalogV1(t.Context(), "project-1", "warehouse-1")
	require.NoError(t, err)
	_, err = cat.ListNamespaces(t.Context(), nil)
	require.NoError(t, err)

	first := config.Last(t).Header.Get("Authorization")
	second := namespaces.Last(t).Header.Get("Authorization")
	assert.NotEmpty(t, first)
	assert.NotEqual(t, first, second, "the catalog must not reuse the first token")
}

// A caller's own rest.WithAuthManager takes precedence over the client's
// auth source, as before.
func TestCatalogV1_CallerAuthManagerWins(t *testing.T) {
	t.Parallel()
	server, config := newCatalogTLSServer(t)
	c, err := client.New(t.Context(), server.URL, "client-token", client.WithoutRetries(),
		client.WithHTTPClient(server.Client()))
	require.NoError(t, err)

	_, err = c.CatalogV1(t.Context(), "project-1", "warehouse-1",
		rest.WithAuthManager(staticAuthManager("Bearer caller-token")))

	require.NoError(t, err)
	assert.Equal(t, "Bearer caller-token", config.Last(t).Header.Get("Authorization"))
}

type staticAuthManager string

func (m staticAuthManager) AuthHeader() (string, string, error) {
	return "Authorization", string(m), nil
}

// countingTokenSource counts its Token calls and hands them to next.
type countingTokenSource struct {
	next  oauth2.TokenSource
	calls atomic.Int32
}

func (s *countingTokenSource) Token() (*oauth2.Token, error) {
	s.calls.Add(1)
	return s.next.Token()
}

// tokenEndpointSource makes a client-credentials token source against a
// token endpoint that always fails with status.
func tokenEndpointSource(status int) func(*testing.T) oauth2.TokenSource {
	return tokenURLSource(func(t *testing.T) string {
		t.Helper()
		return testutil.FailingTokenEndpoint(t, status)
	})
}

// tokenURLSource makes a client-credentials token source against the token
// URL that tokenURL returns.
func tokenURLSource(tokenURL func(*testing.T) string) func(*testing.T) oauth2.TokenSource {
	return func(t *testing.T) oauth2.TokenSource {
		t.Helper()
		cfg := clientcredentials.Config{ClientID: "id", ClientSecret: "secret", TokenURL: tokenURL(t)}
		return cfg.TokenSource(t.Context())
	}
}

// unreachableTokenURL returns the URL of a token endpoint that has shut down,
// so connecting to it fails.
func unreachableTokenURL(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	return server.URL
}

// untrustedTokenURL returns the URL of a token endpoint whose certificate the
// default HTTP client does not trust.
func untrustedTokenURL(t *testing.T) string {
	t.Helper()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	return server.URL
}

// staticResponseSource makes a token source that always returns an access
// token and, unless idToken is "", an ID token.
func staticResponseSource(idToken string) func(*testing.T) oauth2.TokenSource {
	return func(*testing.T) oauth2.TokenSource {
		tok := &oauth2.Token{AccessToken: "access"}
		if idToken != "" {
			tok = tok.WithExtra(map[string]any{"id_token": idToken})
		}
		return oauth2.StaticTokenSource(tok)
	}
}

// A request whose auth source fails is retried only when the token endpoint
// may answer differently next time. No failed attempt reaches the server.
func TestNew_RetriesAuthSourceErrorsOnlyWhenTransient(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		source    func(*testing.T) oauth2.TokenSource
		kind      core.TokenKind
		wantCalls int32
	}{
		{name: "missing ID token", source: staticResponseSource(""), kind: core.TokenKindID, wantCalls: 1},
		{name: "expired ID token", source: staticResponseSource(jwttest.Unsigned(t, map[string]any{"exp": time.Now().Add(-time.Minute).Unix()})), kind: core.TokenKindID, wantCalls: 1},
		{name: "token endpoint rejects the credentials", source: tokenEndpointSource(http.StatusUnauthorized), wantCalls: 1},
		{name: "token endpoint unavailable", source: tokenEndpointSource(http.StatusServiceUnavailable), wantCalls: 3},
		{name: "token endpoint rate limits", source: tokenEndpointSource(http.StatusTooManyRequests), wantCalls: 3},
		{name: "token endpoint unreachable", source: tokenURLSource(unreachableTokenURL), wantCalls: 3},
		{name: "token URL with an unsupported scheme", source: tokenURLSource(func(*testing.T) string { return "ftp://idp.invalid/token" }), wantCalls: 1},
		{name: "token endpoint certificate not trusted", source: tokenURLSource(untrustedTokenURL), wantCalls: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mux, baseURL := testutil.NewServer(t)
			info := testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, map[string]any{})
			src := tc.source(t)
			ts := &countingTokenSource{next: src}
			as := &core.TokenSourceAuthSource{TokenSource: ts, TokenKind: tc.kind}
			c, err := client.NewWithAuthSource(t.Context(), baseURL, as,
				client.WithRetryMax(2), client.WithRetryWait(time.Millisecond, time.Millisecond))
			require.NoError(t, err)

			_, err = c.Server.Info(t.Context())

			var authErr *core.AuthSourceError
			require.ErrorAs(t, err, &authErr)
			assert.Equal(t, tc.wantCalls, ts.calls.Load())
			assert.Zero(t, info.Len(), "no request may reach the server")
		})
	}
}

// hangingTokenSource blocks every Token call until the test ends.
type hangingTokenSource struct{ release chan struct{} }

func newHangingTokenSource(t *testing.T) hangingTokenSource {
	t.Helper()
	ts := hangingTokenSource{release: make(chan struct{})}
	t.Cleanup(func() { close(ts.release) })
	return ts
}

func (s hangingTokenSource) Token() (*oauth2.Token, error) {
	<-s.release
	return nil, context.Canceled
}

// countingAuthSource counts the Header calls it passes to next.
type countingAuthSource struct {
	core.AuthSource
	headers atomic.Int32
}

func (s *countingAuthSource) Header(ctx context.Context) (string, string, error) {
	s.headers.Add(1)
	return s.AuthSource.Header(ctx)
}

// requireWithin fails the test when f does not return within 5 s.
func requireWithin(t *testing.T, f func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- f() }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("did not return within 5 s")
		return nil
	}
}

// A request whose token source never answers fails at the request's
// deadline with the deadline's error, and is not retried.
func TestNew_TokenSourceThatNeverAnswers_HonoursRequestContext(t *testing.T) {
	t.Parallel()
	mux, baseURL := testutil.NewServer(t)
	info := testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, map[string]any{})
	as := &countingAuthSource{AuthSource: &core.TokenSourceAuthSource{TokenSource: newHangingTokenSource(t)}}
	c, err := client.NewWithAuthSource(t.Context(), baseURL, as,
		client.WithRetryMax(2), client.WithRetryWait(time.Millisecond, time.Millisecond))
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	err = requireWithin(t, func() error {
		_, err := c.Server.Info(ctx)
		return err
	})

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Equal(t, int32(1), as.headers.Load(), "the request must not be retried")
	assert.Zero(t, info.Len(), "no request may reach the server")
}

// The catalog's auth manager passes the request's ctx to the auth source, so
// a catalog request stops waiting for a token when its ctx is done.
func TestCatalogAuthManager_HonoursContext(t *testing.T) {
	t.Parallel()
	m := client.CatalogAuthManager(&core.TokenSourceAuthSource{TokenSource: newHangingTokenSource(t)})
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	err := requireWithin(t, func() error {
		_, _, err := m.AuthHeaderWithContext(ctx)
		return err
	})

	require.ErrorIs(t, err, context.DeadlineExceeded)
}
