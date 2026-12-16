package core_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
)

// ParsePrivateKeyPEM loads an RSA key in PKCS#1 and in PKCS#8 form as a
// signer for the same key, and rejects text that holds no key.
func TestParsePrivateKeyPEM_RSA(t *testing.T) {
	t.Parallel()
	key := newRSAKey(t)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	for name, block := range map[string]*pem.Block{
		"PKCS#1": {Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)},
		"PKCS#8": {Type: "PRIVATE KEY", Bytes: pkcs8},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			signer, err := core.ParsePrivateKeyPEM(pem.EncodeToMemory(block))
			require.NoError(t, err)
			pub, ok := signer.Public().(*rsa.PublicKey)
			require.True(t, ok, "an RSA key gives an RSA signer, got %T", signer.Public())
			assert.True(t, key.PublicKey.Equal(pub))
		})
	}

	for name, text := range map[string]string{
		"empty":            "",
		"no PEM block":     "not a key",
		"public key block": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte{1, 2, 3}})),
		"corrupt PKCS#1":   string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: []byte{1, 2, 3}})),
		"corrupt PKCS#8":   string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte{1, 2, 3}})),
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			t.Parallel()
			_, err := core.ParsePrivateKeyPEM([]byte(text))
			require.Error(t, err)
		})
	}
}

// ParsePrivateKeyPEM loads EC keys on P-256, P-384 and P-521 in SEC 1 and in
// PKCS#8 form as a signer for the same key.
func TestParsePrivateKeyPEM_EC(t *testing.T) {
	t.Parallel()
	for _, curve := range []elliptic.Curve{elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		key := newECKey(t, curve)
		sec1, err := x509.MarshalECPrivateKey(key)
		require.NoError(t, err)
		pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
		require.NoError(t, err)

		for name, block := range map[string]*pem.Block{
			"SEC 1":  {Type: "EC PRIVATE KEY", Bytes: sec1},
			"PKCS#8": {Type: "PRIVATE KEY", Bytes: pkcs8},
		} {
			t.Run(curve.Params().Name+" "+name, func(t *testing.T) {
				t.Parallel()
				signer, err := core.ParsePrivateKeyPEM(pem.EncodeToMemory(block))
				require.NoError(t, err)
				pub, ok := signer.Public().(*ecdsa.PublicKey)
				require.True(t, ok, "an EC key gives an EC signer, got %T", signer.Public())
				assert.True(t, key.PublicKey.Equal(pub))
			})
		}
	}
}

// ParsePrivateKeyPEM rejects a key it cannot sign with, and says why.
func TestParsePrivateKeyPEM_RejectsUnsupportedKeys(t *testing.T) {
	t.Parallel()
	_, edKey, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	edPKCS8, err := x509.MarshalPKCS8PrivateKey(edKey)
	require.NoError(t, err)

	p224 := newECKey(t, elliptic.P224())
	p224SEC1, err := x509.MarshalECPrivateKey(p224)
	require.NoError(t, err)
	p224PKCS8, err := x509.MarshalPKCS8PrivateKey(p224)
	require.NoError(t, err)

	rsa1024, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	rsa1024PKCS8, err := x509.MarshalPKCS8PrivateKey(rsa1024)
	require.NoError(t, err)

	for _, tc := range []struct {
		name    string
		block   *pem.Block
		wantErr string
	}{
		{"Ed25519 PKCS#8", &pem.Block{Type: "PRIVATE KEY", Bytes: edPKCS8}, "ed25519"},
		{"EC on P-224 SEC 1", &pem.Block{Type: "EC PRIVATE KEY", Bytes: p224SEC1}, "P-224"},
		{"EC on P-224 PKCS#8", &pem.Block{Type: "PRIVATE KEY", Bytes: p224PKCS8}, "P-224"},
		{"RSA with 1024 bits PKCS#1", &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsa1024)}, "at least 2048 bits"},
		{"RSA with 1024 bits PKCS#8", &pem.Block{Type: "PRIVATE KEY", Bytes: rsa1024PKCS8}, "at least 2048 bits"},
		{"corrupt SEC 1", &pem.Block{Type: "EC PRIVATE KEY", Bytes: []byte{1, 2, 3}}, "EC PRIVATE KEY"},
		{"encrypted PKCS#8", &pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte{1, 2, 3}}, "ENCRYPTED PRIVATE KEY"},
		{"legacy encrypted PEM", &pem.Block{
			Type:    "RSA PRIVATE KEY",
			Headers: map[string]string{"Proc-Type": "4,ENCRYPTED", "DEK-Info": "AES-128-CBC,00"},
			Bytes:   []byte{1, 2, 3},
		}, "encrypted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := core.ParsePrivateKeyPEM(pem.EncodeToMemory(tc.block))
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// ParsePrivateKeyPEM reads the first private key in the text and skips the
// blocks before it that hold none, such as the certificate of a combined
// certificate and key file, or the EC PARAMETERS block that
// `openssl ecparam -genkey` writes before the key.
func TestParsePrivateKeyPEM_SkipsBlocksThatHoldNoKey(t *testing.T) {
	t.Parallel()
	rsaKey := newRSAKey(t)
	ecKey := newECKey(t, elliptic.P256())
	sec1, err := x509.MarshalECPrivateKey(ecKey)
	require.NoError(t, err)
	block := func(typ string, b []byte) string { return string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: b})) }
	rsaBlock := block("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(rsaKey))

	for _, tc := range []struct {
		name string
		text string
		want crypto.PublicKey
	}{
		{"a certificate before an RSA key", block("CERTIFICATE", []byte{1, 2, 3}) + rsaBlock, &rsaKey.PublicKey},
		{"EC parameters before an EC key", block("EC PARAMETERS", []byte{1, 2, 3}) + block("EC PRIVATE KEY", sec1), &ecKey.PublicKey},
		{"text and a public key before an RSA key", "subject=CN=sa\n" + block("PUBLIC KEY", []byte{1, 2, 3}) + rsaBlock, &rsaKey.PublicKey},
		{"the first of two keys", rsaBlock + block("EC PRIVATE KEY", sec1), &rsaKey.PublicKey},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			signer, err := core.ParsePrivateKeyPEM([]byte(tc.text))
			require.NoError(t, err)
			assert.True(t, signer.Public().(interface{ Equal(crypto.PublicKey) bool }).Equal(tc.want))
		})
	}

	for _, tc := range []struct {
		name    string
		text    string
		wantErr string
	}{
		{"only a certificate", block("CERTIFICATE", []byte{1, 2, 3}), "no private key"},
		{"a certificate before an encrypted key", block("CERTIFICATE", []byte{1, 2, 3}) + block("ENCRYPTED PRIVATE KEY", []byte{1, 2, 3}), "ENCRYPTED PRIVATE KEY"},
	} {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := core.ParsePrivateKeyPEM([]byte(tc.text))
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}
