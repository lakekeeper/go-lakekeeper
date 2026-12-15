package core

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// The token request is a JWT bearer grant whose assertion, signed with RS256
// by the configured key, names the configured issuer, subject and a single
// audience.
func TestJWTBearerConfig_TokenSource_Assertion(t *testing.T) {
	t.Parallel()
	key := newRSAKey(t)
	endpoint := newJWTEndpoint(t)
	cfg := baseJWTBearerConfig(t, key, endpoint.URL)

	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	tok, err := ts.Token()
	require.NoError(t, err)
	assert.Equal(t, "token-1", tok.AccessToken)
	assert.Equal(t, "Bearer", tok.TokenType)

	form := endpoint.Last(t).Form
	assert.Equal(t, "urn:ietf:params:oauth:grant-type:jwt-bearer", form.Get("grant_type"))
	header, claims := parseAssertion(t, form, &key.PublicKey, jwt.SigningMethodRS256)
	assert.Equal(t, "RS256", header["alg"])
	assert.Equal(t, "JWT", header["typ"])
	assert.Equal(t, "issuer.test", claims["iss"])
	assert.Equal(t, "sa-1", claims["sub"])
	aud, ok := claims["aud"].(string)
	require.True(t, ok, "aud is a single string, got %T", claims["aud"])
	assert.Equal(t, "https://idp.test/realms/x", aud)
}

// The assertion carries a kid header only when KeyID is set.
func TestJWTBearerConfig_TokenSource_KeyID(t *testing.T) {
	t.Parallel()
	for name, keyID := range map[string]string{"without KeyID": "", "with KeyID": "key-7"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			key := newRSAKey(t)
			endpoint := newJWTEndpoint(t)
			cfg := baseJWTBearerConfig(t, key, endpoint.URL)
			cfg.KeyID = keyID

			ts, err := cfg.TokenSource(context.Background())
			require.NoError(t, err)
			_, err = ts.Token()
			require.NoError(t, err)

			header, _ := parseAssertion(t, endpoint.Last(t).Form, &key.PublicKey, jwt.SigningMethodRS256)
			if keyID == "" {
				assert.NotContains(t, header, "kid")
			} else {
				assert.Equal(t, keyID, header["kid"])
			}
		})
	}
}

// The assertion's iat is 10 seconds before the fetch, so an identity
// provider whose clock runs a little behind still accepts it, and exp is 5
// minutes after iat.
func TestJWTBearerConfig_TokenSource_Times(t *testing.T) {
	t.Parallel()
	key := newRSAKey(t)
	endpoint := newJWTEndpoint(t)
	cfg := baseJWTBearerConfig(t, key, endpoint.URL)

	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	before := time.Now()
	_, err = ts.Token()
	require.NoError(t, err)
	after := time.Now()

	_, claims := parseAssertion(t, endpoint.Last(t).Form, &key.PublicKey, jwt.SigningMethodRS256)
	iat, err := claims.GetIssuedAt()
	require.NoError(t, err)
	exp, err := claims.GetExpirationTime()
	require.NoError(t, err)
	// iat and exp have whole seconds: allow one second of truncation.
	assert.WithinRange(t, iat.Time,
		before.Add(-10*time.Second).Truncate(time.Second), after.Add(-10*time.Second))
	assert.Equal(t, 5*time.Minute, exp.Sub(iat.Time))
}

// Every fetch signs a new assertion with a new jti, and a refresh token in
// the response is never sent back.
func TestJWTBearerConfig_TokenSource_NewAssertionPerFetch(t *testing.T) {
	t.Parallel()
	key := newRSAKey(t)
	endpoint := newJWTEndpoint(t, withExpiresIn(1), withRefreshToken("rt-1"))
	cfg := baseJWTBearerConfig(t, key, endpoint.URL)

	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	for i := 1; i <= 3; i++ {
		tok, err := ts.Token()
		require.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("token-%d", i), tok.AccessToken)
		assert.Empty(t, tok.RefreshToken, "the refresh token is ignored")
	}

	reqs := endpoint.Requests()
	require.Len(t, reqs, 3)
	jtis := map[string]bool{}
	for _, req := range reqs {
		assert.Equal(t, "urn:ietf:params:oauth:grant-type:jwt-bearer", req.Form.Get("grant_type"),
			"a refresh runs the JWT bearer grant again")
		assert.NotContains(t, req.Form, "refresh_token")
		_, claims := parseAssertion(t, req.Form, &key.PublicKey, jwt.SigningMethodRS256)
		jti, ok := claims["jti"].(string)
		require.True(t, ok, "jti is a string, got %T", claims["jti"])
		assert.Len(t, jti, 36, "jti is a UUID: %q", jti)
		jtis[jti] = true
	}
	assert.Len(t, jtis, 3, "every assertion has a new jti")
}

