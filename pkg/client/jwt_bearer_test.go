package client_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

// testKey returns an RSA key shared by the tests of this package; generating
// one per test is slow.
var testKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

// jwtBearerConfig returns a JWT bearer grant config for tokenURL.
func jwtBearerConfig(tokenURL string) *core.JWTBearerConfig {
	return &core.JWTBearerConfig{
		Key:      testKey(),
		Issuer:   "issuer.test",
		Subject:  "sa-1",
		Audience: "https://idp.test",
		TokenURL: tokenURL,
	}
}

// assertionClaims verifies the assertion in a token request's form and
// returns its header and claims.
func assertionClaims(t *testing.T, assertion string) (map[string]any, jwt.MapClaims) {
	t.Helper()
	claims := jwt.MapClaims{}
	tok, err := jwt.ParseWithClaims(assertion, claims, func(*jwt.Token) (any, error) {
		return &testKey().PublicKey, nil
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithTimeFunc(func() time.Time { return time.Now().Add(time.Minute) }))
	require.NoError(t, err)
	return tok.Header, claims
}

// The first token is fetched at construction and sent as a Bearer token.
func TestNewWithJWTBearer_FetchesFirstTokenAndSendsIt(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
	mux, baseURL := testutil.NewServer(t)
	list := testutil.Respond(t, mux, "GET /management/v1/warehouse", http.StatusOK, map[string]any{"warehouses": []any{}})

	c, err := client.NewWithJWTBearer(t.Context(), baseURL, jwtBearerConfig(tokenURL), client.WithoutRetries())
	require.NoError(t, err)
	require.Equal(t, 1, tokens.Len(), "construction fetches the first token")
	assert.Equal(t, "urn:ietf:params:oauth:grant-type:jwt-bearer", tokens.Last(t).Get("grant_type"))
	_, claims := assertionClaims(t, tokens.Last(t).Get("assertion"))
	assert.Equal(t, "sa-1", claims["sub"])

	_, err = c.Warehouses.List(t.Context(), nil)
	require.NoError(t, err)

	assert.Equal(t, 1, tokens.Len(), "the token is cached")
	assert.Equal(t, "Bearer token-1", list.Last(t).Header.Get("Authorization"))
}

func TestNewWithJWTBearer_NilConfigFails(t *testing.T) {
	t.Parallel()
	_, err := client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid", nil)
	require.ErrorContains(t, err, "config must not be nil")
}

// A bad base URL fails before the token request.
func TestNewWithJWTBearer_ChecksBaseURLBeforeFetchingToken(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

	_, err := client.NewWithJWTBearer(t.Context(), "no-host", jwtBearerConfig(tokenURL))

	require.ErrorContains(t, err, "host")
	assert.Zero(t, tokens.Len())
}

// A rejected assertion fails construction, not the first API call.
func TestNewWithJWTBearer_RejectedAssertionFailsEarly(t *testing.T) {
	t.Parallel()
	cfg := jwtBearerConfig(testutil.FailingTokenEndpoint(t, http.StatusBadRequest))

	_, err := client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid", cfg)

	require.ErrorContains(t, err, "initial token fetch failed")
}

// A token URL nobody listens on fails construction.
func TestNewWithJWTBearer_WrongTokenURLFailsEarly(t *testing.T) {
	t.Parallel()
	// A closed listener's address refuses connections.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	tokenURL := "http://" + l.Addr().String()
	require.NoError(t, l.Close())

	_, err = client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid", jwtBearerConfig(tokenURL))

	require.ErrorContains(t, err, "initial token fetch failed")
}

// WithHTTPClient applies to token requests too, so a proxy or private CA
// set there also reaches the identity provider.
func TestNewWithJWTBearer_WithHTTPClientSendsTokenRequests(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
	rt := &recordingTransport{}

	_, err := client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid",
		jwtBearerConfig(tokenURL), client.WithHTTPClient(&http.Client{Transport: rt}))

	require.NoError(t, err)
	require.Equal(t, 1, tokens.Len())
	reqs := rt.requests()
	require.Len(t, reqs, 1, "the token request must go through the supplied transport")
	assert.Equal(t, http.MethodPost, reqs[0].Method)
	assert.Equal(t, tokenURL, reqs[0].URL.String())
}

