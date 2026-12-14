package commands

import (
	"context"
	"errors"
	"fmt"
	"io"

	log "github.com/sirupsen/logrus"
	"golang.org/x/oauth2/clientcredentials"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/common"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
)

// Auth modes accepted by --auth-mode / LAKEKEEPER_AUTH_MODE.
const (
	authModeOAuth2 = "oauth2"
	authModeToken  = "token"
	authModeK8s    = "k8s"
)

// clientOptions captures the global flags that control how lkctl talks to the
// Lakekeeper server. Populated by the persistent flags on the root command.
type clientOptions struct {
	baseURL      string
	authMode     string
	tokenURL     string
	clientID     string
	clientSecret string
	scope        []string
	resource     string
	accessToken  string
	k8sTokenPath string
	bootstrap    bool
	debug        bool
}

// runState is the state of one lkctl run, apart from its flags: the client
// newClient built, which the supported-version check reads after the
// command. checkSupportedVersionsAfter puts one in the context of each run.
type runState struct {
	client *client.Client
}

type runStateKey struct{}

// withRunState returns ctx carrying r.
func withRunState(ctx context.Context, r *runState) context.Context {
	return context.WithValue(ctx, runStateKey{}, r)
}

// recordClient records c in the run state ctx carries, if any.
func recordClient(ctx context.Context, c *client.Client) {
	if r, ok := ctx.Value(runStateKey{}).(*runState); ok {
		r.client = c
	}
}

// checkSupportedVersions warns on w when the server is outside the versions
// this lkctl supports. NewCommand runs it once per run, after the command.
// It reads only the capabilities of a server info the command fetched
// anyway, so it adds no request, and it never fails the command.
func (r *runState) checkSupportedVersions(w io.Writer) {
	if r.client == nil {
		return
	}
	caps, ok := r.client.CachedCapabilities()
	if !ok || caps.InSupportedVersions() {
		return
	}
	fmt.Fprintf(w, "Warning: server is %s; this %s supports %s\n",
		caps, cliName, caps.SupportedVersions())
}

// validate returns an error if any of the required connection fields are
// missing. Required fields depend on the selected auth mode.
func (o *clientOptions) validate() error {
	if o.baseURL == "" {
		return errors.New("base url is required")
	}
	switch o.authMode {
	case authModeOAuth2:
		switch {
		case o.tokenURL == "":
			return errors.New("token url is required")
		case o.clientID == "":
			return errors.New("client id is required")
		case o.clientSecret == "":
			return errors.New("client secret is required")
		case len(o.scope) == 0:
			return errors.New("scope is required")
		}
	case authModeToken:
		if o.accessToken == "" {
			return errors.New("access token is required")
		}
	case authModeK8s:
		// k8sTokenPath always carries a value here: the cobra flag
		// defaults to core.DefaultK8sServiceAccountTokenPath. The
		// AuthSource's Init reads the file when the client is constructed.
	default:
		return fmt.Errorf("unknown auth mode %q", o.authMode)
	}
	return nil
}

// newClient validates opts, constructs an authenticated *client.Client for
// the selected auth mode, and records it in the run state. If the bootstrap
// flag is set, it bootstraps the server.
func newClient(ctx context.Context, opts *clientOptions) (*client.Client, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}

	c, err := buildClient(ctx, opts)
	if err != nil {
		return nil, err
	}
	recordClient(ctx, c)
	if opts.bootstrap {
		// Bootstrapping after construction rather than with
		// client.WithInitialBootstrap keeps the client, so the
		// supported-version check sees the server info even when
		// bootstrapping fails.
		req := managementv1.NewBootstrapRequest(true)
		req.SetIsOperator(true)
		req.SetUserType(managementv1.USERTYPE_APPLICATION)
		if err := c.Server.BootstrapIfNeeded(ctx, req); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// buildClient constructs the client for the selected auth mode. Only oauth2
// sends token requests, so only oauth2 uses the resource indicator; the
// other modes ignore it with a warning, since a LAKEKEEPER_RESOURCE left in
// the environment would otherwise look like it had an effect.
func buildClient(ctx context.Context, opts *clientOptions) (*client.Client, error) {
	if opts.authMode == authModeOAuth2 {
		// Fetches the first token, so a wrong token URL or wrong credentials
		// fail before any command runs.
		return client.NewWithClientCredentials(ctx, opts.baseURL, &clientcredentials.Config{
			ClientID:     opts.clientID,
			ClientSecret: opts.clientSecret,
			TokenURL:     opts.tokenURL,
			Scopes:       opts.scope,
		}, client.WithResource(opts.resource))
	}
	if opts.resource != "" {
		log.Warnf("--resource (%s) applies only to --auth-mode=%s; ignored with --auth-mode=%s",
			common.EnvResource, authModeOAuth2, opts.authMode)
	}
	authSource, err := buildAuthSource(opts)
	if err != nil {
		return nil, err
	}
	return client.NewWithAuthSource(ctx, opts.baseURL, authSource)
}

// buildAuthSource returns the AuthSource for the auth modes that send no
// token requests.
func buildAuthSource(opts *clientOptions) (core.AuthSource, error) {
	switch opts.authMode {
	case authModeToken:
		return &core.AccessTokenAuthSource{Token: opts.accessToken}, nil
	case authModeK8s:
		return &core.K8sServiceAccountAuthSource{ServiceAccountTokenPath: &opts.k8sTokenPath}, nil
	default:
		return nil, fmt.Errorf("unknown auth mode %q", opts.authMode)
	}
}
