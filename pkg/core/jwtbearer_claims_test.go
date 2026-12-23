package core_test

import (
	"context"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

// exp is iat plus the lifetime: 2 minutes by default. A lifetime of 10
// seconds or less, iat's backdate, or over an hour is a configuration error.
func TestJWTBearerConfig_Lifetime(t *testing.T) {
	t.Parallel()

	assertionLifetime := func(t *testing.T, cfg *core.JWTBearerConfig, reqs *testutil.TokenRequests) time.Duration {
		t.Helper()
		src, err := cfg.TokenSource(context.Background())
		require.NoError(t, err)
		_, err = src.Token()
		require.NoError(t, err)
		_, claims := parseAssertion(t, reqs.Last(t), cfg.Key.Public(), jwt.SigningMethodRS256)
		iat, err := claims.GetIssuedAt()
		require.NoError(t, err)
		exp, err := claims.GetExpirationTime()
		require.NoError(t, err)
		return exp.Sub(iat.Time)
	}

	t.Run("defaults to 2 minutes", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		assert.Equal(t, 2*time.Minute, assertionLifetime(t, cfg, reqs))
	})

	for _, lifetime := range []time.Duration{11 * time.Second, 90 * time.Second, time.Hour} {
		t.Run("uses a custom lifetime of "+lifetime.String(), func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
			cfg.Lifetime = lifetime
			assert.Equal(t, lifetime, assertionLifetime(t, cfg, reqs))
		})
	}

	// iat lies 10 seconds back, so a lifetime of 10 seconds or less gives an
	// assertion that has expired when it is sent.
	for _, lifetime := range []time.Duration{-time.Second, time.Second, 10 * time.Second, time.Hour + time.Second} {
		t.Run("rejects a lifetime of "+lifetime.String()+" before any request", func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
			cfg.Lifetime = lifetime

			_, err := cfg.TokenSource(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), "Lifetime must be more than 10s and at most 1h0m0s")

			_, err = core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "Lifetime")
			assert.Zero(t, reqs.Len())
		})
	}
}

func TestJWTBearerConfig_ExtraClaims(t *testing.T) {
	t.Parallel()

	t.Run("arrive in the assertion", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		key := newRSAKey(t)
		cfg := baseJWTBearerConfig(t, key, tokenURL)
		cfg.ExtraClaims = map[string]any{
			"tenant": "acme",
			"level":  3,
			"groups": []string{"a", "b"},
		}

		_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.NoError(t, err)

		_, claims := parseAssertion(t, reqs.Last(t), &key.PublicKey, jwt.SigningMethodRS256)
		assert.Equal(t, "acme", claims["tenant"])
		assert.InDelta(t, 3, claims["level"], 0)
		assert.Equal(t, []any{"a", "b"}, claims["groups"])
		// The standard claims stay.
		assert.Equal(t, "issuer.test", claims["iss"])
		assert.Equal(t, "sa-1", claims["sub"])
	})

	t.Run("do not change the caller's map", func(t *testing.T) {
		t.Parallel()
		tokenURL, _ := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		cfg.ExtraClaims = map[string]any{"tenant": "acme"}

		_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"tenant": "acme"}, cfg.ExtraClaims)
	})

	t.Run("allow a scope claim next to Scopes", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		key := newRSAKey(t)
		cfg := baseJWTBearerConfig(t, key, tokenURL)
		cfg.Scopes = []string{"openid"}
		cfg.ExtraClaims = map[string]any{"scope": "openid"}

		_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.NoError(t, err)

		form := reqs.Last(t)
		assert.Equal(t, "openid", form.Get("scope"))
		_, claims := parseAssertion(t, form, &key.PublicKey, jwt.SigningMethodRS256)
		assert.Equal(t, "openid", claims["scope"])
	})

	t.Run("reject every name the SDK sets, before any request", func(t *testing.T) {
		t.Parallel()
		for _, name := range []string{"iss", "sub", "aud", "jti", "iat", "exp"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
				cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
				cfg.ExtraClaims = map[string]any{name: "x"}

				_, err := cfg.TokenSource(context.Background())
				require.Error(t, err)
				assert.Contains(t, err.Error(), name)

				_, err = core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
				require.Error(t, err)
				assert.Contains(t, err.Error(), name)
				assert.Zero(t, reqs.Len())
			})
		}
	})

	t.Run("name all reserved names in one error", func(t *testing.T) {
		t.Parallel()
		tokenURL, _ := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		cfg.ExtraClaims = map[string]any{"jti": 1, "iss": 2, "ok": 3}

		_, err := cfg.TokenSource(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "iss, jti")
		assert.NotContains(t, err.Error(), "ok")
	})

	t.Run("reject a value that cannot be a JSON claim, before any request", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		cfg.ExtraClaims = map[string]any{"bad": make(chan int)}

		_, err := cfg.TokenSource(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "bad")
		assert.Zero(t, reqs.Len())
	})
}