// An HTTP client set in ctx with the oauth2.HTTPClient key wins over
// WithHTTPClient for token requests; API requests still use WithHTTPClient.
func TestNewWithJWTBearer_ContextHTTPClientWinsForTokenRequests(t *testing.T) {
	t.Parallel()
	tokenURL, _ := testutil.TokenEndpoint(t, time.Hour)
	mux, baseURL := testutil.NewServer(t)
	testutil.Respond(t, mux, "GET /management/v1/warehouse", http.StatusOK, map[string]any{"warehouses": []any{}})
	inCtx, supplied := &recordingTransport{}, &recordingTransport{}
	ctx := context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: inCtx})

	c, err := client.NewWithJWTBearer(ctx, baseURL, jwtBearerConfig(tokenURL),
		client.WithHTTPClient(&http.Client{Transport: supplied}), client.WithoutRetries())
	require.NoError(t, err)
	_, err = c.Warehouses.List(t.Context(), nil)
	require.NoError(t, err)

	require.Len(t, inCtx.requests(), 1, "the token request uses the client in ctx")
	assert.Equal(t, tokenURL, inCtx.requests()[0].URL.String())
	require.Len(t, supplied.requests(), 1, "the API request uses WithHTTPClient")
	assert.Equal(t, "/management/v1/warehouse", supplied.requests()[0].URL.Path)
}

// The Timeout of the WithHTTPClient client bounds token requests.
func TestNewWithJWTBearer_WithHTTPClientTimeoutBoundsTokenRequests(t *testing.T) {
	t.Parallel()
	start := time.Now()

	_, err := client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid",
		jwtBearerConfig(hangingTokenEndpoint(t)), client.WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}))

	requireTimeout(t, err)
	assert.Less(t, time.Since(start), 5*time.Second)
}

// The resource indicator goes on every token request: the first, fetched at
// construction, and the ones that replace an expired token.
func TestNewWithJWTBearer_WithResourceSendsItOnEveryTokenRequest(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, shortLived)
	mux, baseURL := testutil.NewServer(t)
	testutil.Respond(t, mux, "GET /management/v1/warehouse", http.StatusOK, map[string]any{"warehouses": []any{}})

	c, err := client.NewWithJWTBearer(t.Context(), baseURL, jwtBearerConfig(tokenURL),
		client.WithResource(testResource), client.WithoutRetries())
	require.NoError(t, err)
	_, err = c.Warehouses.List(t.Context(), nil)
	require.NoError(t, err)

	require.Equal(t, 2, tokens.Len(), "the expired token is replaced")
	for i, form := range tokens.All() {
		assert.Equal(t, []string{testResource}, form["resource"], "token request %d", i+1)
	}
}

// The config's Resource is sent without the option.
func TestNewWithJWTBearer_ConfigResourceIsSent(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
	cfg := jwtBearerConfig(tokenURL)
	cfg.Resource = testResource

	_, err := client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid", cfg)

	require.NoError(t, err)
	assert.Equal(t, []string{testResource}, tokens.Last(t)["resource"])
}

// WithResource replaces the config's Resource; an empty option leaves it.
func TestNewWithJWTBearer_WithResourceWinsOverConfig(t *testing.T) {
	t.Parallel()
	const other = "https://other.example.com"
	for name, tc := range map[string]struct {
		opts []client.Option
		want string
	}{
		"option set":   {[]client.Option{client.WithResource(other)}, other},
		"option empty": {[]client.Option{client.WithResource("")}, testResource},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
			cfg := jwtBearerConfig(tokenURL)
			cfg.Resource = testResource

			_, err := client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid", cfg, tc.opts...)

			require.NoError(t, err)
			assert.Equal(t, []string{tc.want}, tokens.Last(t)["resource"])
		})
	}
}

// Neither the option nor the config sets it: no resource parameter.
func TestNewWithJWTBearer_NoResourceSendsNone(t *testing.T) {
	t.Parallel()
	for name, opts := range map[string][]client.Option{
		"not given": nil,
		"empty":     {client.WithResource("")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

			_, err := client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid", jwtBearerConfig(tokenURL), opts...)

			require.NoError(t, err)
			assert.NotContains(t, tokens.Last(t), "resource")
		})
	}
}

