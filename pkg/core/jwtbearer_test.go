package core_test

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil/jwttest"
)

const jwtBearerGrantType = "urn:ietf:params:oauth:grant-type:jwt-bearer"

// signedIn logs in with cfg and returns the token request the token endpoint
// received.
func signedIn(t *testing.T, cfg *core.JWTBearerConfig, reqs *testutil.TokenRequests) (form url.Values, header http.Header) {
	t.Helper()
	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	_, err = ts.Token()
	require.NoError(t, err)
	return reqs.Last(t), reqs.LastHeader(t)
}

// The token request is a JWT bearer grant whose assertion, signed with RS256
// by the configured key, names the configured issuer, subject and a single
// audience.
func TestJWTBearerConfig_TokenSource_Assertion(t *testing.T) {
	t.Parallel()
	key := newRSAKey(t)
	tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
	cfg := baseJWTBearerConfig(t, key, tokenURL)

	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	tok, err := ts.Token()
	require.NoError(t, err)
	assert.Equal(t, "token-1", tok.AccessToken)
	assert.Equal(t, "Bearer", tok.TokenType)

	form := reqs.Last(t)
	assert.Equal(t, jwtBearerGrantType, form.Get("grant_type"))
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
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, key, tokenURL)
			cfg.KeyID = keyID

			form, _ := signedIn(t, cfg, reqs)

			header, _ := parseAssertion(t, form, &key.PublicKey, jwt.SigningMethodRS256)
			if keyID == "" {
				assert.NotContains(t, header, "kid")
			} else {
				assert.Equal(t, keyID, header["kid"])
			}
		})
	}
}

// The assertion's iat is 10 seconds before the fetch, so an identity
// provider whose clock runs a little behind still accepts it, and exp is 2
// minutes after iat.
func TestJWTBearerConfig_TokenSource_Times(t *testing.T) {
	t.Parallel()
	key := newRSAKey(t)
	tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
	cfg := baseJWTBearerConfig(t, key, tokenURL)

	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	before := time.Now()
	_, err = ts.Token()
	require.NoError(t, err)
	after := time.Now()

	_, claims := parseAssertion(t, reqs.Last(t), &key.PublicKey, jwt.SigningMethodRS256)
	iat, err := claims.GetIssuedAt()
	require.NoError(t, err)
	exp, err := claims.GetExpirationTime()
	require.NoError(t, err)
	// iat and exp have whole seconds: allow one second of truncation.
	assert.WithinRange(t, iat.Time,
		before.Add(-10*time.Second).Truncate(time.Second), after.Add(-10*time.Second))
	assert.Equal(t, 2*time.Minute, exp.Sub(iat.Time))
}

// Every fetch signs a new assertion with a new jti, and a refresh token in
// the response is never sent back.
func TestJWTBearerConfig_TokenSource_NewAssertionPerFetch(t *testing.T) {
	t.Parallel()
	key := newRSAKey(t)
	tokenURL, reqs := testutil.TokenEndpoint(t, time.Second, testutil.WithTokenRefreshToken("rt-1"))
	cfg := baseJWTBearerConfig(t, key, tokenURL)

	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	for i := 1; i <= 3; i++ {
		tok, err := ts.Token()
		require.NoError(t, err)
		assert.Equal(t, fmt.Sprintf("token-%d", i), tok.AccessToken)
		assert.Empty(t, tok.RefreshToken, "the refresh token is ignored")
	}

	forms := reqs.All()
	require.Len(t, forms, 3)
	jtis := map[string]bool{}
	for _, form := range forms {
		assert.Equal(t, jwtBearerGrantType, form.Get("grant_type"),
			"a refresh runs the JWT bearer grant again")
		assert.NotContains(t, form, "refresh_token")
		_, claims := parseAssertion(t, form, &key.PublicKey, jwt.SigningMethodRS256)
		jti, ok := claims["jti"].(string)
		require.True(t, ok, "jti is a string, got %T", claims["jti"])
		assert.Len(t, jti, 36, "jti is a UUID: %q", jti)
		jtis[jti] = true
	}
	assert.Len(t, jtis, 3, "every assertion has a new jti")
}

