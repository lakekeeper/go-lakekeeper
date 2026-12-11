package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/lakekeeper/go-lakekeeper/pkg/testutil/jwttest"
)

// clientCredentialsEndpoint starts a token endpoint that issues "token-<n>"
// for the n-th request, valid for expiresIn seconds. It returns the client
// credentials config for it and the number of requests it served.
func clientCredentialsEndpoint(t *testing.T, expiresIn int) (*clientcredentials.Config, *atomic.Int32) {
	t.Helper()
	return tokenEndpoint(t, expiresIn, nil)
}

// tokenEndpoint is clientCredentialsEndpoint whose responses also carry an
// id_token when idToken is set: idToken(n) for the n-th request.
func tokenEndpoint(t *testing.T, expiresIn int, idToken func(n int32) string) (*clientcredentials.Config, *atomic.Int32) {
	t.Helper()
	var fetches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := fetches.Add(1)
		resp := map[string]any{
			"access_token": fmt.Sprintf("token-%d", n),
			"token_type":   "Bearer",
			"expires_in":   expiresIn,
		}
		if idToken != nil {
			resp["id_token"] = idToken(n)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return &clientcredentials.Config{ClientID: "id", ClientSecret: "secret", TokenURL: srv.URL}, &fetches
}

// countingTransport counts the requests sent through it.
type countingTransport struct {
	requests atomic.Int32
}

func (c *countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.requests.Add(1)
	return http.DefaultTransport.RoundTrip(req)
}

// NewClientCredentialsAuthSource fetches the first token within ctx, and
// keeps fetching new ones after ctx ends: a client outlives the context it
// was created with.
func TestNewClientCredentialsAuthSource(t *testing.T) {
	t.Parallel()

	t.Run("reuses the first token while it is valid", func(t *testing.T) {
		t.Parallel()
		cfg, fetches := clientCredentialsEndpoint(t, 3600)
		as, err := NewClientCredentialsAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)
		for range 2 {
			_, value, err := as.Header(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "Bearer token-1", value)
		}
		assert.Equal(t, int32(1), fetches.Load())
	})

	t.Run("refreshes after the context is cancelled", func(t *testing.T) {
		t.Parallel()
		// Valid for 1 s, inside the refresh window: every Header fetches.
		cfg, fetches := clientCredentialsEndpoint(t, 1)
		ctx, cancel := context.WithCancel(context.Background())
		as, err := NewClientCredentialsAuthSource(ctx, cfg, TokenKindAccess)
		require.NoError(t, err)
		cancel()

		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "Bearer token-2", value)
		assert.Equal(t, int32(2), fetches.Load())
	})

	t.Run("refreshes through the context's HTTP client", func(t *testing.T) {
		t.Parallel()
		cfg, _ := clientCredentialsEndpoint(t, 1)
		transport := &countingTransport{}
		ctx, cancel := context.WithCancel(context.WithValue(context.Background(),
			oauth2.HTTPClient, &http.Client{Transport: transport}))
		as, err := NewClientCredentialsAuthSource(ctx, cfg, TokenKindAccess)
		require.NoError(t, err)
		cancel()

		_, _, err = as.Header(context.Background())
		require.NoError(t, err)
		assert.Equal(t, int32(2), transport.requests.Load(), "the first fetch and the refresh")
	})

	t.Run("the context bounds the first fetch", func(t *testing.T) {
		t.Parallel()
		cfg, _ := clientCredentialsEndpoint(t, 3600)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := NewClientCredentialsAuthSource(ctx, cfg, TokenKindAccess)
		require.ErrorIs(t, err, context.Canceled)
		assert.Contains(t, err.Error(), "initial token fetch failed")
	})
}

