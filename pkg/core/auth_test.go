package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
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

func TestTokenSourceAuthSource_InitFetchesToken(t *testing.T) {
	t.Parallel()

	t.Run("Init returns nil and primes the source on success", func(t *testing.T) {
		t.Parallel()
		stub := &stubTokenSource{
			token: &oauth2.Token{AccessToken: "abc", TokenType: "Bearer", Expiry: time.Now().Add(time.Hour)},
		}
		as := TokenSourceAuthSource{TokenSource: stub}
		require.NoError(t, as.Init(context.Background()))
		assert.GreaterOrEqual(t, stub.calls, 1, "Init must touch the token source so misconfiguration surfaces here")
	})

	t.Run("Init surfaces token endpoint failures", func(t *testing.T) {
		t.Parallel()
		stub := &stubTokenSource{err: errors.New("token URL unreachable")}
		as := TokenSourceAuthSource{TokenSource: stub}
		err := as.Init(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "initial token fetch failed")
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

// fakeJWT builds an unsigned JWT with the given claims. The SDK reads claims
// without verifying the signature, so the signature part is a placeholder.
func fakeJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	require.NoError(t, err)
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString(payload) + ".sig"
}

func withIDToken(tok *oauth2.Token, idToken string) *oauth2.Token {
	return tok.WithExtra(map[string]any{"id_token": idToken})
}

func TestTokenSourceAuthSource_TokenKind(t *testing.T) {
	t.Parallel()

	future := time.Now().Add(time.Hour)
	idToken := fakeJWT(t, map[string]any{"exp": future.Unix()})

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
			TokenKind:   IDToken,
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
			TokenKind:   IDToken,
		}
		_, _, err := as.Header(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "id_token")
		_, err = as.GetToken(context.Background())
		require.Error(t, err)
	})

	t.Run("expired ID token is an error, not a request", func(t *testing.T) {
		t.Parallel()
		expired := fakeJWT(t, map[string]any{"exp": time.Now().Add(-time.Minute).Unix()})
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: withIDToken(&oauth2.Token{AccessToken: "access"}, expired)},
			TokenKind:   IDToken,
		}
		_, _, err := as.Header(context.Background())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "WithIDTokenExpiry")
	})

	t.Run("malformed ID token is an error", func(t *testing.T) {
		t.Parallel()
		as := TokenSourceAuthSource{
			TokenSource: &stubTokenSource{token: withIDToken(&oauth2.Token{AccessToken: "access"}, "not-a-jwt")},
			TokenKind:   IDToken,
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

func TestWithIDTokenExpiry(t *testing.T) {
	t.Parallel()

	now := time.Now().Truncate(time.Second)
	accessExpiry := now.Add(time.Hour)

	expiryOf := func(t *testing.T, tok *oauth2.Token) time.Time {
		t.Helper()
		got, err := WithIDTokenExpiry(&stubTokenSource{token: tok}).Token()
		require.NoError(t, err)
		return got.Expiry
	}

	t.Run("ID token expires first", func(t *testing.T) {
		t.Parallel()
		idExp := now.Add(10 * time.Minute)
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, fakeJWT(t, map[string]any{"exp": idExp.Unix()}))
		assert.Equal(t, idExp, expiryOf(t, tok).Truncate(time.Second))
		assert.Equal(t, accessExpiry, tok.Expiry, "the source's token is not modified")
	})

	t.Run("access token expires first", func(t *testing.T) {
		t.Parallel()
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, fakeJWT(t, map[string]any{"exp": now.Add(2 * time.Hour).Unix()}))
		assert.Equal(t, accessExpiry, expiryOf(t, tok))
	})

	t.Run("no access token expiry", func(t *testing.T) {
		t.Parallel()
		idExp := now.Add(10 * time.Minute)
		tok := withIDToken(&oauth2.Token{AccessToken: "a"}, fakeJWT(t, map[string]any{"exp": idExp.Unix()}))
		assert.Equal(t, idExp, expiryOf(t, tok).Truncate(time.Second))
	})

	t.Run("no ID token", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, accessExpiry, expiryOf(t, &oauth2.Token{AccessToken: "a", Expiry: accessExpiry}))
	})

	t.Run("ID token without exp", func(t *testing.T) {
		t.Parallel()
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, fakeJWT(t, map[string]any{"sub": "x"}))
		assert.Equal(t, accessExpiry, expiryOf(t, tok))
	})

	t.Run("malformed ID token", func(t *testing.T) {
		t.Parallel()
		tok := withIDToken(&oauth2.Token{AccessToken: "a", Expiry: accessExpiry}, "a.%%%.c")
		_, err := WithIDTokenExpiry(&stubTokenSource{token: tok}).Token()
		require.Error(t, err)
	})

	t.Run("source error", func(t *testing.T) {
		t.Parallel()
		_, err := WithIDTokenExpiry(&stubTokenSource{err: errors.New("boom")}).Token()
		require.ErrorContains(t, err, "boom")
	})
}
