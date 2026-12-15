package core

import "net/url"

// setResource adds the resource indicator (RFC 8707) to the token request's
// form, only when one is set.
func (c *JWTBearerConfig) setResource(form url.Values) {
	if c.Resource != "" {
		form.Set("resource", c.Resource)
	}
}
