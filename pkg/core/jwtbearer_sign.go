package core

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	_ "crypto/sha256" // register SHA-256 and SHA-512 for crypto.Hash.New
	_ "crypto/sha512" // register SHA-384
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
)

// JWTAlgorithm is a JWS signing algorithm (RFC 7518, section 3.1) for the
// assertion of the JWT bearer grant.
type JWTAlgorithm string

const (
	// JWTAlgRS256 is RSASSA-PKCS1-v1_5 with SHA-256.
	JWTAlgRS256 JWTAlgorithm = "RS256"
	// JWTAlgRS384 is RSASSA-PKCS1-v1_5 with SHA-384.
	JWTAlgRS384 JWTAlgorithm = "RS384"
	// JWTAlgRS512 is RSASSA-PKCS1-v1_5 with SHA-512.
	JWTAlgRS512 JWTAlgorithm = "RS512"
	// JWTAlgPS256 is RSASSA-PSS with SHA-256 and a 32-byte salt.
	JWTAlgPS256 JWTAlgorithm = "PS256"
	// JWTAlgPS384 is RSASSA-PSS with SHA-384 and a 48-byte salt.
	JWTAlgPS384 JWTAlgorithm = "PS384"
	// JWTAlgPS512 is RSASSA-PSS with SHA-512 and a 64-byte salt.
	JWTAlgPS512 JWTAlgorithm = "PS512"
	// JWTAlgES256 is ECDSA on P-256 with SHA-256.
	JWTAlgES256 JWTAlgorithm = "ES256"
	// JWTAlgES384 is ECDSA on P-384 with SHA-384.
	JWTAlgES384 JWTAlgorithm = "ES384"
	// JWTAlgES512 is ECDSA on P-521 with SHA-512.
	JWTAlgES512 JWTAlgorithm = "ES512"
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
	switch pub := c.Key.Public().(type) {
	case *rsa.PublicKey:
		switch c.Algorithm {
		case "":
			return JWTAlgRS256, nil
		case JWTAlgRS256, JWTAlgRS384, JWTAlgRS512, JWTAlgPS256, JWTAlgPS384, JWTAlgPS512:
			return c.Algorithm, nil
		case JWTAlgES256, JWTAlgES384, JWTAlgES512:
			return "", fmt.Errorf("JWTBearerConfig: Algorithm %s needs an EC key, but Key is an RSA key", c.Algorithm)
		}
	case *ecdsa.PublicKey:
		want, err := ecAlgorithm(pub.Curve)
		if err != nil {
			return "", fmt.Errorf("JWTBearerConfig: %w", err)
		}
		switch c.Algorithm {
		case "", want:
			return want, nil
		case JWTAlgES256, JWTAlgES384, JWTAlgES512:
			return "", fmt.Errorf("JWTBearerConfig: Algorithm %s does not fit Key on curve %s; want %s",
				c.Algorithm, pub.Curve.Params().Name, want)
		case JWTAlgRS256, JWTAlgRS384, JWTAlgRS512, JWTAlgPS256, JWTAlgPS384, JWTAlgPS512:
			return "", fmt.Errorf("JWTBearerConfig: Algorithm %s needs an RSA key, but Key is an EC key", c.Algorithm)
		}
	default:
		return "", fmt.Errorf("JWTBearerConfig: unsupported key type %T; want an RSA key or an EC key on P-256, P-384 or P-521", pub)
	}
	return "", fmt.Errorf("JWTBearerConfig: unsupported Algorithm %q", c.Algorithm)
}

// ecAlgorithm returns the ES* algorithm for an EC key on curve (RFC 7518,
// section 3.4).
func ecAlgorithm(curve elliptic.Curve) (JWTAlgorithm, error) {
	switch curve {
	case elliptic.P256():
		return JWTAlgES256, nil
	case elliptic.P384():
		return JWTAlgES384, nil
	case elliptic.P521():
		return JWTAlgES512, nil
	default:
		return "", fmt.Errorf("unsupported EC curve %s; want P-256, P-384 or P-521", curve.Params().Name)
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

	hash, err := algorithmHash(alg)
	if err != nil {
		return "", err
	}
	h := hash.New()
	h.Write([]byte(signingInput))
	digest := h.Sum(nil)

	var sig []byte
	switch alg {
	case JWTAlgRS256, JWTAlgRS384, JWTAlgRS512:
		// A bare crypto.Hash as the SignerOpts selects PKCS#1 v1.5.
		sig, err = key.Sign(rand.Reader, digest, hash)
	case JWTAlgPS256, JWTAlgPS384, JWTAlgPS512:
		// The salt is as long as the hash (RFC 7518, section 3.5). The
		// explicit length, not rsa.PSSSaltLengthEqualsHash, keeps a signer
		// that does not know the sentinel working.
		sig, err = key.Sign(rand.Reader, digest, &rsa.PSSOptions{SaltLength: hash.Size(), Hash: hash})
	case JWTAlgES256, JWTAlgES384, JWTAlgES512:
		var der []byte
		der, err = key.Sign(rand.Reader, digest, hash)
		if err == nil {
			sig, err = ecdsaDERToRS(der, key.Public(), alg)
		}
	}
	if err != nil {
		return "", fmt.Errorf("sign JWT with %s: %w", alg, err)
	}
	return signingInput + "." + enc.EncodeToString(sig), nil
}

// algorithmHash returns the hash of alg's signature scheme.
func algorithmHash(alg JWTAlgorithm) (crypto.Hash, error) {
	switch alg {
	case JWTAlgRS256, JWTAlgPS256, JWTAlgES256:
		return crypto.SHA256, nil
	case JWTAlgRS384, JWTAlgPS384, JWTAlgES384:
		return crypto.SHA384, nil
	case JWTAlgRS512, JWTAlgPS512, JWTAlgES512:
		return crypto.SHA512, nil
	default:
		return 0, fmt.Errorf("unsupported JWT algorithm %q", alg)
	}
}

// ecdsaDERToRS turns an ASN.1 DER ECDSA signature, which crypto.Signer
// returns, into the fixed-size R||S form of JWS (RFC 7518, section 3.4):
// R and S each left-padded to the curve's byte length.
func ecdsaDERToRS(der []byte, pub crypto.PublicKey, alg JWTAlgorithm) ([]byte, error) {
	ecPub, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("%s needs an EC key, got %T", alg, pub)
	}
	var sig struct{ R, S *big.Int }
	rest, err := asn1.Unmarshal(der, &sig)
	if err != nil {
		return nil, fmt.Errorf("decode ECDSA signature: %w", err)
	}
	if len(rest) != 0 {
		return nil, errors.New("decode ECDSA signature: trailing data")
	}
	size := (ecPub.Curve.Params().BitSize + 7) / 8
	if sig.R == nil || sig.S == nil || sig.R.Sign() <= 0 || sig.S.Sign() <= 0 ||
		sig.R.BitLen() > size*8 || sig.S.BitLen() > size*8 {
		return nil, errors.New("decode ECDSA signature: R or S out of range")
	}
	out := make([]byte, 2*size)
	sig.R.FillBytes(out[:size])
	sig.S.FillBytes(out[size:])
	return out, nil
}
