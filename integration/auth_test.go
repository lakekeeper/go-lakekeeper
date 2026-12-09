//go:build integration

// Coverage for the core.AuthSource implementations against the live
// docker-compose stack.
//
// The K8s test exercises the *client-side* file-read + Bearer-injection path
// only — the stack has no Kubernetes API server, so Lakekeeper validates the
// token as a Keycloak OIDC JWT, not via Kubernetes TokenReview. Standing up
// a real kube control plane in docker-compose is not justified for a single
// assertion; if Lakekeeper-side TokenReview ever needs end-to-end coverage,
// it belongs in a separate kind/k3s harness.

package integration

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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
	"github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper"
)

func TestIntegrationAccessTokenAuthSource(t *testing.T) {
	t.Parallel()

	c, err := client.NewWithAuthSource(
		t.Context(),
		os.Getenv("LAKEKEEPER_BASE_URL"),
		&core.AccessTokenAuthSource{Token: freshKeycloakToken(t)},
	)
	require.NoError(t, err)

	info, err := c.Server.Info(t.Context())
	require.NoError(t, err)
	assert.NotEmpty(t, info.GetServerId())
	assert.True(t, info.GetBootstrapped())
}

func TestIntegrationK8sServiceAccountAuthSource(t *testing.T) {
	t.Parallel()

	tokenPath := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenPath, []byte(freshKeycloakToken(t)), 0o600))

	c, err := client.NewWithAuthSource(
		t.Context(),
		os.Getenv("LAKEKEEPER_BASE_URL"),
		&core.K8sServiceAccountAuthSource{ServiceAccountTokenPath: &tokenPath},
	)
	require.NoError(t, err)

	info, err := c.Server.Info(t.Context())
	require.NoError(t, err)
	assert.NotEmpty(t, info.GetServerId())
	assert.True(t, info.GetBootstrapped())
}

// countingTokenSource fetches a fresh Keycloak token on every call and counts
// the calls, so a test can see when the SDK asks for a token. With openID set,
// it also asks for an ID token.
type countingTokenSource struct {
	cfg   clientcredentials.Config
	calls atomic.Int32
}

func newCountingTokenSource(openID bool) *countingTokenSource {
	scopes := strings.Fields(os.Getenv("LAKEKEEPER_SCOPE"))
	if openID {
		scopes = append(scopes, "openid")
	}
	return &countingTokenSource{cfg: clientcredentials.Config{
		ClientID:     os.Getenv("LAKEKEEPER_CLIENT_ID"),
		ClientSecret: os.Getenv("LAKEKEEPER_CLIENT_SECRET"),
		TokenURL:     os.Getenv("LAKEKEEPER_TOKEN_URL"),
		Scopes:       scopes,
	}}
}

func (s *countingTokenSource) Token() (*oauth2.Token, error) {
	s.calls.Add(1)
	return s.cfg.Token(context.Background())
}

// The server accepts the ID token from the token response when the auth
// source is told to send it, cached the way the docs recommend. The access
// token is replaced with garbage, so the request can only succeed if the ID
// token was sent. Its expiry is pushed out by an hour, so the cached token's
// Expiry is the ID token's exp only if ReuseIDTokenSource read Keycloak's ID
// token.
func TestIntegrationTokenSourceAuthSource_IDToken(t *testing.T) {
	t.Parallel()

	src := newCountingTokenSource(true)
	var accessExpiry time.Time
	idTokenOnly := oauth2.TokenSource(tokenSourceFunc(func() (*oauth2.Token, error) {
		tok, err := src.Token()
		if err != nil {
			return nil, err
		}
		// A copy keeps the token response's extra fields, the ID token among them.
		garbled := *tok
		garbled.AccessToken = "not-a-token"
		garbled.Expiry = tok.Expiry.Add(time.Hour)
		accessExpiry = garbled.Expiry
		return &garbled, nil
	}))
	cached := core.ReuseIDTokenSource(idTokenOnly)

	c, err := client.NewWithAuthSource(
		t.Context(),
		os.Getenv("LAKEKEEPER_BASE_URL"),
		&core.TokenSourceAuthSource{TokenSource: cached, TokenKind: core.TokenKindID},
	)
	require.NoError(t, err)

	got, err := c.Users.Whoami(t.Context())
	require.NoError(t, err)
	want, err := sharedClient.Users.Whoami(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want.GetId(), got.GetId(), "the ID token identifies the same user as the access token")

	tok, err := cached.Token()
	require.NoError(t, err)
	assert.True(t, tok.Expiry.Before(accessExpiry),
		"the cache must refresh on the ID token's exp, not on the access token's expiry")
	assert.Equal(t, int32(1), src.calls.Load(), "the cache must reuse the token")
}

// NewClientCredentialsAuthSource with TokenKindID sends Keycloak's ID token,
// which the server accepts for the same user.
func TestIntegrationNewClientCredentialsAuthSource_IDToken(t *testing.T) {
	t.Parallel()

	cfg := newCountingTokenSource(true).cfg
	as, err := core.NewClientCredentialsAuthSource(t.Context(), &cfg, core.TokenKindID)
	require.NoError(t, err)

	c, err := client.NewWithAuthSource(t.Context(), os.Getenv("LAKEKEEPER_BASE_URL"), as)
	require.NoError(t, err)

	got, err := c.Users.Whoami(t.Context())
	require.NoError(t, err)
	want, err := sharedClient.Users.Whoami(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want.GetId(), got.GetId(), "the ID token identifies the same user as the access token")

	sent, err := as.GetToken(t.Context())
	require.NoError(t, err)
	tok, err := as.TokenSource.Token()
	require.NoError(t, err)
	assert.Equal(t, tok.Extra("id_token"), sent, "the ID token is sent, not the access token")
}

