package client

import (
	"context"
	"errors"
	"slices"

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
// key, if any; else the WithHTTPClient client; else a default client. One
// without a Timeout gets a 30 second Timeout on a copy (see
// core.NewJWTBearerAuthSource).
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
	copied := cloneJWTBearerConfig(cfg)
	if settings.resource != "" {
		copied.Resource = settings.resource
	} else if copied.Resource != "" {
		// WithResource validates its value; do the same for the config's, so
		// that both fail alike.
		if err := validateResource(copied.Resource); err != nil {
			return nil, err
		}
	}
	as, err := core.NewJWTBearerAuthSource(withTokenHTTPClient(ctx, settings), copied, core.TokenKindAccess)
	if err != nil {
		return nil, err
	}
	return newClient(ctx, root, as, settings)
}

// cloneJWTBearerConfig copies cfg deeply, so that no slice or map is shared
// with it. The key is a signer and stays shared.
func cloneJWTBearerConfig(cfg *core.JWTBearerConfig) *core.JWTBearerConfig {
	copied := *cfg
	copied.Scopes = slices.Clone(cfg.Scopes)
	if cfg.ExtraClaims != nil {
		copied.ExtraClaims = cloneClaims(cfg.ExtraClaims)
	}
	return &copied
}

// cloneClaims copies a claims map, and the maps and slices it holds, which
// is what a JSON claim value can be.
func cloneClaims(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneClaimValue(v)
	}
	return out
}

func cloneClaimValue(v any) any {
	switch v := v.(type) {
	case map[string]any:
		return cloneClaims(v)
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = cloneClaimValue(e)
		}
		return out
	case []string:
		return slices.Clone(v)
	default:
		return v
	}
}
