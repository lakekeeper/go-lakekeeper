package core_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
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

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil/jwttest"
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
					assert.Contains(t, err.Error(), strconv.Itoa(status))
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

// fixedTokenEndpoint starts a token endpoint that answers every request with
// the JSON body f(n) for the n-th request, counted from 1. It returns its URL
// and the number of requests it received.
func fixedTokenEndpoint(t *testing.T, f func(n int32) map[string]any) (string, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(f(n.Add(1)))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &n
}

// tokenSources builds an auth source of each login for the token endpoint
// at tokenURL.
var tokenSources = map[string]func(t *testing.T, tokenURL string) *core.TokenSourceAuthSource{
	"JWT bearer": func(t *testing.T, tokenURL string) *core.TokenSourceAuthSource {
		t.Helper()
		as, err := core.NewJWTBearerAuthSource(context.Background(),
			baseJWTBearerConfig(t, newRSAKey(t), tokenURL), core.TokenKindAccess)
		require.NoError(t, err)
		return as
	},
	"client credentials": func(t *testing.T, tokenURL string) *core.TokenSourceAuthSource {
		t.Helper()
		cfg := &clientcredentials.Config{ClientID: "id", ClientSecret: "secret", TokenURL: tokenURL}
		as, err := core.NewClientCredentialsAuthSource(context.Background(), cfg, core.TokenKindAccess)
		require.NoError(t, err)
		return as
	},
}

// A token response without expires_in (RFC 6749, section 5.1 only recommends
// it) expires at the access token's exp claim when the access token is a
// JWT, and 5 minutes after the fetch otherwise. Without an expiry, the
// cached token would be sent forever, and once the server expired it every
// request would fail with 401.
func TestTokenResponses_WithoutExpiresIn(t *testing.T) {
	t.Parallel()
	for login, newAuthSource := range tokenSources {
		t.Run(login+": an access token that is a JWT expires at its exp", func(t *testing.T) {
			t.Parallel()
			exp := time.Now().Add(90 * time.Second).Truncate(time.Second)
			tokenURL, _ := fixedTokenEndpoint(t, func(int32) map[string]any {
				return map[string]any{
					"access_token": jwttest.Unsigned(t, map[string]any{"exp": exp.Unix()}),
					"token_type":   "Bearer",
				}
			})
			tok, err := newAuthSource(t, tokenURL).TokenSource.Token()
			require.NoError(t, err)
			assert.True(t, exp.Equal(tok.Expiry), "expiry %s, want %s", tok.Expiry, exp)
		})

		t.Run(login+": an access token that is no JWT expires after 5 minutes", func(t *testing.T) {
			t.Parallel()
			tokenURL, _ := fixedTokenEndpoint(t, func(int32) map[string]any {
				return map[string]any{"access_token": "opaque", "token_type": "Bearer"}
			})
			before := time.Now()
			tok, err := newAuthSource(t, tokenURL).TokenSource.Token()
			require.NoError(t, err)
			assert.WithinRange(t, tok.Expiry, before.Add(5*time.Minute), time.Now().Add(5*time.Minute))
		})

		// The JWT expires within the 10 seconds before expiry at which
		// oauth2.ReuseTokenSource refreshes, so every request fetches again.
		t.Run(login+": a token past its exp is refreshed", func(t *testing.T) {
			t.Parallel()
			tokenURL, fetches := fixedTokenEndpoint(t, func(n int32) map[string]any {
				return map[string]any{
					"access_token": jwttest.Unsigned(t, map[string]any{"n": n, "exp": time.Now().Add(5 * time.Second).Unix()}),
					"token_type":   "Bearer",
				}
			})
			as := newAuthSource(t, tokenURL)
			_, _, err := as.Header(context.Background())
			require.NoError(t, err)
			assert.Equal(t, int32(2), fetches.Load(), "the first token and one refresh")
		})
	}
}

// The JWT bearer grant reads its token response itself. A huge expires_in
// is clamped, as golang.org/x/oauth2 clamps it for client credentials, so
// the expiry does not overflow into the past, which would fetch a new token
// on every request.
func TestJWTBearerConfig_TokenSource_HugeExpiresIn(t *testing.T) {
	t.Parallel()
	for name, expiresIn := range map[string]any{
		"JSON number": 1e30,
		"string":      "99999999999999999999",
		"max int64":   strconv.FormatInt(math.MaxInt64, 10),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tokenURL, _ := fixedTokenEndpoint(t, func(int32) map[string]any {
				return map[string]any{"access_token": "tok", "token_type": "Bearer", "expires_in": expiresIn}
			})
			ts, err := baseJWTBearerConfig(t, newRSAKey(t), tokenURL).TokenSource(context.Background())
			require.NoError(t, err)
			tok, err := ts.Token()
			require.NoError(t, err)
			assert.True(t, tok.Expiry.After(time.Now().AddDate(10, 0, 0)), "expiry %s is far in the future", tok.Expiry)
			assert.True(t, tok.Valid())
		})
	}
}
