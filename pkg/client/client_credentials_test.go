package client_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

const testResource = "https://lakekeeper.example.com"

// shortLived makes the fake token endpoint's tokens expire at once for
// golang.org/x/oauth2, so every request fetches a new token.
const shortLived = time.Second

// credentials returns a client-credentials config for tokenURL.
func credentials(tokenURL string) *clientcredentials.Config {
	return &clientcredentials.Config{ClientID: "id", ClientSecret: "secret", TokenURL: tokenURL}
}

// The resource goes on every token request: the first, fetched at
// construction, and the ones that replace an expired token.
func TestNewWithClientCredentials_SendsResourceOnEveryTokenRequest(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, shortLived)
	mux, baseURL := testutil.NewServer(t)
	list := testutil.Respond(t, mux, "GET /management/v1/warehouse", http.StatusOK, map[string]any{"warehouses": []any{}})
	cfg := credentials(tokenURL)

	c, err := client.NewWithClientCredentials(t.Context(), baseURL, cfg,
		client.WithResource(testResource), client.WithoutRetries())
	require.NoError(t, err)
	require.Equal(t, 1, tokens.Len(), "construction fetches the first token")

	_, err = c.Warehouses.List(t.Context(), nil)
	require.NoError(t, err)

	require.Equal(t, 2, tokens.Len(), "the expired token is replaced")
	for i, form := range tokens.All() {
		assert.Equal(t, []string{testResource}, form["resource"], "token request %d", i+1)
	}
	assert.Equal(t, "Bearer token-2", list.Last(t).Header.Get("Authorization"))
}

// An empty resource, or none, sends no resource parameter.
func TestNewWithClientCredentials_EmptyResourceSendsNone(t *testing.T) {
	t.Parallel()
	for name, opts := range map[string][]client.Option{
		"not given": nil,
		"empty":     {client.WithResource("")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
			cfg := credentials(tokenURL)

			_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid", cfg, opts...)

			require.NoError(t, err)
			assert.NotContains(t, tokens.Last(t), "resource")
		})
	}
}

// The caller's config is copied, never mutated.
func TestNewWithClientCredentials_LeavesCallerConfigAlone(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
	cfg := credentials(tokenURL)
	cfg.EndpointParams = url.Values{"audience": {"lakekeeper"}}

	_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid", cfg,
		client.WithResource(testResource))

	require.NoError(t, err)
	assert.Equal(t, url.Values{"audience": {"lakekeeper"}}, cfg.EndpointParams)
	assert.Equal(t, "lakekeeper", tokens.Last(t).Get("audience"), "the other endpoint params are still sent")
}

// The copy is deep: changing the caller's config after construction does not
// reach later token requests, with or without a resource.
func TestNewWithClientCredentials_IgnoresLaterChangesToCallerConfig(t *testing.T) {
	t.Parallel()
	for name, opts := range map[string][]client.Option{
		"without resource": nil,
		"with resource":    {client.WithResource(testResource)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokenURL, tokens := testutil.TokenEndpoint(t, shortLived)
			mux, baseURL := testutil.NewServer(t)
			testutil.Respond(t, mux, "GET /management/v1/warehouse", http.StatusOK, map[string]any{"warehouses": []any{}})
			cfg := credentials(tokenURL)
			cfg.Scopes = []string{"lakekeeper"}
			cfg.EndpointParams = url.Values{"audience": {"lakekeeper"}}

			c, err := client.NewWithClientCredentials(t.Context(), baseURL, cfg,
				append(opts, client.WithoutRetries())...)
			require.NoError(t, err)

			cfg.Scopes[0] = "changed"
			cfg.EndpointParams.Set("audience", "changed")
			_, err = c.Warehouses.List(t.Context(), nil)
			require.NoError(t, err)

			require.Equal(t, 2, tokens.Len(), "the expired token is replaced")
			form := tokens.Last(t)
			assert.Equal(t, "lakekeeper", form.Get("scope"))
			assert.Equal(t, "lakekeeper", form.Get("audience"))
		})
	}
}