// A client ID and secret go with HTTP Basic (RFC 6749, section 2.3.1), or
// in the form with AuthStyleInParams; a client ID alone goes in the form;
// without a client ID, the request carries no client authentication at all:
// no client_id and no Authorization header.
func TestJWTBearerConfig_TokenSource_ClientAuthentication(t *testing.T) {
	t.Parallel()

	// RFC 6749, section 2.3.1 form-encodes both before Basic encodes them,
	// as golang.org/x/oauth2 does.
	const clientID, clientSecret = "client 1:a", "s3cr%t&="
	for name, style := range map[string]oauth2.AuthStyle{
		"zero value":        oauth2.AuthStyleAutoDetect,
		"AuthStyleInHeader": oauth2.AuthStyleInHeader,
	} {
		t.Run("with a client ID and secret, by HTTP Basic, "+name, func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
			cfg.ClientID, cfg.ClientSecret, cfg.AuthStyle = clientID, clientSecret, style

			form, header := signedIn(t, cfg, reqs)

			user, pass, ok := (&http.Request{Header: header}).BasicAuth()
			require.True(t, ok, "Basic credentials, got Authorization %q", header.Get("Authorization"))
			assert.Equal(t, url.QueryEscape(clientID), user)
			assert.Equal(t, url.QueryEscape(clientSecret), pass)
			assert.NotContains(t, form, "client_id")
			assert.NotContains(t, form, "client_secret")
		})
	}

	t.Run("with a client ID and secret, in the form with AuthStyleInParams", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		cfg.ClientID, cfg.ClientSecret, cfg.AuthStyle = clientID, clientSecret, oauth2.AuthStyleInParams

		form, header := signedIn(t, cfg, reqs)

		assert.Equal(t, clientID, form.Get("client_id"))
		assert.Equal(t, clientSecret, form.Get("client_secret"))
		assert.Empty(t, header.Values("Authorization"))
	})

	t.Run("with a client ID alone, in the form", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		cfg.ClientID = clientID

		form, header := signedIn(t, cfg, reqs)

		assert.Equal(t, clientID, form.Get("client_id"))
		assert.NotContains(t, form, "client_secret")
		assert.Empty(t, header.Values("Authorization"))
	})

	t.Run("an unknown AuthStyle fails before any request", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		cfg.ClientID, cfg.ClientSecret, cfg.AuthStyle = clientID, clientSecret, oauth2.AuthStyle(7)

		_, err := cfg.TokenSource(context.Background())
		require.ErrorContains(t, err, "AuthStyle")
		assert.Zero(t, reqs.Len(), "no token request is sent")
	})

	t.Run("without a client ID", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)

		form, header := signedIn(t, cfg, reqs)

		assert.NotContains(t, form, "client_id")
		assert.NotContains(t, form, "client_secret")
		assert.Empty(t, header.Values("Authorization"), "no Authorization header, not even an empty one")
	})

	// The secret would go nowhere, and the identity provider would answer
	// invalid_client without a hint why.
	t.Run("a client secret without a client ID fails before any request", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		cfg.ClientSecret = "secret-1"

		_, err := cfg.TokenSource(context.Background())
		require.ErrorContains(t, err, "ClientSecret is set but ClientID is not")
		_, err = core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.ErrorContains(t, err, "ClientSecret is set but ClientID is not")
		assert.Zero(t, reqs.Len(), "no token request is sent")
	})
}

