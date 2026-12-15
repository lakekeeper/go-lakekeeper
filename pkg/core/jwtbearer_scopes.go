package core

import (
	"net/url"
	"strings"
)

// setScopes adds the requested scopes to the token request's form: the scope
// parameter, space-joined, only when there are scopes. The SDK never puts
// scopes into an assertion claim; ExtraClaims can add a scope claim for an
// identity provider that compares it with the requested scopes.
func (c *JWTBearerConfig) setScopes(form url.Values) {
	if len(c.Scopes) > 0 {
		form.Set("scope", strings.Join(c.Scopes, " "))
	}
}
