package core_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

// redirectingTokenEndpoint starts a token endpoint that answers every
// request with status and a Location of target. It returns its URL and the
// number of requests it received.
func redirectingTokenEndpoint(t *testing.T, status int, target string) (string, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		http.Redirect(w, r, target, status)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &hits
}

// Token requests of both logins follow no redirect: on a 307 or 308, Go
// would send the form, with the assertion or the client secret, again to
// the new location, on any host. The redirect fails the fetch instead, also
// when the caller's HTTP client would follow it, and the caller's client is
// not changed.
func TestTokenRequests_DoNotFollowRedirects(t *testing.T) {
	t.Parallel()

	logins := map[string]func(ctx context.Context, tokenURL string) error{
		"JWT bearer auth source": func(ctx context.Context, tokenURL string) error {
			cfg := baseJWTBearerConfig(t, newRSAKey(t), tokenURL)
			cfg.ClientID, cfg.ClientSecret = "id", "secret"
			_, err := core.NewJWTBearerAuthSource(ctx, cfg, core.TokenKindAccess)
			return err
		},
		"JWT bearer token source": func(ctx context.Context, tokenURL string) error {
			ts, err := baseJWTBearerConfig(t, newRSAKey(t), tokenURL).TokenSource(ctx)
			require.NoError(t, err)
			_, err = ts.Token()
			return err
		},
		"client credentials": func(ctx context.Context, tokenURL string) error {
			cfg := &clientcredentials.Config{ClientID: "id", ClientSecret: "secret", TokenURL: tokenURL}
			_, err := core.NewClientCredentialsAuthSource(ctx, cfg, core.TokenKindAccess)
			return err
		},
	}
	ctxClients := map[string]*http.Client{
		"no ctx client":                 nil,
		"a ctx client without Timeout":  {},
		"a ctx client with Timeout":     {Timeout: 10 * time.Second},
		"a ctx client that follows all": {Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return nil }},
	}
	for login, logIn := range logins {
		for clientName, ctxClient := range ctxClients {
			for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
				t.Run(fmt.Sprintf("%s, %s, %d", login, clientName, status), func(t *testing.T) {
					t.Parallel()
					target, reqs := testutil.TokenEndpoint(t, time.Hour)
					tokenURL, hits := redirectingTokenEndpoint(t, status, target)
					ctx := context.Background()
					var savedCheckRedirect func(*http.Request, []*http.Request) error
					if ctxClient != nil {
						savedCheckRedirect = ctxClient.CheckRedirect
						ctx = context.WithValue(ctx, oauth2.HTTPClient, ctxClient)
					}

					err := logIn(ctx, tokenURL)

					require.Error(t, err)
					assert.Contains(t, err.Error(), fmt.Sprint(status))
					assert.NotZero(t, hits.Load(), "the token URL was asked")
					assert.Zero(t, reqs.Len(), "the redirect target received nothing")
					if ctxClient != nil {
						assert.Equal(t, savedCheckRedirect == nil, ctxClient.CheckRedirect == nil,
							"the caller's client is not changed")
					}
				})
			}
		}
	}
}