// Each missing required input fails TokenSource and NewJWTBearerAuthSource
// with an error naming it, before any request is sent.
func TestJWTBearerConfig_MissingRequiredInput(t *testing.T) {
	t.Parallel()
	for field, clear := range map[string]func(*core.JWTBearerConfig){
		"Key":      func(c *core.JWTBearerConfig) { c.Key = nil },
		"Issuer":   func(c *core.JWTBearerConfig) { c.Issuer = "" },
		"Subject":  func(c *core.JWTBearerConfig) { c.Subject = "" },
		"Audience": func(c *core.JWTBearerConfig) { c.Audience = "" },
		"TokenURL": func(c *core.JWTBearerConfig) { c.TokenURL = "" },
	} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
			clear(cfg)

			_, err := cfg.TokenSource(context.Background())
			require.Error(t, err)
			assert.Contains(t, err.Error(), field+" is required")

			_, err = core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
			require.Error(t, err)
			assert.Contains(t, err.Error(), field+" is required")

			assert.Zero(t, reqs.Len(), "no token request is sent")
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
		_, err := core.NewJWTBearerAuthSource(context.Background(), nil, core.TokenKindAccess)
		require.Error(t, err)
	})
}

// NewJWTBearerAuthSource fetches the first token at construction, sends it
// as a Bearer token and reuses it while it is valid.
func TestNewJWTBearerAuthSource(t *testing.T) {
	t.Parallel()

	t.Run("fetches the first token and reuses it", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)

		as, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.NoError(t, err)
		require.Equal(t, 1, reqs.Len(), "the first token is fetched at construction")
		for range 2 {
			key, value, err := as.Header(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "Authorization", key)
			assert.Equal(t, "Bearer token-1", value)
		}
		assert.Equal(t, 1, reqs.Len())
	})

	t.Run("signs a new assertion on refresh, after ctx ends", func(t *testing.T) {
		t.Parallel()
		key := newRSAKey(t)
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Second, testutil.WithTokenRefreshToken("rt-1"))
		cfg := baseJWTBearerConfig(t, key, tokenURL)
		ctx, cancel := context.WithCancel(context.Background())

		as, err := core.NewJWTBearerAuthSource(ctx, cfg, core.TokenKindAccess)
		require.NoError(t, err)
		cancel()
		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer token-2", value)

		forms := reqs.All()
		require.Len(t, forms, 2)
		assert.NotContains(t, forms[1], "refresh_token")
		_, first := parseAssertion(t, forms[0], &key.PublicKey, jwt.SigningMethodRS256)
		_, second := parseAssertion(t, forms[1], &key.PublicKey, jwt.SigningMethodRS256)
		assert.NotEqual(t, first["jti"], second["jti"])
	})

	t.Run("later changes to the config have no effect", func(t *testing.T) {
		t.Parallel()
		key := newRSAKey(t)
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Second)
		cfg := baseJWTBearerConfig(t, key, tokenURL)

		as, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.NoError(t, err)
		cfg.Subject = "changed"
		_, _, err = as.Header(context.Background())
		require.NoError(t, err)

		_, claims := parseAssertion(t, reqs.Last(t), &key.PublicKey, jwt.SigningMethodRS256)
		assert.Equal(t, "sa-1", claims["sub"])
	})

	t.Run("rejects a token that is no Bearer token", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"t","token_type":"DPoP","expires_in":3600}`))
		}))
		t.Cleanup(srv.Close)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), srv.URL)

		_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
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
			cfg := baseJWTBearerConfig(t, newRSAKey(t), testutil.FailingTokenEndpoint(t, status))

			_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
			require.Error(t, err)
			var retrieveErr *oauth2.RetrieveError
			require.ErrorAs(t, err, &retrieveErr)
			assert.Equal(t, status, retrieveErr.Response.StatusCode)
			if status == http.StatusBadRequest {
				assert.Equal(t, "invalid_request", retrieveErr.ErrorCode)
			}
			assert.Equal(t, transient, (&core.AuthSourceError{Err: err}).Transient())

			ts, err := cfg.TokenSource(context.Background())
			require.NoError(t, err)
			_, err = ts.Token()
			require.Error(t, err)
			assert.Equal(t, transient, (&core.AuthSourceError{Err: err}).Transient())
		})
	}
}

// A key of a type that no algorithm signs with fails TokenSource and
// NewJWTBearerAuthSource before any request is sent.
func TestJWTBearerConfig_UnsupportedKey(t *testing.T) {
	t.Parallel()
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	// RFC 7518, sections 3.3 and 3.5 require at least 2048 bits for RS* and
	// PS*; crypto/rsa refuses only keys under 1024 bits.
	rsa1024, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	for _, tc := range []struct {
		name    string
		key     crypto.Signer
		wantErr string
	}{
		{"Ed25519", edKey, "unsupported key type"},
		{"EC on P-224", newECKey(t, elliptic.P224()), "P-224"},
		{"RSA with 1024 bits", rsa1024, "at least 2048 bits"},
		{"RSA with 1024 bits behind a wrapped signer", kmsSigner{inner: rsa1024}, "at least 2048 bits"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, tc.key, tokenURL)

			_, err := cfg.TokenSource(context.Background())
			require.ErrorContains(t, err, tc.wantErr)
			_, err = core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
			require.ErrorContains(t, err, tc.wantErr)
			assert.Zero(t, reqs.Len())
		})
	}
}

// The scope parameter is sent space-joined, only when scopes are set, and
// never as a claim.
func TestJWTBearerConfig_Scopes(t *testing.T) {
	t.Parallel()

	t.Run("sends scope space-joined and no scope claim", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		key := newRSAKey(t)
		cfg := baseJWTBearerConfig(t, key, tokenURL)
		cfg.Scopes = []string{"openid", "profile"}

		_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.NoError(t, err)

		form := reqs.Last(t)
		assert.Equal(t, "openid profile", form.Get("scope"))
		_, claims := parseAssertion(t, form, &key.PublicKey, jwt.SigningMethodRS256)
		assert.NotContains(t, claims, "scope")
	})

	t.Run("sends no scope without scopes", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)

		_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.NoError(t, err)

		assert.False(t, reqs.Last(t).Has("scope"))
	})
}

// The token keeps the response's other fields, such as id_token, as extra
// fields.
func TestJWTBearerConfig_TokenSource_KeepsIDToken(t *testing.T) {
	t.Parallel()
	tokenURL, _ := testutil.TokenEndpoint(t, time.Hour,
		testutil.WithTokenIDToken(func(n int) string { return fmt.Sprintf("id-%d", n) }))
	cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)

	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	tok, err := ts.Token()
	require.NoError(t, err)
	assert.Equal(t, "id-1", tok.Extra("id_token"))
}

// With TokenKindID, NewJWTBearerAuthSource sends the ID token, caches it
// until it nears its own exp rather than the access token's expiry, and
// fails at construction when the token response carries no ID token.
func TestNewJWTBearerAuthSource_IDToken(t *testing.T) {
	t.Parallel()

	// idTokens issues ID tokens that expire at exp and differ per fetch.
	idTokens := func(t *testing.T, exp time.Time) func(n int) string {
		t.Helper()
		return func(n int) string {
			return jwttest.Unsigned(t, map[string]any{"exp": exp.Unix(), "jti": strconv.Itoa(n)})
		}
	}

	t.Run("sends the ID token and reuses it while it is valid", func(t *testing.T) {
		t.Parallel()
		issue := idTokens(t, time.Now().Add(time.Hour))
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour, testutil.WithTokenIDToken(issue))
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)

		as, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindID)
		require.NoError(t, err)
		for range 2 {
			_, value, err := as.Header(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "Bearer "+issue(1), value)
		}
		assert.Equal(t, 1, reqs.Len())
	})

	t.Run("refreshes before the ID token expires, while the access token is valid", func(t *testing.T) {
		t.Parallel()
		// Expires in 8 s: inside the 10 s refresh window, outside the 5 s
		// margin Header refuses. The access token stays valid for an hour.
		issue := idTokens(t, time.Now().Add(8*time.Second))
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour, testutil.WithTokenIDToken(issue))
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)

		as, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindID)
		require.NoError(t, err)
		before := reqs.Len()

		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		n := reqs.Len()
		assert.Greater(t, n, before, "the cache must fetch again before the ID token expires")
		assert.Equal(t, "Bearer "+issue(n), value)
	})

	t.Run("fails at construction without an ID token", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)

		_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no id_token")
		assert.Equal(t, 1, reqs.Len())
	})

	t.Run("fails at construction on an ID token that is no JWT", func(t *testing.T) {
		t.Parallel()
		tokenURL, _ := testutil.TokenEndpoint(t, time.Hour,
			testutil.WithTokenIDToken(func(int) string { return "opaque" }))
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)

		_, err := core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a JWT")
	})
}

// The token response is read as golang.org/x/oauth2 reads it for client
// credentials: form-encoded for application/x-www-form-urlencoded and
// text/plain, JSON for everything else.
func TestJWTBearerConfig_TokenSource_TokenResponseFormats(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		contentType string
		body        string
		wantExtra   string
	}{
		{
			"form-encoded", "application/x-www-form-urlencoded",
			"access_token=tok&token_type=Bearer&expires_in=3600&refresh_token=rt&id_token=idt", "idt",
		},
		{
			"form-encoded with a charset", "application/x-www-form-urlencoded; charset=UTF-8",
			"access_token=tok&token_type=Bearer&expires_in=3600", "",
		},
		{
			"text/plain", "text/plain",
			"access_token=tok&token_type=Bearer&expires_in=3600", "",
		},
		{
			"JSON", "application/json",
			`{"access_token":"tok","token_type":"Bearer","expires_in":3600}`, "",
		},
		{
			"JSON with a charset", "application/json; charset=utf-8",
			`{"access_token":"tok","token_type":"Bearer","expires_in":3600}`, "",
		},
		{
			"JSON with another media type", "application/vnd.api+json",
			`{"access_token":"tok","token_type":"Bearer","expires_in":3600}`, "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(srv.Close)
			cfg := baseJWTBearerConfig(t, newRSAKey(t), srv.URL)

			ts, err := cfg.TokenSource(context.Background())
			require.NoError(t, err)
			tok, err := ts.Token()
			require.NoError(t, err)
			assert.Equal(t, "tok", tok.AccessToken)
			assert.Equal(t, "Bearer", tok.TokenType)
			assert.Empty(t, tok.RefreshToken, "the refresh token is ignored")
			assert.WithinDuration(t, time.Now().Add(time.Hour), tok.Expiry, time.Minute)
			if tc.wantExtra != "" {
				assert.Equal(t, tc.wantExtra, tok.Extra("id_token"))
			}
		})
	}

	t.Run("an unreadable body is an error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html>login</html>"))
		}))
		t.Cleanup(srv.Close)
		cfg := baseJWTBearerConfig(t, newRSAKey(t), srv.URL)

		ts, err := cfg.TokenSource(context.Background())
		require.NoError(t, err)
		_, err = ts.Token()
		require.ErrorContains(t, err, "token response")
	})
}

// A resource indicator must be an absolute URI like WithResource demands, so
// a malformed Resource fails TokenSource and NewJWTBearerAuthSource before
// any request is sent, whichever constructor the caller uses.
func TestJWTBearerConfig_ResourceIsValidated(t *testing.T) {
	t.Parallel()
	for name, resource := range map[string]string{
		"relative":           "lakekeeper.example.com",
		"fragment":           "https://lakekeeper.example.com/#a",
		"user information":   "https://user:secret@lakekeeper.example.com",
		"no host":            "https://",
		"only a scheme":      "urn:",
		"not a parsable URI": "http://[::1",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
			cfg.Resource = resource

			_, err := cfg.TokenSource(context.Background())
			require.ErrorContains(t, err, "Resource")
			assert.NotContains(t, err.Error(), "secret")
			_, err = core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
			require.ErrorContains(t, err, "Resource")
			assert.Zero(t, reqs.Len())
		})
	}

	t.Run("valid resources are sent", func(t *testing.T) {
		t.Parallel()
		for _, resource := range []string{"http://localhost:8181", "urn:lakekeeper:prod"} {
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
			cfg.Resource = resource

			form, _ := signedIn(t, cfg, reqs)
			assert.Equal(t, []string{resource}, form["resource"])
		}
	})
}

func TestValidateResource(t *testing.T) {
	t.Parallel()
	assert.NoError(t, core.ValidateResource("https://lakekeeper.example.com"))
	assert.NoError(t, core.ValidateResource("urn:lakekeeper:prod"))
	err := core.ValidateResource("https://user:secret@lakekeeper.example.com")
	require.ErrorContains(t, err, "must be an absolute URI")
	assert.NotContains(t, err.Error(), "secret")
}

// The token source works on a deep copy of the config, taken when it is
// built: changing Scopes or ExtraClaims afterwards, at any depth and in any
// slice or map type, changes no later token request.
func TestJWTBearerConfig_SnapshotsTheConfig(t *testing.T) {
	t.Parallel()

	type changeable struct {
		cfg    *core.JWTBearerConfig
		change func()
	}
	newConfig := func(t *testing.T, tokenURL string) changeable {
		t.Helper()
		nested := map[string]any{"k": "v", "list": []string{"x"}}
		list := []any{"a", map[string]string{"m": "n"}}
		strs := []string{"x"}
		ints := []int{1, 2}
		byName := map[string]string{"role": "admin"}
		counts := map[string][]int{"n": {1}}
		cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
		cfg.Scopes = []string{"openid", "profile"}
		cfg.ExtraClaims = map[string]any{
			"tenant": "t1", "nested": nested, "list": list, "strs": strs,
			"ints": ints, "byName": byName, "counts": counts,
		}
		return changeable{cfg, func() {
			cfg.Scopes[0] = "changed"
			cfg.ExtraClaims["tenant"] = "changed"
			cfg.ExtraClaims["added"] = true
			nested["k"] = "changed"
			nested["list"].([]string)[0] = "changed"
			list[0] = "changed"
			list[1].(map[string]string)["m"] = "changed"
			strs[0] = "changed"
			ints[0] = 99
			byName["role"] = "changed"
			counts["n"][0] = 99
		}}
	}
	wantClaims := map[string]any{
		"tenant": "t1",
		"nested": map[string]any{"k": "v", "list": []any{"x"}},
		"list":   []any{"a", map[string]any{"m": "n"}},
		"strs":   []any{"x"},
		"ints":   []any{float64(1), float64(2)},
		"byName": map[string]any{"role": "admin"},
		"counts": map[string]any{"n": []any{float64(1)}},
	}
	check := func(t *testing.T, reqs *testutil.TokenRequests, key *rsa.PrivateKey) {
		t.Helper()
		forms := reqs.All()
		require.GreaterOrEqual(t, len(forms), 2)
		for i, form := range forms {
			assert.Equal(t, "openid profile", form.Get("scope"), "token request %d", i+1)
			_, claims := parseAssertion(t, form, &key.PublicKey, jwt.SigningMethodRS256)
			for name, want := range wantClaims {
				assert.Equal(t, want, claims[name], "claim %s of token request %d", name, i+1)
			}
			assert.NotContains(t, claims, "added", "token request %d", i+1)
		}
	}

	t.Run("TokenSource", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Second)
		c := newConfig(t, tokenURL)
		ts, err := c.cfg.TokenSource(context.Background())
		require.NoError(t, err)
		c.change()
		for range 2 {
			_, err = ts.Token()
			require.NoError(t, err)
		}
		check(t, reqs, newRSAKey(t))
	})

	t.Run("NewJWTBearerAuthSource", func(t *testing.T) {
		t.Parallel()
		tokenURL, reqs := testutil.TokenEndpoint(t, time.Second)
		c := newConfig(t, tokenURL)
		as, err := core.NewJWTBearerAuthSource(context.Background(), c.cfg, core.TokenKindAccess)
		require.NoError(t, err)
		c.change()
		_, _, err = as.Header(context.Background())
		require.NoError(t, err)
		check(t, reqs, newRSAKey(t))
	})
}