// With TokenKindID, NewClientCredentialsAuthSource sends the ID token, caches
// it until it nears its own exp rather than the access token's expiry, and
// fails at construction when the token response carries no ID token.
func TestNewClientCredentialsAuthSource_IDToken(t *testing.T) {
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
		cfg, fetches := tokenEndpoint(t, 3600, issue)
		as, err := NewClientCredentialsAuthSource(context.Background(), cfg, TokenKindID)
		require.NoError(t, err)
		for range 2 {
			_, value, err := as.Header(context.Background())
			require.NoError(t, err)
			assert.Equal(t, "Bearer "+issue(1), value)
		}
		assert.Equal(t, int32(1), fetches.Load())
	})

	t.Run("refreshes before the ID token expires, while the access token is valid", func(t *testing.T) {
		t.Parallel()
		// Expires in 8 s: inside the 10 s refresh window, outside the 5 s
		// margin Header refuses. The access token stays valid for an hour.
		issue := idTokens(t, time.Now().Add(8*time.Second))
		cfg, fetches := tokenEndpoint(t, 3600, issue)
		as, err := NewClientCredentialsAuthSource(context.Background(), cfg, TokenKindID)
		require.NoError(t, err)
		before := fetches.Load()

		_, value, err := as.Header(context.Background())
		require.NoError(t, err)
		n := fetches.Load()
		assert.Greater(t, n, before, "the cache must fetch again before the ID token expires")
		assert.Equal(t, "Bearer "+issue(n), value)
	})

	t.Run("fails at construction without an ID token", func(t *testing.T) {
		t.Parallel()
		cfg, _ := clientCredentialsEndpoint(t, 3600)
		_, err := NewClientCredentialsAuthSource(context.Background(), cfg, TokenKindID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no id_token")
	})

	t.Run("fails at construction on an unknown token kind", func(t *testing.T) {
		t.Parallel()
		cfg, _ := clientCredentialsEndpoint(t, 3600)
		_, err := NewClientCredentialsAuthSource(context.Background(), cfg, TokenKind(42))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown TokenKind")
	})
}

// hangingTokenEndpoint starts a token endpoint that answers the first
// `answered` requests with a token valid for 1 s, inside the refresh window,
// and then never answers: its handler returns only when the client gives up
// or the test ends.
func hangingTokenEndpoint(t *testing.T, answered int32) *clientcredentials.Config {
	t.Helper()
	var fetches atomic.Int32
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fetches.Add(1) > answered {
			select {
			case <-r.Context().Done():
			case <-release:
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "token", "token_type": "Bearer", "expires_in": 1,
		})
	}))
	t.Cleanup(srv.Close)
	// Registered after srv.Close, so it runs first: Close waits for handlers.
	t.Cleanup(func() { close(release) })
	return &clientcredentials.Config{ClientID: "id", ClientSecret: "secret", TokenURL: srv.URL}
}

// Without an oauth2.HTTPClient in ctx, NewClientCredentialsAuthSource bounds
// every token fetch with defaultTokenFetchTimeout, so a token endpoint that
// never answers fails the fetch with a transient error instead of blocking
// every request. Not parallel: it shortens the package-level timeout.
func TestNewClientCredentialsAuthSource_DefaultTimeout(t *testing.T) {
	saved := defaultTokenFetchTimeout
	defaultTokenFetchTimeout = 200 * time.Millisecond
	t.Cleanup(func() { defaultTokenFetchTimeout = saved })

	t.Run("bounds a refresh", func(t *testing.T) {
		cfg := hangingTokenEndpoint(t, 1)
		as, err := NewClientCredentialsAuthSource(context.Background(), cfg, TokenKindAccess)
		require.NoError(t, err)

		err = within(t, func() error {
			_, _, err := as.Header(context.Background())
			return err
		})
		require.Error(t, err)
		assert.True(t, (&AuthSourceError{Err: err}).Transient(), "a timeout is transient: %v", err)
	})

	t.Run("bounds the first fetch with a ctx without deadline", func(t *testing.T) {
		cfg := hangingTokenEndpoint(t, 0)
		err := within(t, func() error {
			_, err := NewClientCredentialsAuthSource(context.Background(), cfg, TokenKindAccess)
			return err
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "initial token fetch failed")
		assert.True(t, (&AuthSourceError{Err: err}).Transient(), "a timeout is transient: %v", err)
	})

	t.Run("bounds a ctx client without Timeout, on a copy", func(t *testing.T) {
		cfg := hangingTokenEndpoint(t, 0)
		ctxClient := &http.Client{Transport: http.DefaultTransport}
		ctx := context.WithValue(context.Background(), oauth2.HTTPClient, ctxClient)
		err := within(t, func() error {
			_, err := NewClientCredentialsAuthSource(ctx, cfg, TokenKindAccess)
			return err
		})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "initial token fetch failed")
		assert.Zero(t, ctxClient.Timeout, "the caller's client is not mutated")
	})
}

// A token endpoint that never answers holds the token cache's lock for up to
// defaultTokenFetchTimeout. A request with a shorter deadline stops waiting
// at its deadline rather than queueing behind the fetch.
func TestNewClientCredentialsAuthSource_HeaderHonoursContext(t *testing.T) {
	t.Parallel()
	cfg := hangingTokenEndpoint(t, 1)
	as, err := NewClientCredentialsAuthSource(context.Background(), cfg, TokenKindAccess)
	require.NoError(t, err)
	// The first token is valid for 1 s, inside the refresh window, so this
	// call fetches.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	err = within(t, callHeader(ctx, as)).err
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 2*time.Second)
}
