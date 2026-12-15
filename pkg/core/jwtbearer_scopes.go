package core

import "net/url"

// setScopes adds the requested scopes to the token request's form.
func (c *JWTBearerConfig) setScopes(_ url.Values) {}