type tokenSourceFunc func() (*oauth2.Token, error)

func (f tokenSourceFunc) Token() (*oauth2.Token, error) { return f() }

// Creating a client does not ask for a token; the first request does. An
// interactive token source would otherwise start a login just by creating
// a client.
func TestIntegrationTokenSourceAuthSource_Lazy(t *testing.T) {
	t.Parallel()

	src := newCountingTokenSource(false)
	c, err := client.NewWithAuthSource(
		t.Context(),
		os.Getenv("LAKEKEEPER_BASE_URL"),
		&core.TokenSourceAuthSource{TokenSource: src},
	)
	require.NoError(t, err)
	assert.Equal(t, int32(0), src.calls.Load(), "creating a client must not fetch a token")

	_, err = c.Server.Info(t.Context())
	require.NoError(t, err)
	assert.Equal(t, int32(1), src.calls.Load())
}

// headerRecorder records the Authorization header of every request it
// forwards.
type headerRecorder struct {
	mu      sync.Mutex
	headers []string
}

func (r *headerRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.headers = append(r.headers, req.Header.Get("Authorization"))
	r.mu.Unlock()
	return http.DefaultTransport.RoundTrip(req)
}

func (r *headerRecorder) last() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.headers[len(r.headers)-1]
}

// A catalog keeps working after its first token expires: it asks the auth
// source on every request, and the cache fetches a new token. The tokens are
// real Keycloak tokens whose Expiry is cut to a second, so the test need not
// wait out Keycloak's token lifespan. The cache's early expiry is cut to a
// millisecond too (0 would mean oauth2's default of 10 seconds).
func TestIntegrationCatalogV1_RefreshesExpiredToken(t *testing.T) {
	t.Parallel()

	project := MustCreateProject(t, sharedClient)
	_, wh := MustCreateWarehouse(t, sharedClient, project)

	const lifetime = time.Second
	src := newCountingTokenSource(false)
	shortLived := tokenSourceFunc(func() (*oauth2.Token, error) {
		tok, err := src.Token()
		if err != nil {
			return nil, err
		}
		tok.Expiry = time.Now().Add(lifetime)
		return tok, nil
	})
	c, err := client.NewWithAuthSource(
		t.Context(),
		os.Getenv("LAKEKEEPER_BASE_URL"),
		&core.TokenSourceAuthSource{TokenSource: oauth2.ReuseTokenSourceWithExpiry(nil, shortLived, time.Millisecond)},
	)
	require.NoError(t, err)

	rec := &headerRecorder{}
	cat, err := c.CatalogV1(t.Context(), project, wh, rest.WithCustomTransport(rec))
	require.NoError(t, err)
	_, err = cat.ListNamespaces(t.Context(), nil)
	require.NoError(t, err)
	first := rec.last()
	require.Equal(t, int32(1), src.calls.Load(), "the catalog reuses the cached token while it is valid")

	time.Sleep(lifetime + 100*time.Millisecond)

	_, err = cat.ListNamespaces(t.Context(), nil)
	require.NoError(t, err, "the catalog must keep working after the first token expired")
	assert.Equal(t, int32(2), src.calls.Load(), "the expired token must be replaced")
	assert.NotEqual(t, first, rec.last(), "the request after expiry must carry the new token")
}

// The test realm's Keycloak binds the token to the resource indicator
// (RFC 8707), the server URL: it becomes the token's only audience. The
// server accepts that audience, so the token still works. An identity
// provider that ignores the parameter issues a token that works too, so only
// the aud check shows that the token is bound.
func TestIntegrationOAuthClientCredentials_Resource(t *testing.T) {
	t.Parallel()

	baseURL := os.Getenv("LAKEKEEPER_BASE_URL")
	c, err := lakekeeper.NewOAuthClientCredentials(
		t.Context(),
		baseURL,
		os.Getenv("LAKEKEEPER_TOKEN_URL"),
		os.Getenv("LAKEKEEPER_CLIENT_ID"),
		os.Getenv("LAKEKEEPER_CLIENT_SECRET"),
		strings.Fields(os.Getenv("LAKEKEEPER_SCOPE")),
		lakekeeper.WithResource(baseURL),
	)
	require.NoError(t, err)

	token, err := c.AuthSource().GetToken(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{baseURL}, tokenAudience(t, token))

	got, err := c.Users.Whoami(t.Context())
	require.NoError(t, err)
	want, err := sharedClient.Users.Whoami(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want.GetId(), got.GetId())
}

// tokenAudience returns the aud claim of a JWT, without verifying it. RFC
// 7519 allows a single audience as a string; Keycloak sends one that way.
func tokenAudience(t *testing.T, token string) []string {
	t.Helper()
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3, "a JWT has three parts")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		Aud json.RawMessage `json:"aud"`
	}
	require.NoError(t, json.Unmarshal(payload, &claims))

	var aud []string
	if json.Unmarshal(claims.Aud, &aud) == nil {
		return aud
	}
	var one string
	require.NoError(t, json.Unmarshal(claims.Aud, &one), "aud is a string or an array of strings")
	return []string{one}
}
