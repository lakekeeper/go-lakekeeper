package core

import (
	"context"
	"errors"
	"math"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/lakekeeper/go-lakekeeper/pkg/testutil/jwttest"
)

func TestK8sAuthSource(t *testing.T) {
	t.Parallel()

	t.Run("Provided ServiceAccountTokenPath", func(t *testing.T) {
		t.Parallel()

		path := "/tmp/service-account-go-lakekeeper-test"
		if err := os.WriteFile(path, []byte("service-account-token"), 0o600); err != nil {
			t.Fatalf("Failed to create service account token file: %v", err)
		}

		t.Cleanup(func() {
			_ = os.Remove(path)
		})

		as := K8sServiceAccountAuthSource{
			ServiceAccountTokenPath: Ptr(path),
		}

		err := as.Init(context.Background())
		require.NoError(t, err)

		key, value, err := as.Header(context.Background())
		require.NoError(t, err)

		assert.Equal(t, "Authorization", key)
		assert.Contains(t, "Bearer service-account-token", value)
	})

	t.Run("Default ServiceAccountTokenPath", func(t *testing.T) {
		t.Parallel()

		as := K8sServiceAccountAuthSource{}

		err := as.Init(context.Background())
		require.Error(t, err, "failed to read service account token")

		assert.Equal(t, Ptr(DefaultK8sServiceAccountTokenPath), as.ServiceAccountTokenPath)
	})

	t.Run("Token re-read picks up rotation", func(t *testing.T) {
		t.Parallel()

		path := "/tmp/service-account-go-lakekeeper-rotation-test"
		require.NoError(t, os.WriteFile(path, []byte("first-token\n"), 0o600))
		t.Cleanup(func() { _ = os.Remove(path) })

		as := K8sServiceAccountAuthSource{ServiceAccountTokenPath: Ptr(path)}
		require.NoError(t, as.Init(context.Background()))

		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer first-token", value, "trailing newline must be trimmed")

		// Simulate a kubelet rotation by overwriting the file with a new token.
		// The auth source must surface the new value on the very next Header()
		// call without any explicit re-init from the caller.
		require.NoError(t, os.WriteFile(path, []byte("rotated-token"), 0o600))

		_, value, err = as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer rotated-token", value)
	})

	t.Run("Empty token file rejected on read", func(t *testing.T) {
		t.Parallel()

		path := "/tmp/service-account-go-lakekeeper-empty-test"
		require.NoError(t, os.WriteFile(path, []byte("\n"), 0o600))
		t.Cleanup(func() { _ = os.Remove(path) })

		as := K8sServiceAccountAuthSource{ServiceAccountTokenPath: Ptr(path)}
		err := as.Init(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "empty")
	})
}

func TestAccessTokenAuthSource_RejectsEmpty(t *testing.T) {
	t.Parallel()

	as := AccessTokenAuthSource{}
	err := as.Init(context.Background())
	require.Error(t, err, "empty token must be rejected at Init so misconfiguration surfaces eagerly")

	good := AccessTokenAuthSource{Token: "abc"}
	require.NoError(t, good.Init(context.Background()))
}

// stubTokenSource is a controllable oauth2.TokenSource for testing the
// OAuth init path without hitting a real token endpoint.
type stubTokenSource struct {
	token *oauth2.Token
	err   error
	calls int
}

func (s *stubTokenSource) Token() (*oauth2.Token, error) {
	s.calls++
	return s.token, s.err
}

// Init does not fetch a token: an interactive token source would otherwise
// start a login just by creating a client. Constructors that want early
// errors fetch the first token themselves.
func TestTokenSourceAuthSource_InitIsLazy(t *testing.T) {
	t.Parallel()

	t.Run("Init does not touch the token source", func(t *testing.T) {
		t.Parallel()
		stub := &stubTokenSource{err: errors.New("must not be called")}
		as := TokenSourceAuthSource{TokenSource: stub}
		require.NoError(t, as.Init(context.Background()))
		assert.Equal(t, 0, stub.calls)
	})

	t.Run("Init rejects nil TokenSource", func(t *testing.T) {
		t.Parallel()
		as := TokenSourceAuthSource{}
		err := as.Init(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "TokenSource is nil")
	})
}

// The deprecated name must keep compiling as a struct literal and as an
// AuthSource, so existing SDK users are unaffected by the rename.
func TestOAuthClientCredentialsAuthSource_DeprecatedAlias(t *testing.T) {
	t.Parallel()
	var as AuthSource = &OAuthClientCredentialsAuthSource{TokenSource: &stubTokenSource{}}
	_, ok := as.(*TokenSourceAuthSource)
	assert.True(t, ok)
}