// WithResource replaces a resource already in the config; an empty one
// leaves it.
func TestNewWithClientCredentials_ResourceInConfig(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		resource string
		want     []string
	}{
		{name: "replaced", resource: testResource, want: []string{testResource}},
		{name: "kept when empty", resource: "", want: []string{"https://old.example.com"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
			cfg := credentials(tokenURL)
			cfg.EndpointParams = url.Values{"resource": {"https://old.example.com"}}

			_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid", cfg,
				client.WithResource(tc.resource))

			require.NoError(t, err)
			assert.Equal(t, tc.want, tokens.Last(t)["resource"])
		})
	}
}

// A resource must be an absolute URI without a fragment (RFC 8707, section
// 2), with something after the scheme, and without user information; an
// http or https one needs a host (RFC 9110, section 4.2). An invalid one
// fails construction before the first token request.
func TestNewWithClientCredentials_RejectsInvalidResource(t *testing.T) {
	t.Parallel()
	for name, resource := range map[string]string{
		"relative":          "lakekeeper",
		"path only":         "/catalog",
		"fragment":          "https://lakekeeper.example.com#catalog",
		"empty fragment":    "https://lakekeeper.example.com#",
		"unparsable":        "https://[::1",
		"scheme only":       "https:",
		"empty authority":   "https://",
		"path without host": "https:///catalog",
		"opaque https":      "https:lakekeeper.example.com",
		"port without host": "https://:8443",
		"upper-case scheme": "HTTP://",
		"empty URN":         "urn:",
		"empty other":       "x:",
		"user information":  "https://user:secret@lakekeeper.example.com",
		"user only":         "https://user@lakekeeper.example.com",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

			_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid",
				credentials(tokenURL), client.WithResource(resource))

			require.ErrorContains(t, err, "must be an absolute URI without a fragment")
			assert.NotContains(t, err.Error(), "secret", "the error must not echo a password")
			assert.Zero(t, tokens.Len())
		})
	}
}

// A URL with a path and query, a URN, and a URI with another scheme are
// absolute URIs. Only http and https need a host. A URN may hold further
// colons and empty segments.
func TestNewWithClientCredentials_AcceptsAbsoluteURIResource(t *testing.T) {
	t.Parallel()
	for name, resource := range map[string]string{
		"URL with path and query": "https://lakekeeper.example.com/catalog?tenant=a",
		"URN":                     "urn:example:lakekeeper",
		"URN with empty segment":  "urn:namespace::table",
		"other scheme":            "resource://organizations/11111111-1111-4111-8111-111111111111/data-catalog/33333333-3333-4333-8333-333333333333",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

			_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid",
				credentials(tokenURL), client.WithResource(resource))

			require.NoError(t, err)
			assert.Equal(t, []string{resource}, tokens.Last(t)["resource"])
		})
	}
}

// New and NewWithAuthSource send no token requests, so a resource would be
// silently dropped: they reject it.
func TestNew_RejectsResource(t *testing.T) {
	t.Parallel()
	ctors := map[string]func(...client.Option) (*client.Client, error){
		"New": func(opts ...client.Option) (*client.Client, error) {
			return client.New(t.Context(), "http://lakekeeper.invalid", "token", opts...)
		},
		"NewWithAuthSource": func(opts ...client.Option) (*client.Client, error) {
			return client.NewWithAuthSource(t.Context(), "http://lakekeeper.invalid",
				&core.AccessTokenAuthSource{Token: "token"}, opts...)
		},
	}
	for name, ctor := range ctors {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := ctor(client.WithResource(testResource))
			require.ErrorContains(t, err, "WithResource")

			_, err = ctor(client.WithResource(""))
			require.NoError(t, err, "an empty resource is a no-op")
		})
	}
}

func TestNewWithClientCredentials_NilConfigFails(t *testing.T) {
	t.Parallel()
	_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid", nil)
	require.ErrorContains(t, err, "config must not be nil")
}

// Wrong credentials fail at construction, not on the first request.
func TestNewWithClientCredentials_BadCredentialsFailEarly(t *testing.T) {
	t.Parallel()
	cfg := credentials(testutil.FailingTokenEndpoint(t, http.StatusUnauthorized))

	_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid", cfg,
		client.WithResource(testResource))

	require.ErrorContains(t, err, "initial token fetch failed")
}

