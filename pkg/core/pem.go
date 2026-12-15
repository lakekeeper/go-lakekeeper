package core

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
)

// ParsePrivateKeyPEM parses the first PEM block of pemData as a private key
// and returns it as a crypto.Signer, for JWTBearerConfig.Key. It accepts an
// RSA key in PKCS#1 form ("RSA PRIVATE KEY") or PKCS#8 form ("PRIVATE KEY").
// Encrypted PEM blocks are not supported.
func ParsePrivateKeyPEM(pemData []byte) (crypto.Signer, error) {
	block, _ := pem.Decode(pemData)
	if block == nil {
		return nil, errors.New("ParsePrivateKeyPEM: no PEM block found")
	}
	var (
		key any
		err error
	)
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	default:
		return nil, fmt.Errorf("ParsePrivateKeyPEM: unsupported PEM block type %q; "+
			"want RSA PRIVATE KEY or PRIVATE KEY", block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("ParsePrivateKeyPEM: parse %s: %w", block.Type, err)
	}
	signer, err := checkSigner(key)
	if err != nil {
		return nil, fmt.Errorf("ParsePrivateKeyPEM: %w", err)
	}
	return signer, nil
}

// checkSigner returns key as a crypto.Signer if it is a private key of a
// supported type, or an error.
func checkSigner(key any) (crypto.Signer, error) {
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("unsupported key type %T", key)
	}
	if _, ok := signer.Public().(*rsa.PublicKey); !ok {
		return nil, fmt.Errorf("unsupported key type %T; want an RSA key", key)
	}
	return signer, nil
}
