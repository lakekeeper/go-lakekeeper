//go:build e2e_cli

// `whoami` smoke across every supported auth mode. Validates that cobra flag
// wiring composes with the underlying core.AuthSource for each mode and that
// the resulting bearer is accepted by the server.
//
// Compose covers all three modes — for k8s mode it points --k8s-token-path
// at a temp file containing a Keycloak JWT, mirroring the existing
// integration cli_test pattern (see integration/cli_test.go for rationale).
//
// Kind exercises k8s mode against a *real* projected SA token mounted at the
// default path — that's the only thing kind buys us over compose. The token
// path flag is omitted so the AuthSource picks up its built-in default.

package clie2e

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWhoamiOAuth2(t *testing.T) {
	t.Parallel()

	args := append(authFlagsOAuth2(), "whoami", "--output", "json")
	stdout, stderr, code := runRaw(t, nil, args...)
	require.Equalf(t, 0, code, "exit %d\nstderr: %s", code, stderr)

	var user struct {
		ID string `json:"id"`
	}
	decodeJSON(t, stdout, &user)
	assert.NotEmpty(t, user.ID)
}

func TestWhoamiAccessToken(t *testing.T) {
	t.Parallel()

	args := append(authFlagsAccessToken(t), "whoami", "--output", "json")
	stdout, stderr, code := runRaw(t, nil, args...)
	require.Equalf(t, 0, code, "exit %d\nstderr: %s", code, stderr)

	var user struct {
		ID string `json:"id"`
	}
	decodeJSON(t, stdout, &user)
	assert.NotEmpty(t, user.ID)
}

func TestWhoamiK8sServiceAccount(t *testing.T) {
	t.Parallel()

	args := []string{
		"--base-url", os.Getenv("LAKEKEEPER_BASE_URL"),
		"--auth-mode", "k8s",
	}

	switch activeBackend.Name() {
	case BackendCompose:
		// Compose has no real Kubernetes; we point --k8s-token-path
		// at a Keycloak JWT and the server accepts it as OIDC.
		tokenPath := filepath.Join(t.TempDir(), "token")
		require.NoError(t, os.WriteFile(tokenPath, []byte(freshKeycloakToken(t)), 0o600))
		args = append(args, "--k8s-token-path", tokenPath)
	case BackendKind:
		// Kind: the projected SA token sits at the default path
		// inside the pod — no flag needed.
	}

	args = append(args, "whoami", "--output", "json")
	stdout, stderr, code := runRaw(t, nil, args...)
	require.Equalf(t, 0, code, "exit %d\nstderr: %s", code, stderr)

	var user struct {
		ID string `json:"id"`
	}
	decodeJSON(t, stdout, &user)
	assert.NotEmpty(t, user.ID)
}

// With --resource, the token request carries a resource indicator (RFC 8707).
// The test realm's Keycloak binds the token to it, the server URL: it becomes
// the token's only audience. lkctl runs against a proxy that records the
// tokens it sends, since a token that is not bound works too. Like
// TestWhoamiOAuth2 it needs Keycloak, so e2e/kind/run.sh leaves it out of its
// allow-list.
func TestWhoamiOAuth2WithResource(t *testing.T) {
	t.Parallel()

	baseURL := os.Getenv("LAKEKEEPER_BASE_URL")
	proxyURL, tokens := bearerRecordingProxy(t, baseURL)
	// The second --base-url wins: lkctl talks to the server through the proxy.
	args := append(authFlagsOAuth2(),
		"--base-url", proxyURL,
		"--resource", baseURL,
		"whoami", "--output", "json")
	stdout, stderr, code := runRaw(t, nil, args...)
	require.Equalf(t, 0, code, "exit %d\nstderr: %s", code, stderr)

	var user struct {
		ID string `json:"id"`
	}
	decodeJSON(t, stdout, &user)
	assert.NotEmpty(t, user.ID)

	sent := tokens()
	require.NotEmpty(t, sent, "lkctl sends a bearer token")
	for _, token := range sent {
		assert.Equal(t, []string{baseURL}, tokenAudience(t, token))
	}
}

// bearerRecordingProxy starts a reverse proxy to the server at target. It
// returns the proxy's URL and a function that returns the bearer tokens of
// the requests forwarded so far.
func bearerRecordingProxy(t *testing.T, target string) (string, func() []string) {
	t.Helper()
	u, err := url.Parse(target)
	require.NoError(t, err)
	forward := httputil.NewSingleHostReverseProxy(u)

	var (
		mu     sync.Mutex
		tokens []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
			mu.Lock()
			tokens = append(tokens, token)
			mu.Unlock()
		}
		forward.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	return srv.URL, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(tokens)
	}
}

// tokenAudience returns the aud claim of a JWT, without verifying it. RFC
// 7519 allows a single audience as a string; Keycloak sends one that way.
func tokenAudience(t *testing.T, token string) []string {
	t.Helper()
	parts := strings.Split(token, ".")
	require.Len(t, parts, 3, "a JWT has three parts")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	require.NoError(t, err)
	var claims struct {
		Aud json.RawMessage `json:"aud"`
	}
	require.NoError(t, json.Unmarshal(payload, &claims))

	var aud []string
	if json.Unmarshal(claims.Aud, &aud) == nil {
		return aud
	}
	var one string
	require.NoError(t, json.Unmarshal(claims.Aud, &one), "aud is a string or an array of strings")
	return []string{one}
}
