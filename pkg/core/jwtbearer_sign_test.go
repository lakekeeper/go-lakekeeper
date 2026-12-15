package core_test

import (
	"context"
	"crypto"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

// signAndFetch logs in with cfg and returns the token request form the token
// endpoint received.
func signAndFetch(t *testing.T, cfg *core.JWTBearerConfig, reqs *testutil.TokenRequests) url.Values {
	t.Helper()
	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	_, err = ts.Token()
	require.NoError(t, err)
	return reqs.Last(t)
}

// kmsSigner exposes only Public and Sign, as a key held in a KMS or HSM
// does: it is neither a *rsa.PrivateKey nor an *ecdsa.PrivateKey.
type kmsSigner struct{ inner crypto.Signer }

func (k kmsSigner) Public() crypto.PublicKey { return k.inner.Public() }
func (k kmsSigner) Sign(r io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	return k.inner.Sign(r, digest, opts)
}

// Every supported algorithm signs an assertion that golang-jwt verifies with
// the public key.
func TestJWTBearerConfig_TokenSource_Algorithms(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		alg    core.JWTAlgorithm
		method jwt.SigningMethod
		key    func(t *testing.T) crypto.Signer
	}{
		{core.JWTAlgRS256, jwt.SigningMethodRS256, rsaSigner},
		{core.JWTAlgRS384, jwt.SigningMethodRS384, rsaSigner},
		{core.JWTAlgRS512, jwt.SigningMethodRS512, rsaSigner},
		{core.JWTAlgPS256, jwt.SigningMethodPS256, rsaSigner},
		{core.JWTAlgPS384, jwt.SigningMethodPS384, rsaSigner},
		{core.JWTAlgPS512, jwt.SigningMethodPS512, rsaSigner},
		{core.JWTAlgES256, jwt.SigningMethodES256, ecSigner(elliptic.P256())},
		{core.JWTAlgES384, jwt.SigningMethodES384, ecSigner(elliptic.P384())},
		{core.JWTAlgES512, jwt.SigningMethodES512, ecSigner(elliptic.P521())},
	} {
		t.Run(string(tc.alg), func(t *testing.T) {
			t.Parallel()
			key := tc.key(t)
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, key, tokenURL)
			cfg.Algorithm = tc.alg

			form := signAndFetch(t, cfg, reqs)
			header, claims := parseAssertion(t, form, key.Public(), tc.method)
			assert.Equal(t, string(tc.alg), header["alg"])
			assert.Equal(t, "sa-1", claims["sub"])
		})
	}
}

func rsaSigner(t *testing.T) crypto.Signer {
	t.Helper()
	return newRSAKey(t)
}

func ecSigner(c elliptic.Curve) func(t *testing.T) crypto.Signer {
	return func(t *testing.T) crypto.Signer {
		t.Helper()
		return newECKey(t, c)
	}
}

// PS* uses a salt as long as the hash (RFC 7518, section 3.5): a verifier
// that requires exactly that length accepts the signature. golang-jwt's own
// verifier accepts any salt length, so this checks it by hand.
func TestJWTBearerConfig_TokenSource_PSSaltLengthEqualsHash(t *testing.T) {
	t.Parallel()
	key := newRSAKey(t)
	for alg, h := range map[core.JWTAlgorithm]crypto.Hash{
		core.JWTAlgPS256: crypto.SHA256, core.JWTAlgPS384: crypto.SHA384, core.JWTAlgPS512: crypto.SHA512,
	} {
		t.Run(string(alg), func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, key, tokenURL)
			cfg.Algorithm = alg

			assertion := signAndFetch(t, cfg, reqs).Get("assertion")
			parts := strings.Split(assertion, ".")
			require.Len(t, parts, 3)
			sig, err := base64.RawURLEncoding.DecodeString(parts[2])
			require.NoError(t, err)
			hash := h.New()
			hash.Write([]byte(parts[0] + "." + parts[1]))

			err = rsa.VerifyPSS(&key.PublicKey, h, hash.Sum(nil), sig, &rsa.PSSOptions{SaltLength: h.Size()})
			assert.NoError(t, err, "salt length must equal the hash length")
		})
	}
}

