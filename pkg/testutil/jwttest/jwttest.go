// Package jwttest builds unsigned JWTs for tests. It imports no package of
// this module, so the internal tests of pkg/core can use it; pkg/testutil
// imports pkg/client, which would be an import cycle there.
package jwttest

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

// Unsigned builds an unsigned JWT with the given claims. The SDK reads claims
// without verifying the signature, so the signature part is a placeholder.
func Unsigned(t *testing.T, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal JWT claims: %v", err)
	}
	enc := base64.RawURLEncoding
	return enc.EncodeToString([]byte(`{"alg":"none"}`)) + "." + enc.EncodeToString(payload) + ".sig"
}
