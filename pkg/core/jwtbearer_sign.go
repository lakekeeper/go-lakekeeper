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
	"time"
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

// signingScheme is how an algorithm signs.
type signingScheme int

const (
	schemePKCS1v15 signingScheme = iota // RSASSA-PKCS1-v1_5
	schemePSS                           // RSASSA-PSS
	schemeECDSA                         // ECDSA
)

// algorithmSpec describes a JWTAlgorithm: every place that depends on the
// algorithm reads it from algorithms.
type algorithmSpec struct {
	scheme signingScheme
	hash   crypto.Hash
	// curve is the curve of an ES* algorithm's key (RFC 7518, section 3.4)
	// and nil for the others.
	curve elliptic.Curve
}

// keyType names the type of key the algorithm signs with.
func (a algorithmSpec) keyType() string {
	if a.scheme == schemeECDSA {
		return "EC"
	}
	return "RSA"
}

var algorithms = map[JWTAlgorithm]algorithmSpec{
	JWTAlgRS256: {scheme: schemePKCS1v15, hash: crypto.SHA256},
	JWTAlgRS384: {scheme: schemePKCS1v15, hash: crypto.SHA384},
	JWTAlgRS512: {scheme: schemePKCS1v15, hash: crypto.SHA512},
	JWTAlgPS256: {scheme: schemePSS, hash: crypto.SHA256},
	JWTAlgPS384: {scheme: schemePSS, hash: crypto.SHA384},
	JWTAlgPS512: {scheme: schemePSS, hash: crypto.SHA512},
	JWTAlgES256: {scheme: schemeECDSA, hash: crypto.SHA256, curve: elliptic.P256()},
	JWTAlgES384: {scheme: schemeECDSA, hash: crypto.SHA384, curve: elliptic.P384()},
	JWTAlgES512: {scheme: schemeECDSA, hash: crypto.SHA512, curve: elliptic.P521()},
}

// minRSAKeyBits is the smallest RSA key RS* and PS* may sign with (RFC 7518,
// sections 3.3 and 3.5). crypto/rsa refuses only keys under 1024 bits.
const minRSAKeyBits = 2048

// defaultAlgorithm returns the algorithm that follows the public key pub:
// RS256 for an RSA key of at least 2048 bits, ES256, ES384 or ES512 for an
// EC key on P-256, P-384 or P-521. It is an error for any other key, so it is
// also the check that a key is supported at all, for the configuration and
// for ParsePrivateKeyPEM.
func defaultAlgorithm(pub crypto.PublicKey) (JWTAlgorithm, error) {
	switch pub := pub.(type) {
	case *rsa.PublicKey:
		if pub.N == nil || pub.N.BitLen() < minRSAKeyBits {
			bits := 0
			if pub.N != nil {
				bits = pub.N.BitLen()
			}
			return "", fmt.Errorf("RSA key has %d bits; RS* and PS* need at least %d bits (RFC 7518, section 3.3)", bits, minRSAKeyBits)
		}
		return JWTAlgRS256, nil
	case *ecdsa.PublicKey:
		for alg, spec := range algorithms {
			if spec.curve == pub.Curve {
				return alg, nil
			}
		}
		return "", fmt.Errorf("unsupported EC curve %s; want P-256, P-384 or P-521", pub.Curve.Params().Name)
	default:
		return "", fmt.Errorf("unsupported key type %T; want an RSA key or an EC key on P-256, P-384 or P-521", pub)
	}
}

// resolvedAlgorithm returns the algorithm that signs the assertion:
// c.Algorithm, or the default for c.Key's type when it is unset. It is an
// error when the algorithm does not fit the key, or the key's type has no
// default. It looks only at c.Key.Public(), never at the Signer's concrete
// type, so a signer that wraps a key held in a KMS or HSM works too.
func (c *JWTBearerConfig) resolvedAlgorithm() (JWTAlgorithm, error) {
	def, err := defaultAlgorithm(c.Key.Public())
	if err != nil {
		return "", fmt.Errorf("JWTBearerConfig: %w", err)
	}
	if c.Algorithm == "" {
		return def, nil
	}
	spec, ok := algorithms[c.Algorithm]
	if !ok {
		return "", fmt.Errorf("JWTBearerConfig: unsupported Algorithm %q", c.Algorithm)
	}
	if want := algorithms[def]; spec.keyType() != want.keyType() {
		return "", fmt.Errorf("JWTBearerConfig: Algorithm %s needs an %s key, but Key is an %s key",
			c.Algorithm, spec.keyType(), want.keyType())
	}
	if spec.scheme == schemeECDSA && c.Algorithm != def {
		return "", fmt.Errorf("JWTBearerConfig: Algorithm %s does not fit Key on curve %s; want %s",
			c.Algorithm, algorithms[def].curve.Params().Name, def)
	}
	return c.Algorithm, nil
}

// signAssertion returns a new assertion signed at now.
func (c *JWTBearerConfig) signAssertion(now time.Time) (string, error) {
	alg, err := c.resolvedAlgorithm()
	if err != nil {
		return "", err
	}
	header := map[string]any{"alg": string(alg), "typ": "JWT"}
	if c.KeyID != "" {
		header["kid"] = c.KeyID
	}
	assertion, err := signJWT(c.Key, alg, header, c.assertionClaims(now))
	if err != nil {
		return "", fmt.Errorf("JWT bearer assertion: %w", err)
	}
	return assertion, nil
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

	spec, ok := algorithms[alg]
	if !ok {
		return "", fmt.Errorf("unsupported JWT algorithm %q", alg)
	}
	hash := spec.hash
	h := hash.New()
	h.Write([]byte(signingInput))
	digest := h.Sum(nil)

	var sig []byte
	switch spec.scheme {
	case schemePKCS1v15:
		// A bare crypto.Hash as the SignerOpts selects PKCS#1 v1.5.
		sig, err = key.Sign(rand.Reader, digest, hash)
	case schemePSS:
		// The salt is as long as the hash (RFC 7518, section 3.5). The
		// explicit length, not rsa.PSSSaltLengthEqualsHash, keeps a signer
		// that does not know the sentinel working.
		sig, err = key.Sign(rand.Reader, digest, &rsa.PSSOptions{SaltLength: hash.Size(), Hash: hash})
	case schemeECDSA:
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
