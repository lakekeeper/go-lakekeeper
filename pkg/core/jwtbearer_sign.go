package core

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// JWTAlgorithm is a JWS signing algorithm (RFC 7518, section 3.1) for the
// assertion of the JWT bearer grant.
type JWTAlgorithm string

const (
	// JWTAlgRS256 is RSASSA-PKCS1-v1_5 with SHA-256.
	JWTAlgRS256 JWTAlgorithm = "RS256"
)

// validateAlgorithm reports whether c.Algorithm can sign with c.Key. It
// looks only at c.Key.Public(), never at the Signer's concrete type, so a
// signer that wraps a key held in a KMS or HSM works too.
func (c *JWTBearerConfig) validateAlgorithm() error {
	_, err := c.resolvedAlgorithm()
	return err
}

// resolvedAlgorithm returns the algorithm that signs the assertion:
// c.Algorithm, or the default for c.Key's type when it is unset. It is an
// error when the algorithm does not fit the key, or the key's type has no
// default.
func (c *JWTBearerConfig) resolvedAlgorithm() (JWTAlgorithm, error) {
	if _, ok := c.Key.Public().(*rsa.PublicKey); !ok {
		return "", fmt.Errorf("JWTBearerConfig: unsupported key type %T; want an RSA key", c.Key.Public())
	}
	switch c.Algorithm {
	case "", JWTAlgRS256:
		return JWTAlgRS256, nil
	default:
		return "", fmt.Errorf("JWTBearerConfig: unsupported Algorithm %q", c.Algorithm)
	}
}

// signJWT returns the compact JWS (RFC 7515, section 7.1) of header and
// claims, signed by key with alg.
//
// It signs with the standard library through crypto.Signer rather than a
// JWT library: golang-jwt signs only with concrete *rsa.PrivateKey and
// *ecdsa.PrivateKey keys, not with a crypto.Signer such as a key held in a
// KMS or HSM, and go-jose's cryptosigner signs PS* with the longest possible
// salt, which strict verifiers reject.
func signJWT(key crypto.Signer, alg JWTAlgorithm, header, claims map[string]any) (string, error) {
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("encode JWT header: %w", err)
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("encode JWT claims: %w", err)
	}
	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString(headerJSON) + "." + enc.EncodeToString(claimsJSON)

	var sig []byte
	switch alg {
	case JWTAlgRS256:
		digest := sha256.Sum256([]byte(signingInput))
		// crypto.SHA256 as the SignerOpts selects PKCS#1 v1.5 for an RSA key.
		sig, err = key.Sign(rand.Reader, digest[:], crypto.SHA256)
	default:
		return "", fmt.Errorf("unsupported JWT algorithm %q", alg)
	}
	if err != nil {
		return "", fmt.Errorf("sign JWT with %s: %w", alg, err)
	}
	return signingInput + "." + enc.EncodeToString(sig), nil
}
