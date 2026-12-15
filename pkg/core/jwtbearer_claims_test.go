package core

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The scope parameter is sent space-joined, only when scopes are set, and
// never as a claim.
func TestJWTBearerConfig_Scopes(t *testing.T) {
	t.Parallel()

	t.Run("sends scope space-joined and no scope claim", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		key := newRSAKey(t)
		cfg := baseJWTBearerConfig(t, key, endpoint.URL)
		cfg.Scopes = []string{"openid", "profile"}

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)

		form := endpoint.Last(t).Form
		assert.Equal(t, "openid profile", form.Get("scope"))
		_, claims := parseAssertion(t, form, &key.PublicKey, jwt.SigningMethodRS256)
		assert.NotContains(t, claims, "scope")
	})

	t.Run("sends no scope without scopes", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)

		assert.False(t, endpoint.Last(t).Form.Has("scope"))
	})
}

// exp is iat plus the lifetime: 5 minutes by default.
func TestJWTBearerConfig_Lifetime(t *testing.T) {
	t.Parallel()

	assertionLifetime := func(t *testing.T, cfg *JWTBearerConfig, endpoint *jwtEndpoint) time.Duration {
		t.Helper()
		src, err := cfg.TokenSource(context.Background())
		require.NoError(t, err)
		_, err = src.Token()
		require.NoError(t, err)
		_, claims := parseAssertion(t, endpoint.Last(t).Form, cfg.Key.Public(), jwt.SigningMethodRS256)
		iat, err := claims.GetIssuedAt()
		require.NoError(t, err)
		exp, err := claims.GetExpirationTime()
		require.NoError(t, err)
		return exp.Sub(iat.Time)
	}

	t.Run("defaults to 5 minutes", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
		assert.Equal(t, 5*time.Minute, assertionLifetime(t, cfg, endpoint))
	})

	t.Run("uses a custom lifetime", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
		cfg.Lifetime = 90 * time.Second
		assert.Equal(t, 90*time.Second, assertionLifetime(t, cfg, endpoint))
	})

	t.Run("rejects a negative lifetime before any request", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
		cfg.Lifetime = -time.Second

		_, err := cfg.TokenSource(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Lifetime")

		_, err = NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "Lifetime")
		assert.Empty(t, endpoint.Requests())
	})
}

func TestJWTBearerConfig_ExtraClaims(t *testing.T) {
	t.Parallel()

	t.Run("arrive in the assertion", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		key := newRSAKey(t)
		cfg := baseJWTBearerConfig(t, key, endpoint.URL)
		cfg.ExtraClaims = map[string]any{
			"tenant": "acme",
			"level":  3,
			"groups": []string{"a", "b"},
		}

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)

		_, claims := parseAssertion(t, endpoint.Last(t).Form, &key.PublicKey, jwt.SigningMethodRS256)
		assert.Equal(t, "acme", claims["tenant"])
		assert.InDelta(t, 3, claims["level"], 0)
		assert.Equal(t, []any{"a", "b"}, claims["groups"])
		// The standard claims stay.
		assert.Equal(t, "issuer.test", claims["iss"])
		assert.Equal(t, "sa-1", claims["sub"])
	})

	t.Run("do not change the caller's map", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
		cfg.ExtraClaims = map[string]any{"tenant": "acme"}

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"tenant": "acme"}, cfg.ExtraClaims)
	})

	t.Run("allow a scope claim next to Scopes", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		key := newRSAKey(t)
		cfg := baseJWTBearerConfig(t, key, endpoint.URL)
		cfg.Scopes = []string{"openid"}
		cfg.ExtraClaims = map[string]any{"scope": "openid"}

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)

		form := endpoint.Last(t).Form
		assert.Equal(t, "openid", form.Get("scope"))
		_, claims := parseAssertion(t, form, &key.PublicKey, jwt.SigningMethodRS256)
		assert.Equal(t, "openid", claims["scope"])
	})

	t.Run("reject every name the SDK sets, before any request", func(t *testing.T) {
		t.Parallel()
		for _, name := range []string{"iss", "sub", "aud", "jti", "iat", "exp"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				endpoint := newJWTEndpoint(t)
				cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
				cfg.ExtraClaims = map[string]any{name: "x"}

				_, err := cfg.TokenSource(context.Background())
				require.Error(t, err)
				assert.Contains(t, err.Error(), name)

				_, err = NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
				require.Error(t, err)
				assert.Contains(t, err.Error(), name)
				assert.Empty(t, endpoint.Requests())
			})
		}
	})

	t.Run("name all reserved names in one error", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
		cfg.ExtraClaims = map[string]any{"jti": 1, "iss": 2, "ok": 3}

		_, err := cfg.TokenSource(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "iss, jti")
		assert.NotContains(t, err.Error(), "ok")
	})

	t.Run("reject a value that cannot be a JSON claim, before any request", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
		cfg.ExtraClaims = map[string]any{"bad": make(chan int)}

		_, err := cfg.TokenSource(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bad")
		assert.Empty(t, endpoint.Requests())
	})
}
