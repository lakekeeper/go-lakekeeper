package core

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/testutil/jwttest"
)

// With TokenKindID, NewJWTBearerAuthSource sends the ID token, caches it
// until it nears its own exp rather than the access token's expiry, and
// fails at construction when the token response carries no ID token.
func TestNewJWTBearerAuthSource_IDToken(t *testing.T) {
	t.Parallel()

	// idTokens issues ID tokens that expire at exp and differ per fetch.
	idTokens := func(t *testing.T, exp time.Time) func(n int32) string {
		t.Helper()
		return func(n int32) string {
			return jwttest.Unsigned(t, map[string]any{"exp": exp.Unix(), "jti": strconv.Itoa(int(n))})
		}
	}

	t.Run("sends the ID token and reuses it while it is valid", func(t *testing.T) {
		t.Parallel()
		issue := idTokens(t, time.Now().Add(time.Hour))
		endpoint := newJWTEndpoint(t, withExpiresIn(3600), withEndpointIDToken(issue))
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

		as, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindID)
		require.NoError(t, err)
		for range 2 {
			_, value, err := as.Header(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "Bearer "+issue(1), value)
		}
		assert.Len(t, endpoint.Requests(), 1)
	})

	t.Run("refreshes before the ID token expires, while the access token is valid", func(t *testing.T) {
		t.Parallel()
		// Expires in 8 s: inside the 10 s refresh window, outside the 5 s
		// margin Header refuses. The access token stays valid for an hour.
		issue := idTokens(t, time.Now().Add(8*time.Second))
		endpoint := newJWTEndpoint(t, withExpiresIn(3600), withEndpointIDToken(issue))
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

		as, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindID)
		require.NoError(t, err)
		before := len(endpoint.Requests())

		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		n := len(endpoint.Requests())
		assert.Greater(t, n, before, "the cache must fetch again before the ID token expires")
		assert.Equal(t, "Bearer "+issue(int32(n)), value)
	})

	t.Run("fails at construction without an ID token", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no id_token")
		assert.Len(t, endpoint.Requests(), 1)
	})

	t.Run("fails at construction on an ID token that is no JWT", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t, withEndpointIDToken(func(int32) string { return "opaque" }))
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a JWT")
	})
}