// With a client ID, the form carries client_id and client_secret; without
// one, the request carries no client authentication at all: no client_id
// and no Authorization header.
func TestJWTBearerConfig_TokenSource_ClientAuthentication(t *testing.T) {
	t.Parallel()

	t.Run("with a client ID", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
		cfg.ClientID, cfg.ClientSecret = "client-1", "secret-1"

		ts, err := cfg.TokenSource(context.Background())
		require.NoError(t, err)
		_, err = ts.Token()
		require.NoError(t, err)

		req := endpoint.Last(t)
		assert.Equal(t, "client-1", req.Form.Get("client_id"))
		assert.Equal(t, "secret-1", req.Form.Get("client_secret"))
		assert.Empty(t, req.Header.Values("Authorization"))
	})

	t.Run("without a client ID", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
		cfg.ClientSecret = "ignored"

		ts, err := cfg.TokenSource(context.Background())
		require.NoError(t, err)
		_, err = ts.Token()
		require.NoError(t, err)

		req := endpoint.Last(t)
		assert.NotContains(t, req.Form, "client_id")
		assert.NotContains(t, req.Form, "client_secret")
		assert.Empty(t, req.Header.Values("Authorization"), "no Authorization header, not even an empty one")
	})
}

// Each missing required input fails TokenSource and NewJWTBearerAuthSource
// with an error naming it, before any request is sent.
func TestJWTBearerConfig_MissingRequiredInput(t *testing.T) {
	t.Parallel()
	for field, clear := range map[string]func(*JWTBearerConfig){
		"Key":      func(c *JWTBearerConfig) { c.Key = nil },
		"Issuer":   func(c *JWTBearerConfig) { c.Issuer = "" },
		"Subject":  func(c *JWTBearerConfig) { c.Subject = "" },
		"Audience": func(c *JWTBearerConfig) { c.Audience = "" },
		"TokenURL": func(c *JWTBearerConfig) { c.TokenURL = "" },
	} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			endpoint := newJWTEndpoint(t)
			cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)
			clear(cfg)

			_, err := cfg.TokenSource(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), field+" is required")

			_, err = NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
			require.Error(t, err)
			assert.Contains(t, err.Error(), field+" is required")

			assert.Empty(t, endpoint.Requests(), "no token request is sent")
		})
	}

	t.Run("relative TokenURL", func(t *testing.T) {
		t.Parallel()
		cfg := baseJWTBearerConfig(t, newRSAKey(t), "/token")
		_, err := cfg.TokenSource(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "TokenURL")
	})

	t.Run("nil config", func(t *testing.T) {
		t.Parallel()
		_, err := NewJWTBearerAuthSource(context.Background(), nil, TokenKindAccess)
		require.Error(t, err)
	})
}

// NewJWTBearerAuthSource fetches the first token at construction, sends it
// as a Bearer token and reuses it while it is valid.
func TestNewJWTBearerAuthSource(t *testing.T) {
	t.Parallel()

	t.Run("fetches the first token and reuses it", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

		as, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)
		require.Len(t, endpoint.Requests(), 1, "the first token is fetched at construction")
		for range 2 {
			key, value, err := as.Header(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "Authorization", key)
			assert.Equal(t, "Bearer token-1", value)
		}
		assert.Len(t, endpoint.Requests(), 1)
	})

	t.Run("signs a new assertion on refresh, after ctx ends", func(t *testing.T) {
		t.Parallel()
		key := newRSAKey(t)
		endpoint := newJWTEndpoint(t, withExpiresIn(1), withRefreshToken("rt-1"))
		cfg := baseJWTBearerConfig(t, key, endpoint.URL)
		ctx, cancel := context.WithCancel(context.Background())

		as, err := NewJWTBearerAuthSource(ctx, cfg, TokenKindAccess)
		require.NoError(t, err)
		cancel()
		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer token-2", value)

		reqs := endpoint.Requests()
		require.Len(t, reqs, 2)
		assert.NotContains(t, reqs[1].Form, "refresh_token")
		_, first := parseAssertion(t, reqs[0].Form, &key.PublicKey, jwt.SigningMethodRS256)
		_, second := parseAssertion(t, reqs[1].Form, &key.PublicKey, jwt.SigningMethodRS256)
		assert.NotEqual(t, first["jti"], second["jti"])
	})

	t.Run("later changes to the config have no effect", func(t *testing.T) {
		t.Parallel()
		key := newRSAKey(t)
		endpoint := newJWTEndpoint(t, withExpiresIn(1))
		cfg := baseJWTBearerConfig(t, key, endpoint.URL)

		as, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)
		cfg.Subject = "changed"
		_, _, err = as.Header(context.Background())
		require.NoError(t, err)

		_, claims := parseAssertion(t, endpoint.Last(t).Form, &key.PublicKey, jwt.SigningMethodRS256)
		assert.Equal(t, "sa-1", claims["sub"])
	})

	t.Run("rejects TokenKindID", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "TokenKindID")
		assert.Empty(t, endpoint.Requests())
	})

	t.Run("rejects a token that is no Bearer token", func(t *testing.T) {
		t.Parallel()
		endpoint := newJWTEndpoint(t, withTokenType("DPoP"))
		cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

		_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "token_type")
	})
}

