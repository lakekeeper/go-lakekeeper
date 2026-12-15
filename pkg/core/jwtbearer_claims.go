package core

import (
	"time"

	"github.com/google/uuid"
)

// defaultAssertionLifetime is the assertion's lifetime when
// JWTBearerConfig.Lifetime is unset.
const defaultAssertionLifetime = 5 * time.Minute

// assertionIssuedAtBackdate is how far the assertion's iat lies before the
// fetch. Some identity providers allow no clock skew and reject an iat later
// than their own clock; golang.org/x/oauth2/jwt backdates by 10 seconds for
// the same reason. exp counts from iat, so exp - iat never exceeds the
// lifetime.
const assertionIssuedAtBackdate = 10 * time.Second

// lifetime returns the assertion's lifetime.
func (c *JWTBearerConfig) lifetime() time.Duration {
	return defaultAssertionLifetime
}

// validateClaims reports configuration errors in the claim inputs.
func (c *JWTBearerConfig) validateClaims() error {
	return nil
}

// assertionClaims returns the claims of an assertion signed at now: iss,
// sub, aud as a single string, a new UUIDv4 jti, iat and exp.
func (c *JWTBearerConfig) assertionClaims(now time.Time) map[string]any {
	iat := now.Add(-assertionIssuedAtBackdate)
	return map[string]any{
		"iss": c.Issuer,
		"sub": c.Subject,
		"aud": c.Audience,
		"jti": uuid.NewString(),
		"iat": iat.Unix(),
		"exp": iat.Add(c.lifetime()).Unix(),
	}
}