// The header always uses the Bearer scheme: token_type describes the token
// response, and token exchange returns N_A for tokens that are not access
// tokens. Lakekeeper accepts only Bearer.
func TestTokenSourceAuthSource_BearerScheme(t *testing.T) {
	t.Parallel()

	for _, tokenType := range []string{"Bearer", "bearer", "N_A", ""} {
		t.Run("token_type="+tokenType, func(t *testing.T) {
			t.Parallel()
			as := TokenSourceAuthSource{TokenSource: &stubTokenSource{
				token: &oauth2.Token{AccessToken: "abc", TokenType: tokenType},
			}}
			key, value, err := as.Header(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "Authorization", key)
			assert.Equal(t, "Bearer abc", value)
		})
	}
}

// An access token of another type, such as a DPoP-bound token, would fail
// at the server as a Bearer token, so the auth source refuses it. The
// token_type describes the access token, so it does not matter for the
// ID token.
func TestTokenSourceAuthSource_UnknownTokenType(t *testing.T) {
	t.Parallel()

	for _, tokenType := range []string{"DPoP", "MAC", "PoP"} {
		t.Run("access token, token_type="+tokenType, func(t *testing.T) {
			t.Parallel()
			as := TokenSourceAuthSource{TokenSource: &stubTokenSource{
				token: &oauth2.Token{AccessToken: "abc", TokenType: tokenType},
			}}
			_, _, err := as.Header(context.Background())
			require.ErrorContains(t, err, tokenType)
			_, err = as.GetToken(context.Background())
			require.ErrorContains(t, err, tokenType)
		})
	}

	t.Run("ID token, token_type=DPoP", func(t *testing.T) {
		t.Parallel()
		idToken := jwttest.Unsigned(t, map[string]any{"exp": time.Now().Add(time.Hour).Unix()})
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: withIDToken(&oauth2.Token{AccessToken: "access", TokenType: "DPoP"}, idToken)},
			TokenKind:   TokenKindID,
		}
		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer "+idToken, value)
	})
}

func withIDToken(tok *oauth2.Token, idToken string) *oauth2.Token {
	return tok.WithExtra(map[string]any{"id_token": idToken})
}

func TestTokenSourceAuthSource_TokenKind(t *testing.T) {
	t.Parallel()

	future := time.Now().Add(time.Hour)
	idToken := jwttest.Unsigned(t, map[string]any{"exp": future.Unix()})

	t.Run("access token by default", func(t *testing.T) {
		t.Parallel()
		as := TokenSourceAuthSource{TokenSource: &stubTokenSource{
			token: withIDToken(&oauth2.Token{AccessToken: "access"}, idToken),
		}}
		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer access", value)
		got, err := as.GetToken(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "access", got)
	})

	t.Run("ID token when selected", func(t *testing.T) {
		t.Parallel()
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: withIDToken(&oauth2.Token{AccessToken: "access"}, idToken)},
			TokenKind:   TokenKindID,
		}
		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer "+idToken, value)
		got, err := as.GetToken(context.Background())
		require.NoError(t, err)
		assert.Equal(t, idToken, got, "Header and GetToken send the same token")
	})

	t.Run("missing ID token is an error, not a fallback", func(t *testing.T) {
		t.Parallel()
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: &oauth2.Token{AccessToken: "access"}},
			TokenKind:   TokenKindID,
		}
		_, _, err := as.Header(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "id_token")
		_, err = as.GetToken(context.Background())
		require.Error(t, err)
	})

	t.Run("expired ID token is an error, not a request", func(t *testing.T) {
		t.Parallel()
		expired := jwttest.Unsigned(t, map[string]any{"exp": time.Now().Add(-time.Minute).Unix()})
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: withIDToken(&oauth2.Token{AccessToken: "access"}, expired)},
			TokenKind:   TokenKindID,
		}
		_, _, err := as.Header(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "ReuseIDTokenSource")
	})

	t.Run("ID token about to expire is an error, not a request", func(t *testing.T) {
		t.Parallel()
		// It could expire while the request is in flight.
		expiring := jwttest.Unsigned(t, map[string]any{"exp": time.Now().Add(3 * time.Second).Unix()})
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: withIDToken(&oauth2.Token{AccessToken: "access"}, expiring)},
			TokenKind:   TokenKindID,
		}
		_, _, err := as.Header(context.Background())
		require.ErrorContains(t, err, "ReuseIDTokenSource")
	})

	t.Run("ID token valid beyond the margin is sent", func(t *testing.T) {
		t.Parallel()
		valid := jwttest.Unsigned(t, map[string]any{"exp": time.Now().Add(30 * time.Second).Unix()})
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: withIDToken(&oauth2.Token{AccessToken: "access"}, valid)},
			TokenKind:   TokenKindID,
		}
		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer "+valid, value)
	})

	t.Run("malformed ID token is an error", func(t *testing.T) {
		t.Parallel()
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: withIDToken(&oauth2.Token{AccessToken: "access"}, "not-a-jwt")},
			TokenKind:   TokenKindID,
		}
		_, _, err := as.Header(context.Background())
		require.Error(t, err)
	})

	t.Run("unknown token kind is an error", func(t *testing.T) {
		t.Parallel()
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: &oauth2.Token{AccessToken: "access"}},
			TokenKind:   TokenKind(42),
		}
		_, _, err := as.Header(context.Background())
		require.Error(t, err)
	})
}

