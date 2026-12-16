package core

import (
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ParsePrivateKeyPEM parses the first private key in pemData and returns it
// as a crypto.Signer, for JWTBearerConfig.Key. It skips the PEM blocks before
// it that hold no private key, such as a certificate, a public key or EC
// parameters, and the text around them. It accepts an
// RSA key in PKCS#1 form ("RSA PRIVATE KEY"), an EC key in SEC 1 form ("EC
// PRIVATE KEY") and an RSA or EC key in PKCS#8 form ("PRIVATE KEY"). An RSA
// key needs at least 2048 bits, and an EC key must be on P-256, P-384 or
// P-521. Other key types, such as Ed25519, and encrypted PEM blocks are not
// supported.
func ParsePrivateKeyPEM(pemData []byte) (crypto.Signer, error) {
	block, err := firstPrivateKeyBlock(pemData)
	if err != nil {
		return nil, fmt.Errorf("ParsePrivateKeyPEM: %w", err)
	}
	if strings.Contains(block.Headers["Proc-Type"], "ENCRYPTED") {
		return nil, errors.New("ParsePrivateKeyPEM: encrypted PEM is not supported; decrypt the key first")
	}
	var key any
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(block.Bytes)
	case "PRIVATE KEY":
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	default:
		return nil, fmt.Errorf("ParsePrivateKeyPEM: unsupported PEM block type %q; "+
			"want RSA PRIVATE KEY, EC PRIVATE KEY or PRIVATE KEY", block.Type)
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

// firstPrivateKeyBlock returns the first PEM block in pemData whose type
// names a private key ("... PRIVATE KEY"), an encrypted one included, so that
// ParsePrivateKeyPEM can say why it cannot use it.
func firstPrivateKeyBlock(pemData []byte) (*pem.Block, error) {
	var skipped []string
	for rest := pemData; ; {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		switch {
		case block == nil && len(skipped) == 0:
			return nil, errors.New("no PEM block found")
		case block == nil:
			return nil, fmt.Errorf("no private key among the PEM blocks %s", strings.Join(skipped, ", "))
		case strings.HasSuffix(block.Type, "PRIVATE KEY"):
			return block, nil
		default:
			skipped = append(skipped, strconv.Quote(block.Type))
		}
	}
}

// checkSigner returns key as a crypto.Signer if it is a private key of a
// supported type, or an error: an RSA key of at least 2048 bits, or an EC key
// on P-256, P-384 or P-521.
func checkSigner(key any) (crypto.Signer, error) {
	signer, ok := key.(crypto.Signer)
	if !ok {
		return nil, fmt.Errorf("unsupported key type %T", key)
	}
	if _, err := defaultAlgorithm(signer.Public()); err != nil {
		return nil, err
	}
	return signer, nil
}
