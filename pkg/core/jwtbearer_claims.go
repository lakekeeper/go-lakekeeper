package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// defaultAssertionLifetime is the assertion's lifetime when
// JWTBearerConfig.Lifetime is unset. Every assertion is sent once, right
// after it is signed, so a short lifetime costs nothing and stays below the
// maximum of identity providers that bound exp against their own clock.
const defaultAssertionLifetime = 2 * time.Minute

// assertionIssuedAtBackdate is how far the assertion's iat lies before the
// fetch. Some identity providers allow no clock skew and reject an iat later
// than their own clock; golang.org/x/oauth2/jwt backdates by 10 seconds for
// the same reason. exp counts from iat, so exp - iat never exceeds the
// lifetime, and a lifetime must be longer than the backdate.
const assertionIssuedAtBackdate = 10 * time.Second

// maxAssertionLifetime bounds JWTBearerConfig.Lifetime. Identity providers
// may reject an exp far in the future (RFC 7523, section 3); Google, for one,
// accepts at most an hour after iat. A leaked assertion can be replayed until
// it expires.
const maxAssertionLifetime = time.Hour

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
// Lifetime that is set but not longer than the iat backdate or over the
// maximum, and an extra claim named like a claim the SDK sets.
func (c *JWTBearerConfig) validateClaims() error {
	var errs []error
	if c.Lifetime != 0 && (c.Lifetime <= assertionIssuedAtBackdate || c.Lifetime > maxAssertionLifetime) {
		errs = append(errs, fmt.Errorf("JWTBearerConfig: Lifetime must be more than %s and at most %s, got %s; "+
			"iat lies %s back, so a shorter assertion has expired when it is sent",
			assertionIssuedAtBackdate, maxAssertionLifetime, c.Lifetime, assertionIssuedAtBackdate))
	}
	var reserved []string
	for name := range c.ExtraClaims {
		if slices.Contains(reservedClaims, name) {
			reserved = append(reserved, name)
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
