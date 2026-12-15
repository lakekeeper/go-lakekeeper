//go:build integration

package integration

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
)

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
