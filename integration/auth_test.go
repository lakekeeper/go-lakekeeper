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
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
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
// source is told to send it. The access token is replaced with garbage, so
// the request can only succeed if the ID token was sent.
func TestIntegrationTokenSourceAuthSource_IDToken(t *testing.T) {
	t.Parallel()

	src := newCountingTokenSource(true)
	idTokenOnly := oauth2.TokenSource(tokenSourceFunc(func() (*oauth2.Token, error) {
		tok, err := src.Token()
		if err != nil {
			return nil, err
		}
		idToken, _ := tok.Extra("id_token").(string)
		require.NotEmpty(t, idToken, "Keycloak returned no id_token for scope openid")
		return (&oauth2.Token{
			AccessToken: "not-a-token",
			TokenType:   "Bearer",
			Expiry:      tok.Expiry,
		}).WithExtra(map[string]any{"id_token": idToken}), nil
	}))

	c, err := client.NewWithAuthSource(
		t.Context(),
		os.Getenv("LAKEKEEPER_BASE_URL"),
		&core.TokenSourceAuthSource{TokenSource: idTokenOnly, TokenKind: core.TokenKindID},
	)
	require.NoError(t, err)

	got, err := c.Users.Whoami(t.Context())
	require.NoError(t, err)
	want, err := sharedClient.Users.Whoami(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want.GetId(), got.GetId(), "the ID token identifies the same user as the access token")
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

// A catalog asks the auth source for its header on every request, so a
// catalog that outlives its first token keeps working. The token source here
// fetches a new token on every call, which stands in for expiry.
func TestIntegrationCatalogV1_RefreshesToken(t *testing.T) {
	t.Parallel()

	_, wh := MustCreateWarehouse(t, sharedClient, defaultProjectID)

	src := newCountingTokenSource(false)
	c, err := client.NewWithAuthSource(
		t.Context(),
		os.Getenv("LAKEKEEPER_BASE_URL"),
		&core.TokenSourceAuthSource{TokenSource: src},
	)
	require.NoError(t, err)

	cat, err := c.CatalogV1(t.Context(), defaultProjectID, wh)
	require.NoError(t, err)

	before := src.calls.Load()
	_, err = cat.ListNamespaces(t.Context(), nil)
	require.NoError(t, err)
	assert.Greater(t, src.calls.Load(), before, "the catalog must ask for a token per request, not reuse the first one")
}
