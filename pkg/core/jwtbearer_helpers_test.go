package core_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"net/url"
	"sync"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
)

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
func baseJWTBearerConfig(t *testing.T, key crypto.Signer, tokenURL string) *core.JWTBearerConfig {
	t.Helper()
	return &core.JWTBearerConfig{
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