// A malformed Resource in the config fails like a malformed WithResource,
// before any token request.
func TestNewWithJWTBearer_InvalidConfigResourceFailsEarly(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)
	cfg := jwtBearerConfig(tokenURL)
	cfg.Resource = "not a uri"

	_, err := client.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid", cfg)

	require.ErrorContains(t, err, "resource")
	assert.Zero(t, tokens.Len())
}

// NewWithAuthSource sends no token requests, so it still rejects
// WithResource, and the error names the constructors that accept it.
func TestNewWithAuthSource_WithResourceNamesJWTBearer(t *testing.T) {
	t.Parallel()
	_, err := client.NewWithAuthSource(t.Context(), "http://lakekeeper.invalid",
		&core.AccessTokenAuthSource{Token: "t"}, client.WithResource(testResource))

	require.ErrorContains(t, err, "NewWithClientCredentials")
	require.ErrorContains(t, err, "NewWithJWTBearer")
}

// The caller's config is copied: changing it after construction changes no
// later token request.
func TestNewWithJWTBearer_LaterConfigChangesHaveNoEffect(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, shortLived)
	mux, baseURL := testutil.NewServer(t)
	testutil.Respond(t, mux, "GET /management/v1/warehouse", http.StatusOK, map[string]any{"warehouses": []any{}})
	cfg := jwtBearerConfig(tokenURL)
	cfg.KeyID = "kid-1"
	cfg.Resource = testResource
	cfg.ClientID, cfg.ClientSecret = "id", "secret"

	c, err := client.NewWithJWTBearer(t.Context(), baseURL, cfg, client.WithoutRetries())
	require.NoError(t, err)
	cfg.Subject, cfg.Issuer, cfg.Audience, cfg.KeyID = "other", "other", "other", "other"
	cfg.Resource, cfg.ClientID, cfg.ClientSecret = "https://other.example.com", "other", "other"
	_, err = c.Warehouses.List(t.Context(), nil)
	require.NoError(t, err)

	require.Equal(t, 2, tokens.Len())
	for i, form := range tokens.All() {
		header, claims := assertionClaims(t, form.Get("assertion"))
		assert.Equal(t, "sa-1", claims["sub"], "token request %d", i+1)
		assert.Equal(t, "issuer.test", claims["iss"], "token request %d", i+1)
		assert.Equal(t, "https://idp.test", claims["aud"], "token request %d", i+1)
		assert.Equal(t, "kid-1", header["kid"], "token request %d", i+1)
		assert.Equal(t, []string{testResource}, form["resource"], "token request %d", i+1)
		assert.Equal(t, "id", form.Get("client_id"), "token request %d", i+1)
		assert.Equal(t, "secret", form.Get("client_secret"), "token request %d", i+1)
	}
}

// The copy shares no slice or map with the caller's config.
func TestCloneJWTBearerConfig_SharesNothingWithTheOriginal(t *testing.T) {
	t.Parallel()
	nested := map[string]any{"k": "v"}
	list := []any{"a"}
	strs := []string{"x"}
	cfg := &core.JWTBearerConfig{
		Key:         testKey(),
		Scopes:      []string{"openid", "profile"},
		ExtraClaims: map[string]any{"tenant": "t1", "nested": nested, "list": list, "strs": strs},
	}

	got := client.CloneJWTBearerConfig(cfg)
	cfg.Scopes[0] = "changed"
	cfg.ExtraClaims["tenant"] = "changed"
	nested["k"] = "changed"
	list[0] = "changed"
	strs[0] = "changed"

	assert.Equal(t, []string{"openid", "profile"}, got.Scopes)
	assert.Equal(t, map[string]any{
		"tenant": "t1",
		"nested": map[string]any{"k": "v"},
		"list":   []any{"a"},
		"strs":   []string{"x"},
	}, got.ExtraClaims)
	assert.Same(t, cfg.Key, got.Key, "the signer is shared")
}

func TestCloneJWTBearerConfig_KeepsNilCollectionsNil(t *testing.T) {
	t.Parallel()
	got := client.CloneJWTBearerConfig(&core.JWTBearerConfig{})
	assert.Nil(t, got.Scopes)
	assert.Nil(t, got.ExtraClaims)
}