func TestIDTokenExpirySource(t *testing.T) {
	t.Parallel()

	now := time.Now().Truncate(time.Second)
	accessExpiry := now.Add(time.Hour)

	expiryOf := func(t *testing.T, tok *oauth2.Token) time.Time {
		t.Helper()
		got, err := withIDTokenExpiry(&stubTokenSource{token: tok}).Token()
		require.NoError(t, err)
		return got.Expiry
	}

	t.Run("ID token expires first", func(t *testing.T) {
		t.Parallel()
		idExp := now.Add(10 * time.Minute)
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, jwttest.Unsigned(t, map[string]any{"exp": idExp.Unix()}))
		assert.Equal(t, idExp, expiryOf(t, tok).Truncate(time.Second))
		assert.Equal(t, accessExpiry, tok.Expiry, "the source's token is not modified")
	})

	t.Run("access token expires first", func(t *testing.T) {
		t.Parallel()
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, jwttest.Unsigned(t, map[string]any{"exp": now.Add(2 * time.Hour).Unix()}))
		assert.Equal(t, accessExpiry, expiryOf(t, tok))
	})

	t.Run("no access token expiry", func(t *testing.T) {
		t.Parallel()
		idExp := now.Add(10 * time.Minute)
		tok := withIDToken(&oauth2.Token{AccessToken: "a"}, jwttest.Unsigned(t, map[string]any{"exp": idExp.Unix()}))
		assert.Equal(t, idExp, expiryOf(t, tok).Truncate(time.Second))
	})

	t.Run("no ID token", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, accessExpiry, expiryOf(t, &oauth2.Token{AccessToken: "a", Expiry: accessExpiry}))
	})

	t.Run("ID token without exp", func(t *testing.T) {
		t.Parallel()
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, jwttest.Unsigned(t, map[string]any{"sub": "x"}))
		assert.Equal(t, accessExpiry, expiryOf(t, tok))
	})

	t.Run("malformed ID token", func(t *testing.T) {
		t.Parallel()
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, "a.%%%.c")
		_, err := withIDTokenExpiry(&stubTokenSource{token: tok}).Token()
		require.Error(t, err)
	})

	t.Run("exp outside the int64 range", func(t *testing.T) {
		t.Parallel()
		for _, exp := range []float64{1e19, -1e19, math.MaxInt64} {
			tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, jwttest.Unsigned(t, map[string]any{"exp": exp}))
			_, err := withIDTokenExpiry(&stubTokenSource{token: tok}).Token()
			require.ErrorContains(t, err, "exp", "exp=%g", exp)
		}
	})

	t.Run("fractional exp", func(t *testing.T) {
		t.Parallel()
		idExp := now.Add(10 * time.Minute)
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, jwttest.Unsigned(t, map[string]any{"exp": float64(idExp.Unix()) + 0.5}))
		assert.Equal(t, idExp, expiryOf(t, tok))
	})

	t.Run("source error", func(t *testing.T) {
		t.Parallel()
		_, err := withIDTokenExpiry(&stubTokenSource{err: errors.New("boom")}).Token()
		require.ErrorContains(t, err, "boom")
	})
}

// ReuseIDTokenSource caches the tokens of a source that fetches on every
// call, and fetches again before the ID token expires even when the access
// token is still valid.
func TestReuseIDTokenSource(t *testing.T) {
	t.Parallel()

	accessExpiry := time.Now().Add(time.Hour)

	for _, tc := range []struct {
		name        string
		idTokenExp  time.Time
		wantFetches int
	}{
		{name: "ID token valid: the cache reuses the token", idTokenExp: time.Now().Add(time.Hour), wantFetches: 1},
		{name: "ID token about to expire: the cache fetches again", idTokenExp: time.Now().Add(5 * time.Second), wantFetches: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, jwttest.Unsigned(t, map[string]any{"exp": tc.idTokenExp.Unix()}))
			fetch := &stubTokenSource{token: tok}
			ts := ReuseIDTokenSource(fetch)

			for range 2 {
				_, err := ts.Token()
				require.NoError(t, err)
			}
			assert.Equal(t, tc.wantFetches, fetch.calls)
		})
	}
}
