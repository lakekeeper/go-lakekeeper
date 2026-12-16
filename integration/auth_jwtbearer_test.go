//go:build integration

package integration

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
)

// jwtBearerUserID is the server's ID of the user the realm import links to
// the JWT bearer grant's test issuer and subject.
const jwtBearerUserID = "oidc~5b0d8f3e-6c1a-4f4e-9d52-0e7a2c9b4f11"

// jwtBearerTestConfig returns a JWT bearer grant config for the service
// account that the realm import (tests/keycloak-realm.json) links to the
// test key pair in tests/jwt-bearer.
func jwtBearerTestConfig(t *testing.T) core.JWTBearerConfig {
	t.Helper()
	pemData, err := os.ReadFile("../tests/jwt-bearer/private-key.pem")
	require.NoError(t, err)
	key, err := core.ParsePrivateKeyPEM(pemData)
	require.NoError(t, err)
	tokenURL := os.Getenv("LAKEKEEPER_TOKEN_URL")
	return core.JWTBearerConfig{
		Key:      key,
		Issuer:   "https://jwt-issuer.example.test",
		Subject:  "jwt-bearer-sa",
		Audience: tokenURL,
		TokenURL: tokenURL,
		// Keycloak lets only confidential clients use the grant.
		ClientID:     "lakekeeper-jwt-bearer",
		ClientSecret: "jwt-bearer-test-secret",
	}
}

// A service account that holds an RSA key logs in through the JWT bearer
// grant at Keycloak, and the server accepts its access token.
func TestIntegrationNewWithJWTBearer(t *testing.T) {
	t.Parallel()

	cfg := jwtBearerTestConfig(t)
	c, err := client.NewWithJWTBearer(t.Context(), os.Getenv("LAKEKEEPER_BASE_URL"), &cfg)
	require.NoError(t, err)

	registerJWTBearerUser(t, c)
	got, err := c.Users.Whoami(t.Context())
	require.NoError(t, err)
	assert.Equal(t, jwtBearerUserID, got.GetId())
}

// The token source feeds client.NewWithAuthSource the same way.
func TestIntegrationNewJWTBearerAuthSource(t *testing.T) {
	t.Parallel()

	cfg := jwtBearerTestConfig(t)
	as, err := core.NewJWTBearerAuthSource(t.Context(), &cfg, core.TokenKindAccess)
	require.NoError(t, err)

	c, err := client.NewWithAuthSource(t.Context(), os.Getenv("LAKEKEEPER_BASE_URL"), as)
	require.NoError(t, err)

	registerJWTBearerUser(t, c)
	got, err := c.Users.Whoami(t.Context())
	require.NoError(t, err)
	assert.Equal(t, jwtBearerUserID, got.GetId())
}

// registerJWTBearerUser registers the user c logs in as with the server,
// which knows a user only once it is registered. Registering again updates
// the user, so tests that log in as the same user can run in parallel. The
// user is not deleted: a parallel test may still use it.
func registerJWTBearerUser(t *testing.T, c *client.Client) {
	t.Helper()
	req := managementv1.NewCreateUserRequest()
	req.SetUpdateIfExists(true)
	user, err := c.Users.Create(t.Context(), req)
	require.NoError(t, err)
	require.Equal(t, jwtBearerUserID, user.GetId(), "the token identifies the service account's user")
}

// NewJWTBearerAuthSource with TokenKindID and the openid scope sends
// Keycloak's ID token, which the server accepts for the same user.
func TestIntegrationNewJWTBearerAuthSource_IDToken(t *testing.T) {
	t.Parallel()

	cfg := jwtBearerTestConfig(t)
	cfg.Scopes = []string{"openid"}
	as, err := core.NewJWTBearerAuthSource(t.Context(), &cfg, core.TokenKindID)
	require.NoError(t, err)

	c, err := client.NewWithAuthSource(t.Context(), os.Getenv("LAKEKEEPER_BASE_URL"), as)
	require.NoError(t, err)

	registerJWTBearerUser(t, c)
	got, err := c.Users.Whoami(t.Context())
	require.NoError(t, err)
	assert.Equal(t, jwtBearerUserID, got.GetId())

	sent, err := as.GetToken(t.Context())
	require.NoError(t, err)
	tok, err := as.TokenSource.Token()
	require.NoError(t, err)
	assert.Equal(t, tok.Extra("id_token"), sent, "the ID token is sent, not the access token")
}