// An ES* signature is the fixed-size R||S form, however many leading zero
// bytes R or S have: check many assertions as the token endpoint receives
// them.
func TestJWTBearerConfig_TokenSource_ECSignatureIsFixedSize(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		alg   core.JWTAlgorithm
		curve elliptic.Curve
		size  int
	}{
		{core.JWTAlgES256, elliptic.P256(), 64},
		{core.JWTAlgES384, elliptic.P384(), 96},
		{core.JWTAlgES512, elliptic.P521(), 132},
	} {
		t.Run(string(tc.alg), func(t *testing.T) {
			t.Parallel()
			// A token that expires within a second makes every Token call
			// sign and send a new assertion.
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Second)
			cfg := baseJWTBearerConfig(t, newECKey(t, tc.curve), tokenURL)
			cfg.Algorithm = tc.alg
			ts, err := cfg.TokenSource(context.Background())
			require.NoError(t, err)

			for range 300 {
				_, err := ts.Token()
				require.NoError(t, err)
			}

			forms := reqs.All()
			require.Len(t, forms, 300)
			for _, form := range forms {
				assertion := form.Get("assertion")
				sig, err := base64.RawURLEncoding.DecodeString(assertion[strings.LastIndex(assertion, ".")+1:])
				require.NoError(t, err)
				require.Len(t, sig, tc.size)
			}
		})
	}
}

// A crypto.Signer that is not a concrete *rsa.PrivateKey or
// *ecdsa.PrivateKey, as a KMS signer is, signs with every algorithm.
func TestJWTBearerConfig_TokenSource_WrappedSigner(t *testing.T) {
	t.Parallel()
	rsaKey := newRSAKey(t)
	ecKey := newECKey(t, elliptic.P256())
	for _, tc := range []struct {
		name   string
		key    crypto.Signer
		alg    core.JWTAlgorithm
		method jwt.SigningMethod
	}{
		{"RSA default", rsaKey, "", jwt.SigningMethodRS256},
		{"RSA PS384", rsaKey, core.JWTAlgPS384, jwt.SigningMethodPS384},
		{"EC default", ecKey, "", jwt.SigningMethodES256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, kmsSigner{tc.key}, tokenURL)
			cfg.Algorithm = tc.alg

			form := signAndFetch(t, cfg, reqs)
			parseAssertion(t, form, tc.key.Public(), tc.method)
		})
	}
}

// Without an Algorithm, the key decides: RS256 for RSA, and ES256, ES384 or
// ES512 for EC on P-256, P-384 or P-521.
func TestJWTBearerConfig_TokenSource_DefaultAlgorithm(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		key    func(t *testing.T) crypto.Signer
		method jwt.SigningMethod
	}{
		{"RSA", rsaSigner, jwt.SigningMethodRS256},
		{"EC P-256", ecSigner(elliptic.P256()), jwt.SigningMethodES256},
		{"EC P-384", ecSigner(elliptic.P384()), jwt.SigningMethodES384},
		{"EC P-521", ecSigner(elliptic.P521()), jwt.SigningMethodES512},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			key := tc.key(t)
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, key, tokenURL)

			form := signAndFetch(t, cfg, reqs)
			header, _ := parseAssertion(t, form, key.Public(), tc.method)
			assert.Equal(t, tc.method.Alg(), header["alg"])
		})
	}
}

// An algorithm that does not fit the key, an unknown algorithm and a key
// with no default are configuration errors from TokenSource and
// NewJWTBearerAuthSource, before any request is sent.
func TestJWTBearerConfig_AlgorithmKeyMismatch(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		key  func(t *testing.T) crypto.Signer
		alg  core.JWTAlgorithm
	}{
		{"RS256 with EC key", ecSigner(elliptic.P256()), core.JWTAlgRS256},
		{"RS512 with EC key", ecSigner(elliptic.P384()), core.JWTAlgRS512},
		{"PS256 with EC key", ecSigner(elliptic.P256()), core.JWTAlgPS256},
		{"PS512 with EC key", ecSigner(elliptic.P521()), core.JWTAlgPS512},
		{"ES256 with RSA key", rsaSigner, core.JWTAlgES256},
		{"ES384 with RSA key", rsaSigner, core.JWTAlgES384},
		{"ES512 with RSA key", rsaSigner, core.JWTAlgES512},
		{"ES256 with P-384 key", ecSigner(elliptic.P384()), core.JWTAlgES256},
		{"ES384 with P-256 key", ecSigner(elliptic.P256()), core.JWTAlgES384},
		{"ES512 with P-384 key", ecSigner(elliptic.P384()), core.JWTAlgES512},
		{"unknown algorithm with RSA key", rsaSigner, "HS256"},
		{"unknown algorithm with EC key", ecSigner(elliptic.P256()), "none"},
		{"no algorithm with P-224 key", ecSigner(elliptic.P224()), ""},
		{"ES256 with P-224 key", ecSigner(elliptic.P224()), core.JWTAlgES256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tokenURL, reqs := testutil.TokenEndpoint(t, time.Hour)
			cfg := baseJWTBearerConfig(t, tc.key(t), tokenURL)
			cfg.Algorithm = tc.alg

			_, err := cfg.TokenSource(context.Background())
			require.Error(t, err)
			_, err = core.NewJWTBearerAuthSource(context.Background(), cfg, core.TokenKindAccess)
			require.Error(t, err)
			assert.Zero(t, reqs.Len(), "no request is sent")
		})
	}
}
