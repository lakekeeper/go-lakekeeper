package core

import (
	"fmt"
	"net/url"
	"strings"
)

// ValidateResource returns an error unless resource is an absolute URI
// without a fragment or user information, with something after the scheme
// and, for http and https, with a host: what RFC 8707, section 2 allows for
// a resource indicator. The error never shows a password.
func ValidateResource(resource string) error {
	invalid := func(shown string) error {
		return fmt.Errorf("resource %q must be an absolute URI without a fragment or user information, "+
			"with a host for http and https (RFC 8707)", shown)
	}
	u, err := url.Parse(resource)
	if err != nil {
		// url.Parse's error quotes the input, which may hold a password, so
		// it is not wrapped.
		return invalid("<unparsable>")
	}
	if u.User != nil {
		return invalid(u.Redacted())
	}
	if !u.IsAbs() {
		return invalid(resource)
	}
	// A "#" can only start a fragment; url.Parse drops an empty one.
	if strings.Contains(resource, "#") {
		return invalid(resource)
	}
	// IsAbs only needs a scheme, so "urn:" and "x:" would pass.
	if u.Opaque == "" && u.Host == "" && u.Path == "" && u.RawQuery == "" {
		return invalid(resource)
	}
	// url.Parse lowercases the scheme. Hostname drops the port, so
	// "https://:8443" has no host either.
	if (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() == "" {
		return invalid(resource)
	}
	return nil
}
