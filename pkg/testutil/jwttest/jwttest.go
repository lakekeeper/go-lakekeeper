// Package jwttest builds unsigned JWTs and reads JWT claims for tests. It
// imports no package of
// this module, so the internal tests of pkg/core can use it; pkg/testutil
// imports pkg/client, which would be an import cycle there.
package jwttest

import (
	"encoding/base64"
	"encoding/json"
	"strings"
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

// Audience returns the aud claim of a JWT, without verifying it. RFC 7519
// allows a single audience as a string; Keycloak sends one that way.
func Audience(t *testing.T, token string) []string {
	t.Helper()
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("a JWT has three parts, got %d", len(parts))
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode JWT payload: %v", err)
	}
	var claims struct {
		Aud json.RawMessage `json:"aud"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatalf("unmarshal JWT claims: %v", err)
	}

	var aud []string
	if json.Unmarshal(claims.Aud, &aud) == nil {
		return aud
	}
	var one string
	if err := json.Unmarshal(claims.Aud, &one); err != nil {
		t.Fatalf("aud is a string or an array of strings: %v", err)
	}
	return []string{one}
}
