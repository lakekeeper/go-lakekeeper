package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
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

// reservedClaims are the claims the SDK sets itself; ExtraClaims must not
// use them, so a caller cannot break replay protection (jti), the audience
// or the assertion's validity period by accident.
var reservedClaims = []string{"aud", "exp", "iat", "iss", "jti", "sub"}

// lifetime returns the assertion's lifetime.
func (c *JWTBearerConfig) lifetime() time.Duration {
	if c.Lifetime == 0 {
		return defaultAssertionLifetime
	}
	return c.Lifetime
}

// validateClaims reports configuration errors in the claim inputs: a
// negative Lifetime, an extra claim named like a claim the SDK sets, and an
// extra claim value that cannot be encoded as JSON.
func (c *JWTBearerConfig) validateClaims() error {
	var errs []error
	if c.Lifetime < 0 {
		errs = append(errs, fmt.Errorf("JWTBearerConfig: Lifetime must not be negative, got %s", c.Lifetime))
	}
	var reserved []string
	for name, value := range c.ExtraClaims {
		if slices.Contains(reservedClaims, name) {
			reserved = append(reserved, name)
			continue
		}
		if _, err := json.Marshal(value); err != nil {
			errs = append(errs, fmt.Errorf("JWTBearerConfig: ExtraClaims %q: %w", name, err))
		}
	}
	if len(reserved) > 0 {
		slices.Sort(reserved)
		errs = append(errs, fmt.Errorf("JWTBearerConfig: ExtraClaims must not set %s, which the SDK sets itself",
			strings.Join(reserved, ", ")))
	}
	return errors.Join(errs...)
}

// assertionClaims returns the claims of an assertion signed at now: iss,
// sub, aud as a single string, a new UUIDv4 jti, iat and exp, then
// ExtraClaims. c.ExtraClaims is not changed.
func (c *JWTBearerConfig) assertionClaims(now time.Time) map[string]any {
	iat := now.Add(-assertionIssuedAtBackdate)
	claims := make(map[string]any, 6+len(c.ExtraClaims))
	for name, value := range c.ExtraClaims {
		claims[name] = value
	}
	// The standard claims go last: validateClaims rejects an extra claim
	// with their names, and this keeps them out of reach if it did not.
	claims["iss"] = c.Issuer
	claims["sub"] = c.Subject
	claims["aud"] = c.Audience
	claims["jti"] = uuid.NewString()
	claims["iat"] = iat.Unix()
	claims["exp"] = iat.Add(c.lifetime()).Unix()
	return claims
}
