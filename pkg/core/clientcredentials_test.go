package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// clientCredentialsEndpoint starts a token endpoint that issues "token-<n>"
// for the n-th request, valid for expiresIn seconds. It returns the client
// credentials config for it and the number of requests it served.
func clientCredentialsEndpoint(t *testing.T, expiresIn int) (*clientcredentials.Config, *atomic.Int32) {
	t.Helper()
	var fetches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := fetches.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": fmt.Sprintf("token-%d", n),
			"token_type":   "Bearer",
			"expires_in":   expiresIn,
		})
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
		as, err := NewClientCredentialsAuthSource(context.Background(), cfg)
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
		as, err := NewClientCredentialsAuthSource(ctx, cfg)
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
		as, err := NewClientCredentialsAuthSource(ctx, cfg)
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
		_, err := NewClientCredentialsAuthSource(ctx, cfg)
		require.ErrorIs(t, err, context.Canceled)
		assert.Contains(t, err.Error(), "initial token fetch failed")
	})
}
