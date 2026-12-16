package client

import (
	"context"
	"errors"

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
)

// NewWithJWTBearer constructs a Client authenticated as a service account
// through the OAuth 2.0 JWT bearer grant (RFC 7523) that cfg describes: the
// SDK signs an assertion with cfg's key, trades it for an access token, and
// signs a new assertion whenever the token expires. It fetches the first
// token, so a wrong token URL or a rejected assertion fails at construction.
//
// WithResource sets the resource indicator (RFC 8707) that is sent as the
// resource parameter on every token request, replacing cfg's Resource. cfg
// is copied deeply: it is never changed, and later changes to it have no
// effect. baseURL is treated as in NewWithAuthSource.
//
// Token requests use the HTTP client set in ctx with the oauth2.HTTPClient
// key, if any; else the WithHTTPClient client; else a default client. They
// get a copy that follows no redirects, with a 30 second Timeout if the
// client has none (see core.NewJWTBearerAuthSource).
//
// To send the ID token instead of the access token, or to chain the token
// into another flow, build the token source with core.JWTBearerConfig.
func NewWithJWTBearer(ctx context.Context, baseURL string, cfg *core.JWTBearerConfig, options ...Option) (*Client, error) {
	if cfg == nil {
		return nil, errors.New("JWT bearer config must not be nil")
	}
	root, settings, err := parseInputs(baseURL, options)
	if err != nil {
		return nil, err
	}
	// Only Resource changes here: core.NewJWTBearerAuthSource copies the
	// config deeply and validates it, the Resource included.
	copied := *cfg
	if settings.resource != "" {
		copied.Resource = settings.resource
	}
	as, err := core.NewJWTBearerAuthSource(withTokenHTTPClient(ctx, settings), &copied, core.TokenKindAccess)
	if err != nil {
		return nil, err
	}
	return newClient(ctx, root, as, settings)
}
