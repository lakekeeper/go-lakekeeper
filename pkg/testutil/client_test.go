package testutil_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

// postToken sends a token request with form and header to tokenURL and
// returns the decoded JSON response.
func postToken(t *testing.T, tokenURL string, form url.Values, header http.Header) map[string]any {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header = header.Clone()
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	return body
}

// TokenEndpoint records each request's headers next to its form values.
func TestTokenEndpoint_RecordsHeaders(t *testing.T) {
	t.Parallel()
	tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)

	postToken(t, tokenURL, url.Values{"grant_type": {"a"}}, http.Header{"Authorization": {"Basic first"}})
	postToken(t, tokenURL, url.Values{"grant_type": {"b"}}, http.Header{"X-Test": {"second"}})

	headers := reqs.Headers()
	require.Len(t, headers, 2)
	assert.Equal(t, "Basic first", headers[0].Get("Authorization"))
	assert.Empty(t, headers[1].Get("Authorization"))
	assert.Equal(t, "second", reqs.LastHeader(t).Get("X-Test"))
	assert.Equal(t, "b", reqs.Last(t).Get("grant_type"))

	headers[1].Set("X-Test", "changed")
	assert.Equal(t, "second", reqs.LastHeader(t).Get("X-Test"), "Headers returns copies")
}

// Without options, a response carries neither a refresh token nor an ID
// token; the options add them.
func TestTokenEndpoint_Options(t *testing.T) {
	t.Parallel()

	t.Run("default response", func(t *testing.T) {
		t.Parallel()
		tokenURL, _ := testutil.TokenEndpoint(t, time.Hour)
		body := postToken(t, tokenURL, url.Values{}, http.Header{})
		assert.Equal(t, "token-1", body["access_token"])
		assert.NotContains(t, body, "refresh_token")
		assert.NotContains(t, body, "id_token")
	})

	t.Run("refresh token and ID token", func(t *testing.T) {
		t.Parallel()
		tokenURL, _ := testutil.TokenEndpoint(t, time.Hour,
			testutil.WithTokenRefreshToken("rt"),
			testutil.WithTokenIDToken(func(n int) string { return "id-" + strconv.Itoa(n) }),
		)
		postToken(t, tokenURL, url.Values{}, http.Header{})
		body := postToken(t, tokenURL, url.Values{}, http.Header{})
		assert.Equal(t, "token-2", body["access_token"])
		assert.Equal(t, "rt", body["refresh_token"])
		assert.Equal(t, "id-2", body["id_token"])
	})
}
