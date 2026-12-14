package commands

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

func TestNewClientReturnsValidationError(t *testing.T) {
	t.Parallel()

	_, err := newClient(context.Background(), &clientOptions{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "base url is required")
}

func TestClientOptionsValidate(t *testing.T) {
	t.Parallel()

	oauth2Full := clientOptions{
		baseURL:      "http://localhost:8181",
		authMode:     "oauth2",
		tokenURL:     "http://localhost:8080/realms/iceberg/protocol/openid-connect/token",
		clientID:     "id",
		clientSecret: "secret",
		scope:        []string{"lakekeeper"},
	}
	require.NoError(t, oauth2Full.validate())

	tokenFull := clientOptions{
		baseURL:     "http://localhost:8181",
		authMode:    "token",
		accessToken: "abc",
	}
	require.NoError(t, tokenFull.validate())

	k8sBare := clientOptions{
		baseURL:  "http://localhost:8181",
		authMode: "k8s",
	}
	require.NoError(t, k8sBare.validate())

	k8sWithPath := clientOptions{
		baseURL:      "http://localhost:8181",
		authMode:     "k8s",
		k8sTokenPath: "/var/run/secrets/kubernetes.io/serviceaccount/token",
	}
	require.NoError(t, k8sWithPath.validate())

	mutateOAuth2 := func(mutate func(*clientOptions)) clientOptions {
		out := oauth2Full
		mutate(&out)
		return out
	}

	cases := []struct {
		name    string
		opts    clientOptions
		wantMsg string
	}{
		{
			"base url missing",
			clientOptions{authMode: "oauth2"},
			"base url",
		},
		{
			"oauth2: token url missing",
			mutateOAuth2(func(o *clientOptions) { o.tokenURL = "" }),
			"token url",
		},
		{
			"oauth2: client id missing",
			mutateOAuth2(func(o *clientOptions) { o.clientID = "" }),
			"client id",
		},
		{
			"oauth2: client secret missing",
			mutateOAuth2(func(o *clientOptions) { o.clientSecret = "" }),
			"client secret",
		},
		{
			"oauth2: scope missing",
			mutateOAuth2(func(o *clientOptions) { o.scope = nil }),
			"scope",
		},
		{
			"token: access token missing",
			clientOptions{baseURL: "http://localhost:8181", authMode: "token"},
			"access token",
		},
		{
			"unknown auth mode",
			clientOptions{baseURL: "http://localhost:8181", authMode: "saml"},
			`unknown auth mode "saml"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.opts.validate()
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantMsg)
		})
	}
}

// With oauth2, newClient fetches the first token itself, so a wrong token URL
// or wrong credentials fail before any request reaches Lakekeeper.
func TestNewClientOAuth2FailsEarly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		tokenURL func(*testing.T) string
	}{
		{name: "wrong credentials", tokenURL: func(t *testing.T) string {
			t.Helper()
			return testutil.FailingTokenEndpoint(t, http.StatusUnauthorized)
		}},
		{name: "wrong token URL", tokenURL: func(t *testing.T) string {
			t.Helper()
			_, tokenURL := testutil.NewServer(t) // answers 404 to the token request
			return tokenURL
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mux, baseURL := testutil.NewServer(t)
			lakekeeper := testutil.Respond(t, mux, "/", http.StatusOK, map[string]any{})

			_, err := newClient(t.Context(), &clientOptions{
				baseURL:      baseURL,
				authMode:     authModeOAuth2,
				tokenURL:     tc.tokenURL(t),
				clientID:     "id",
				clientSecret: "wrong",
				scope:        []string{"lakekeeper"},
			})

			require.Error(t, err)
			assert.Contains(t, err.Error(), "initial token fetch failed")
			assert.Zero(t, lakekeeper.Len(), "no request may reach Lakekeeper")
		})
	}
}

// oauth2Options returns client options for oauth2 against the token endpoint
// at tokenURL and a Lakekeeper stub, with resource as the resource indicator.
func oauth2Options(t *testing.T, tokenURL, resource string) *clientOptions {
	t.Helper()
	_, baseURL := testutil.NewServer(t)
	return &clientOptions{
		baseURL:      baseURL,
		authMode:     authModeOAuth2,
		tokenURL:     tokenURL,
		clientID:     "id",
		clientSecret: "secret",
		scope:        []string{"lakekeeper"},
		resource:     resource,
	}
}

func TestNewClientOAuth2SendsResource(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

	_, err := newClient(t.Context(), oauth2Options(t, tokenURL, "https://lakekeeper.example.com"))

	require.NoError(t, err)
	assert.Equal(t, "https://lakekeeper.example.com", tokens.Last(t).Get("resource"))
}

// Identity providers without resource indicators ignore the parameter, so
// a typo in --resource fails here, before the token request.
func TestNewClientOAuth2RejectsInvalidResource(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

	_, err := newClient(t.Context(), oauth2Options(t, tokenURL, "lakekeeper.example.com"))

	require.ErrorContains(t, err, `resource "lakekeeper.example.com" must be an absolute URI`)
	assert.Zero(t, tokens.Len())
}

func TestNewClientOAuth2OmitsEmptyResource(t *testing.T) {
	t.Parallel()
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

	_, err := newClient(t.Context(), oauth2Options(t, tokenURL, ""))

	require.NoError(t, err)
	assert.NotContains(t, tokens.Last(t), "resource")
}

// A LAKEKEEPER_RESOURCE left in the environment must not break the other
// auth modes: they send no token requests, so they ignore it, with a
// warning. Not parallel: it hooks the global logger.
func TestNewClientOtherModesWarnAndIgnoreResource(t *testing.T) {
	tokenPath := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(tokenPath, []byte("abc"), 0o600))

	for name, opts := range map[string]clientOptions{
		"token": {authMode: authModeToken, accessToken: "abc"},
		"k8s":   {authMode: authModeK8s, k8sTokenPath: tokenPath},
	} {
		t.Run(name, func(t *testing.T) {
			_, baseURL := testutil.NewServer(t)
			hook := logtest.NewGlobal()
			t.Cleanup(func() { log.StandardLogger().ReplaceHooks(make(log.LevelHooks)) })
			opts.baseURL = baseURL
			opts.resource = "https://lakekeeper.example.com"

			c, err := newClient(t.Context(), &opts)

			require.NoError(t, err)
			assert.NotNil(t, c)
			require.NotNil(t, hook.LastEntry(), "want a warning")
			assert.Equal(t, log.WarnLevel, hook.LastEntry().Level)
			assert.Contains(t, hook.LastEntry().Message, "--resource")
			assert.Contains(t, hook.LastEntry().Message, name)
		})
	}
}