// A failed token request is an *oauth2.RetrieveError: a 429 or 5xx is
// transient, so the client retries it, and a 4xx is not.
func TestNewJWTBearerAuthSource_TokenEndpointErrors(t *testing.T) {
	t.Parallel()
	for status, transient := range map[int]bool{
		http.StatusTooManyRequests:     true,
		http.StatusInternalServerError: true,
		http.StatusServiceUnavailable:  true,
		http.StatusBadRequest:          false,
		http.StatusUnauthorized:        false,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			endpoint := newJWTEndpoint(t, withStatus(status))
			cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

			_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
			require.Error(t, err)
			var retrieveErr *oauth2.RetrieveError
			require.ErrorAs(t, err, &retrieveErr)
			assert.Equal(t, status, retrieveErr.Response.StatusCode)
			if status == http.StatusBadRequest {
				assert.Equal(t, "invalid_request", retrieveErr.ErrorCode)
			}
			assert.Equal(t, transient, (&AuthSourceError{Err: err}).Transient())

			ts, err := cfg.TokenSource(context.Background())
			require.NoError(t, err)
			_, err = ts.Token()
			require.Error(t, err)
			assert.Equal(t, transient, (&AuthSourceError{Err: err}).Transient())
		})
	}
}

// Without an oauth2.HTTPClient in ctx, every token fetch is bounded by
// defaultTokenFetchTimeout, so a token endpoint that never answers fails the
// fetch with a transient error. Not parallel: it shortens the package-level
// timeout.
func TestJWTBearer_DefaultTimeout(t *testing.T) {
	saved := defaultTokenFetchTimeout
	defaultTokenFetchTimeout = 200 * time.Millisecond
	t.Cleanup(func() { defaultTokenFetchTimeout = saved })

	t.Run("NewJWTBearerAuthSource", func(t *testing.T) {
		cfg := baseJWTBearerConfig(t, newRSAKey(t), hangingJWTEndpoint(t))
		err := within(t, func() error {
			_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
			return err
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "initial token fetch failed")
		assert.True(t, (&AuthSourceError{Err: err}).Transient(), "a timeout is transient: %v", err)
	})

	t.Run("TokenSource", func(t *testing.T) {
		cfg := baseJWTBearerConfig(t, newRSAKey(t), hangingJWTEndpoint(t))
		ts, err := cfg.TokenSource(context.Background())
		require.NoError(t, err)
		err = within(t, func() error {
			_, err := ts.Token()
			return err
		})
		require.Error(t, err)
		assert.True(t, (&AuthSourceError{Err: err}).Transient(), "a timeout is transient: %v", err)
	})

	t.Run("a ctx client with Timeout is used unchanged", func(t *testing.T) {
		ctxClient := &http.Client{Timeout: 100 * time.Millisecond}
		ctx := context.WithValue(context.Background(), oauth2.HTTPClient, ctxClient)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), hangingJWTEndpoint(t))
		defaultTokenFetchTimeout = time.Hour
		t.Cleanup(func() { defaultTokenFetchTimeout = 200 * time.Millisecond })
		err := within(t, func() error {
			_, err := NewJWTBearerAuthSource(ctx, cfg, TokenKindAccess)
			return err
		})
		require.Error(t, err)
	})
}

// A key of a type that no algorithm signs with fails TokenSource and
// NewJWTBearerAuthSource before any request is sent.
func TestJWTBearerConfig_UnsupportedKey(t *testing.T) {
	t.Parallel()
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	for name, key := range map[string]crypto.Signer{
		"Ed25519":     edKey,
		"EC on P-224": newECKey(t, elliptic.P224()),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			endpoint := newJWTEndpoint(t)
			cfg := baseJWTBearerConfig(t, key, endpoint.URL)

			_, err := cfg.TokenSource(context.Background())
			require.Error(t, err)
			_, err = NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
			require.Error(t, err)
			assert.Empty(t, endpoint.Requests())
		})
	}
}

// The token keeps the response's other fields, such as id_token, as extra
// fields.
func TestJWTBearerConfig_TokenSource_KeepsIDToken(t *testing.T) {
	t.Parallel()
	endpoint := newJWTEndpoint(t, withEndpointIDToken(func(n int32) string { return fmt.Sprintf("id-%d", n) }))
	cfg := baseJWTBearerConfig(t, newRSAKey(t), endpoint.URL)

	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	tok, err := ts.Token()
	require.NoError(t, err)
	assert.Equal(t, "id-1", tok.Extra("id_token"))
}
