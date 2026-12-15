package core

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

// recordedTokenRequest is a token request a jwtEndpoint received.
type recordedTokenRequest struct {
	Header http.Header
	Form   url.Values
}

// jwtEndpoint is a fake token endpoint for the JWT bearer grant. It records
// every request. Package core's tests cannot use testutil.TokenEndpoint:
// testutil imports client, which imports core.
type jwtEndpoint struct {
	URL string

	mu       sync.Mutex
	requests []recordedTokenRequest
}

// jwtEndpointConfig holds the jwtEndpointOption settings.
type jwtEndpointConfig struct {
	expiresIn    int
	refreshToken string
	idToken      func(n int32) string
	status       int
	tokenType    string
}

type jwtEndpointOption func(*jwtEndpointConfig)

// withExpiresIn sets expires_in of every response; the default is 3600.
// golang.org/x/oauth2 treats a token as expired 10 seconds before its
// expiry, so a value under 10 makes every Token call fetch a new token.
func withExpiresIn(seconds int) jwtEndpointOption {
	return func(c *jwtEndpointConfig) { c.expiresIn = seconds }
}

// withRefreshToken adds the refresh token rt to every response.
func withRefreshToken(rt string) jwtEndpointOption {
	return func(c *jwtEndpointConfig) { c.refreshToken = rt }
}

// withEndpointIDToken adds id_token = f(n) to the response to the n-th
// request. (withIDToken is taken by auth_test.go.)
func withEndpointIDToken(f func(n int32) string) jwtEndpointOption {
	return func(c *jwtEndpointConfig) { c.idToken = f }
}

// withStatus fails every request with code. A 4xx other than 429 carries the
// OAuth error invalid_request; a 429 or 5xx has no body, as
// testutil.FailingTokenEndpoint does.
func withStatus(code int) jwtEndpointOption {
	return func(c *jwtEndpointConfig) { c.status = code }
}

// withTokenType sets token_type of every response; the default is Bearer.
func withTokenType(tokenType string) jwtEndpointOption {
	return func(c *jwtEndpointConfig) { c.tokenType = tokenType }
}

// newJWTEndpoint starts a token endpoint that grants every request with the
// access token "token-<n>" of type Bearer for the n-th request, unless opts
// say otherwise. The server is closed when the test ends.
func newJWTEndpoint(t *testing.T, opts ...jwtEndpointOption) *jwtEndpoint {
	t.Helper()
	cfg := jwtEndpointConfig{expiresIn: 3600, tokenType: "Bearer"}
	for _, opt := range opts {
		opt(&cfg)
	}
	e := &jwtEndpoint{}
	var count atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("jwtEndpoint: parse form: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		e.mu.Lock()
		e.requests = append(e.requests, recordedTokenRequest{Header: r.Header.Clone(), Form: r.PostForm})
		e.mu.Unlock()
		n := count.Add(1)

		if cfg.status != 0 {
			if cfg.status < http.StatusInternalServerError && cfg.status != http.StatusTooManyRequests {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(cfg.status)
				_, _ = w.Write([]byte(`{"error":"invalid_request"}`))
				return
			}
			w.WriteHeader(cfg.status)
			return
		}

		resp := map[string]any{
			"access_token": fmt.Sprintf("token-%d", n),
			"token_type":   cfg.tokenType,
			"expires_in":   cfg.expiresIn,
		}
		if cfg.refreshToken != "" {
			resp["refresh_token"] = cfg.refreshToken
		}
		if cfg.idToken != nil {
			resp["id_token"] = cfg.idToken(n)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	e.URL = srv.URL
	return e
}

// Requests returns the requests received so far, oldest first.
func (e *jwtEndpoint) Requests() []recordedTokenRequest {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]recordedTokenRequest(nil), e.requests...)
}

// Last returns the most recent request. It fails the test immediately if no
// request was received.
func (e *jwtEndpoint) Last(t *testing.T) recordedTokenRequest {
	t.Helper()
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.requests) == 0 {
		t.Fatal("token endpoint received no request")
	}
	return e.requests[len(e.requests)-1]
}

// hangingJWTEndpoint starts a token endpoint that never answers: its handler
// returns only when the client gives up or the test ends. It returns the
// endpoint's URL.
func hangingJWTEndpoint(t *testing.T) string {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	// Registered after srv.Close, so it runs first: Close waits for handlers.
	t.Cleanup(func() { close(release) })
	return srv.URL
}

var (
	rsaKeyOnce sync.Once
	rsaKey     *rsa.PrivateKey
	rsaKeyErr  error
)

// newRSAKey returns a 2048-bit RSA key, the same one for the whole test
// binary: generating one takes long.
func newRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	rsaKeyOnce.Do(func() { rsaKey, rsaKeyErr = rsa.GenerateKey(rand.Reader, 2048) })
	require.NoError(t, rsaKeyErr)
	return rsaKey
}

// newECKey returns a new EC key on curve c.
func newECKey(t *testing.T, c elliptic.Curve) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(c, rand.Reader)
	require.NoError(t, err)
	return key
}

// baseJWTBearerConfig returns a config with every required input set, for
// key and the token endpoint at tokenURL.
func baseJWTBearerConfig(t *testing.T, key crypto.Signer, tokenURL string) *JWTBearerConfig {
	t.Helper()
	return &JWTBearerConfig{
		Key:      key,
		Issuer:   "issuer.test",
		Subject:  "sa-1",
		Audience: "https://idp.test/realms/x",
		TokenURL: tokenURL,
	}
}

// parseAssertion verifies the assertion in form with pub and method and
// returns its header and claims. It fails the test immediately if the
// assertion is missing or its signature does not verify.
func parseAssertion(t *testing.T, form url.Values, pub crypto.PublicKey, method jwt.SigningMethod) (map[string]any, jwt.MapClaims) {
	t.Helper()
	assertion := form.Get("assertion")
	require.NotEmpty(t, assertion, "the token request carries no assertion")
	claims := jwt.MapClaims{}
	token, err := jwt.ParseWithClaims(assertion, claims,
		func(*jwt.Token) (any, error) { return pub, nil },
		jwt.WithValidMethods([]string{method.Alg()}),
	)
	require.NoError(t, err, "the assertion does not verify")
	return token.Header, claims
}
