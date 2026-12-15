package core

import (
	"context"
	"crypto"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"io"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// signAndFetch logs in with cfg and returns the assertion form the token
// endpoint received.
func signAndFetch(t *testing.T, cfg *JWTBearerConfig, endpoint *jwtEndpoint) recordedTokenRequest {
	t.Helper()
	ts, err := cfg.TokenSource(context.Background())
	require.NoError(t, err)
	_, err = ts.Token()
	require.NoError(t, err)
	return endpoint.Last(t)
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
		alg    JWTAlgorithm
		method jwt.SigningMethod
		key    func(t *testing.T) crypto.Signer
	}{
		{JWTAlgRS256, jwt.SigningMethodRS256, rsaSigner},
		{JWTAlgRS384, jwt.SigningMethodRS384, rsaSigner},
		{JWTAlgRS512, jwt.SigningMethodRS512, rsaSigner},
		{JWTAlgPS256, jwt.SigningMethodPS256, rsaSigner},
		{JWTAlgPS384, jwt.SigningMethodPS384, rsaSigner},
		{JWTAlgPS512, jwt.SigningMethodPS512, rsaSigner},
		{JWTAlgES256, jwt.SigningMethodES256, ecSigner(elliptic.P256())},
		{JWTAlgES384, jwt.SigningMethodES384, ecSigner(elliptic.P384())},
		{JWTAlgES512, jwt.SigningMethodES512, ecSigner(elliptic.P521())},
	} {
		t.Run(string(tc.alg), func(t *testing.T) {
			t.Parallel()
			key := tc.key(t)
			endpoint := newJWTEndpoint(t)
			cfg := baseJWTBearerConfig(t, key, endpoint.URL)
			cfg.Algorithm = tc.alg

			form := signAndFetch(t, cfg, endpoint).Form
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
	for alg, h := range map[JWTAlgorithm]crypto.Hash{
		JWTAlgPS256: crypto.SHA256, JWTAlgPS384: crypto.SHA384, JWTAlgPS512: crypto.SHA512,
	} {
		t.Run(string(alg), func(t *testing.T) {
			t.Parallel()
			endpoint := newJWTEndpoint(t)
			cfg := baseJWTBearerConfig(t, key, endpoint.URL)
			cfg.Algorithm = alg

			assertion := signAndFetch(t, cfg, endpoint).Form.Get("assertion")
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
// bytes R or S have.
func TestJWTBearerConfig_TokenSource_ECSignatureIsFixedSize(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		alg   JWTAlgorithm
		curve elliptic.Curve
		size  int
	}{
		{JWTAlgES256, elliptic.P256(), 64},
		{JWTAlgES384, elliptic.P384(), 96},
		{JWTAlgES512, elliptic.P521(), 132},
	} {
		t.Run(string(tc.alg), func(t *testing.T) {
			t.Parallel()
			key := newECKey(t, tc.curve)
			for range 300 {
				assertion, err := signJWT(key, tc.alg, map[string]any{"alg": string(tc.alg)}, map[string]any{"a": 1})
				require.NoError(t, err)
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
		alg    JWTAlgorithm
		method jwt.SigningMethod
	}{
		{"RSA default", rsaKey, "", jwt.SigningMethodRS256},
		{"RSA PS384", rsaKey, JWTAlgPS384, jwt.SigningMethodPS384},
		{"EC default", ecKey, "", jwt.SigningMethodES256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			endpoint := newJWTEndpoint(t)
			cfg := baseJWTBearerConfig(t, kmsSigner{tc.key}, endpoint.URL)
			cfg.Algorithm = tc.alg

			form := signAndFetch(t, cfg, endpoint).Form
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
			endpoint := newJWTEndpoint(t)
			cfg := baseJWTBearerConfig(t, key, endpoint.URL)

			form := signAndFetch(t, cfg, endpoint).Form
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
		alg  JWTAlgorithm
	}{
		{"RS256 with EC key", ecSigner(elliptic.P256()), JWTAlgRS256},
		{"RS512 with EC key", ecSigner(elliptic.P384()), JWTAlgRS512},
		{"PS256 with EC key", ecSigner(elliptic.P256()), JWTAlgPS256},
		{"PS512 with EC key", ecSigner(elliptic.P521()), JWTAlgPS512},
		{"ES256 with RSA key", rsaSigner, JWTAlgES256},
		{"ES384 with RSA key", rsaSigner, JWTAlgES384},
		{"ES512 with RSA key", rsaSigner, JWTAlgES512},
		{"ES256 with P-384 key", ecSigner(elliptic.P384()), JWTAlgES256},
		{"ES384 with P-256 key", ecSigner(elliptic.P256()), JWTAlgES384},
		{"ES512 with P-384 key", ecSigner(elliptic.P384()), JWTAlgES512},
		{"unknown algorithm with RSA key", rsaSigner, "HS256"},
		{"unknown algorithm with EC key", ecSigner(elliptic.P256()), "none"},
		{"no algorithm with P-224 key", ecSigner(elliptic.P224()), ""},
		{"ES256 with P-224 key", ecSigner(elliptic.P224()), JWTAlgES256},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			endpoint := newJWTEndpoint(t)
			cfg := baseJWTBearerConfig(t, tc.key(t), endpoint.URL)
			cfg.Algorithm = tc.alg

			_, err := cfg.TokenSource(context.Background())
			require.Error(t, err)
			_, err = NewJWTBearerAuthSource(context.Background(), cfg, TokenKindAccess)
			require.Error(t, err)
			assert.Empty(t, endpoint.Requests(), "no request is sent")
		})
	}
}
