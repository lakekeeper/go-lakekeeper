package core

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
			signer, err := ParsePrivateKeyPEM(pem.EncodeToMemory(block))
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
			_, err := ParsePrivateKeyPEM([]byte(text))
			require.Error(t, err)
		})
	}
}
