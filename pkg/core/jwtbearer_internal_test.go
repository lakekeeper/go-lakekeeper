package core

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

// Without an oauth2.HTTPClient in ctx, every token fetch is bounded by
// defaultTokenFetchTimeout, so a token endpoint that never answers fails the
// fetch with a transient error. Not parallel: it shortens the package-level
// timeout. It is an internal test because it sets that variable.
func TestJWTBearer_DefaultTimeout(t *testing.T) {
	saved := defaultTokenFetchTimeout
	defaultTokenFetchTimeout = 200 * time.Millisecond
	t.Cleanup(func() { defaultTokenFetchTimeout = saved })

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	hangingConfig := func(t *testing.T) *JWTBearerConfig {
		t.Helper()
		return &JWTBearerConfig{
			Key:      key,
			Issuer:   "issuer.test",
			Subject:  "sa-1",
			Audience: "https://idp.test",
			TokenURL: hangingTokenEndpoint(t, 0).TokenURL,
		}
	}

	t.Run("NewJWTBearerAuthSource", func(t *testing.T) {
		cfg := hangingConfig(t)
		err := within(t, func() error {
			_, err := NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
			return err
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "initial token fetch failed")
		assert.True(t, (&AuthSourceError{Err: err}).Transient(), "a timeout is transient: %v", err)
	})

	t.Run("TokenSource", func(t *testing.T) {
		ts, err := hangingConfig(t).TokenSource(context.Background())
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
		cfg := hangingConfig(t)
		defaultTokenFetchTimeout = time.Hour
		t.Cleanup(func() { defaultTokenFetchTimeout = 200 * time.Millisecond })
		err := within(t, func() error {
			_, err := NewJWTBearerAuthSource(ctx, cfg, TokenKindAccess)
			return err
		})
		require.Error(t, err)
	})
}