// A bad base URL fails before the token request.
func TestNewWithClientCredentials_ChecksBaseURLBeforeFetchingToken(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
	cfg := credentials(tokenURL)

	_, err := client.NewWithClientCredentials(t.Context(), "no-host", cfg)

	require.ErrorContains(t, err, "host")
	assert.Zero(t, tokens.Len())
}

// WithHTTPClient applies to token requests too, so a proxy or private CA
// set there also reaches the identity provider.
func TestNewWithClientCredentials_WithHTTPClientSendsTokenRequests(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
	rt := &recordingTransport{}

	_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid",
		credentials(tokenURL), client.WithHTTPClient(&http.Client{Transport: rt}))

	require.NoError(t, err)
	require.Equal(t, 1, tokens.Len())
	reqs := rt.requests()
	require.Len(t, reqs, 1, "the token request must go through the supplied transport")
	assert.Equal(t, http.MethodPost, reqs[0].Method)
	assert.Equal(t, tokenURL, reqs[0].URL.String())
}

// An HTTP client set in ctx with the oauth2.HTTPClient key wins over
// WithHTTPClient for token requests; API requests still use WithHTTPClient.
func TestNewWithClientCredentials_ContextHTTPClientWinsForTokenRequests(t *testing.T) {
	t.Parallel()
	tokenURL, _ := testutil.TokenEndpoint(t, time.Hour)
	mux, baseURL := testutil.NewServer(t)
	testutil.Respond(t, mux, "GET /management/v1/warehouse", http.StatusOK, map[string]any{"warehouses": []any{}})
	inCtx, supplied := &recordingTransport{}, &recordingTransport{}
	ctx := context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: inCtx})

	c, err := client.NewWithClientCredentials(ctx, baseURL, credentials(tokenURL),
		client.WithHTTPClient(&http.Client{Transport: supplied}), client.WithoutRetries())
	require.NoError(t, err)
	_, err = c.Warehouses.List(t.Context(), nil)
	require.NoError(t, err)

	require.Len(t, inCtx.requests(), 1, "the token request uses the client in ctx")
	assert.Equal(t, tokenURL, inCtx.requests()[0].URL.String())
	require.Len(t, supplied.requests(), 1, "the API request uses WithHTTPClient")
	assert.Equal(t, "/management/v1/warehouse", supplied.requests()[0].URL.Path)
}

// hangingTokenEndpoint returns the URL of a token endpoint that never
// answers while the test runs.
func hangingTokenEndpoint(t *testing.T) string {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		select {
		case <-release:
		case <-time.After(10 * time.Second):
		}
	}))
	t.Cleanup(srv.Close)
	// Registered after srv.Close, so it runs first: Close waits for handlers.
	t.Cleanup(func() { close(release) })
	return srv.URL
}

// requireTimeout asserts that err is a timeout. The message varies
// ("Client.Timeout exceeded" or "context deadline exceeded").
func requireTimeout(t *testing.T, err error) {
	t.Helper()
	var netErr net.Error
	require.ErrorAs(t, err, &netErr)
	assert.True(t, netErr.Timeout(), "want a timeout error, got %v", err)
}

// The Timeout of the WithHTTPClient client bounds token requests.
func TestNewWithClientCredentials_WithHTTPClientTimeoutBoundsTokenRequests(t *testing.T) {
	t.Parallel()
	start := time.Now()

	_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid",
		credentials(hangingTokenEndpoint(t)), client.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}))

	requireTimeout(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
}

// A WithHTTPClient client without a Timeout keeps the default token fetch
// timeout, so a hanging identity provider cannot block requests behind the
// token cache. Not parallel: it shortens the package-level timeout.
func TestNewWithClientCredentials_WithHTTPClientWithoutTimeoutKeepsDefault(t *testing.T) {
	restore := client.SetTokenFetchTimeout(50 * time.Millisecond)
	t.Cleanup(restore)
	start := time.Now()

	_, err := client.NewWithClientCredentials(t.Context(), "http://lakekeeper.invalid",
		credentials(hangingTokenEndpoint(t)), client.WithHTTPClient(&http.Client{Transport: &recordingTransport{}}))

	requireTimeout(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
}
