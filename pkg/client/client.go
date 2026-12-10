package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/apache/iceberg-go/catalog/rest"
	"github.com/hashicorp/go-cleanhttp"
	"github.com/hashicorp/go-retryablehttp"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/version"
)

// tokenFetchTimeout bounds each token fetch of NewWithClientCredentials
// when the WithHTTPClient client has no Timeout. It matches the default of
// core.NewClientCredentialsAuthSource. A variable so tests can shorten it.
var tokenFetchTimeout = 30 * time.Second

var defaultUserAgent = "go-lakekeeper/" + version.GetVersion().Version

// managementPathPrefix is the path the generated client prepends to every
// Management API operation.
const managementPathPrefix = "/management/v1"

// Client is the SDK entry point for the Lakekeeper Management API.
//
// Use the resource façades (Warehouses, Projects, Roles, Users, Server,
// Permissions, Cedar, TaskQueues): one method call per operation, with
// project scoping via WithProject and errors as *APIError. Lakekeeper+
// façades (Cedar, the Lakekeeper+ queues of TaskQueues) return
// *UnsupportedError when the server's Capabilities explain why it
// rejected the operation. Client also adds auth wiring (via
// core.AuthSource and a custom http.RoundTripper), optional retry
// behaviour, optional bootstrap on construction, and a CatalogV1 helper
// that delegates to apache/iceberg-go.
//
// The generated APIClient is embedded as the escape hatch: each generated
// service handle (ProjectAPI, WarehouseAPI, TagAPI, …) is reachable as a
// public field directly on Client, for operations without a façade or when
// you need extra request options or the raw *http.Response. Wrap its
// errors with WrapAPIError to get the façades' error type.
type Client struct {
	*managementv1.APIClient

	// Resource façades for one-call ergonomic access. Initialised in
	// NewWithAuthSource against the embedded APIClient's service handles.
	Warehouses *Warehouses
	Projects   *Projects
	Roles      *Roles
	Users      *Users
	Server     *Server

	// Permissions manages access and assignments per resource kind.
	Permissions *Permissions

	// Cedar manages Cedar policies (Lakekeeper+ with the Cedar
	// authorization backend).
	Cedar *Cedar

	// TaskQueues reads and sets task-queue configuration, for the
	// Lakekeeper and the Lakekeeper+ queues.
	TaskQueues *TaskQueues

	capabilities *capabilityCache

	baseURL    *url.URL
	authSource core.AuthSource

	// catalogTransport is the transport CatalogV1 hands to iceberg-go; nil
	// unless WithHTTPClient was given.
	catalogTransport http.RoundTripper
}

// New constructs a Client authenticated with a static OAuth bearer token.
func New(ctx context.Context, baseURL, token string, options ...Option) (*Client, error) {
	return NewWithAuthSource(ctx, baseURL, &core.AccessTokenAuthSource{Token: token}, options...)
}

// NewWithAuthSource constructs a Client that obtains its credentials from the
// given AuthSource. The AuthSource's Init is invoked once during construction.
//
// baseURL is the server root (https://host). A trailing /management/v1, with
// or without a trailing slash, is trimmed, so BaseURL returns the root.
//
// It builds no token requests, so a non-empty WithResource fails
// construction; use NewWithClientCredentials, or set the resource in the
// AuthSource's own token requests.
func NewWithAuthSource(ctx context.Context, baseURL string, as core.AuthSource, options ...Option) (*Client, error) {
	if as == nil {
		return nil, errors.New("auth source must not be nil")
	}
	root, settings, err := parseInputs(baseURL, options)
	if err != nil {
		return nil, err
	}
	if settings.resource != "" {
		return nil, errors.New("WithResource needs NewWithClientCredentials: " +
			"the auth source of this constructor sends no token requests")
	}
	return newClient(ctx, root, as, settings)
}

// NewWithClientCredentials constructs a Client authenticated via the OAuth
// 2.0 client-credentials flow that cfg describes, and fetches the first
// token, so a wrong token URL or wrong credentials fail at construction.
// The token is cached and refreshed before it expires.
//
// WithResource adds the resource parameter (RFC 8707) to every token
// request. cfg is copied deeply: it is never changed, and later changes to
// it have no effect. baseURL is treated as in NewWithAuthSource.
//
// Token requests use the HTTP client set in ctx with the oauth2.HTTPClient
// key, if any; else a copy of the WithHTTPClient client, with a 30 second
// Timeout if it has none; else a default client with a 30 second timeout.
func NewWithClientCredentials(ctx context.Context, baseURL string, cfg *clientcredentials.Config, options ...Option) (*Client, error) {
	if cfg == nil {
		return nil, errors.New("client credentials config must not be nil")
	}
	root, settings, err := parseInputs(baseURL, options)
	if err != nil {
		return nil, err
	}
	// Every token request reads the config, so share no slice or map with it.
	copied := *cfg
	copied.Scopes = slices.Clone(cfg.Scopes)
	copied.EndpointParams = make(url.Values, len(cfg.EndpointParams)+1)
	for k, v := range cfg.EndpointParams {
		copied.EndpointParams[k] = slices.Clone(v)
	}
	if settings.resource != "" {
		copied.EndpointParams.Set("resource", settings.resource)
	}
	as, err := core.NewClientCredentialsAuthSource(withTokenHTTPClient(ctx, settings), &copied, core.TokenKindAccess)
	if err != nil {
		return nil, err
	}
	return newClient(ctx, root, as, settings)
}

// withTokenHTTPClient returns ctx with the WithHTTPClient client under the
// oauth2.HTTPClient key, so token requests use it too. A client already in
// ctx wins. The copy keeps a timeout, so a hanging identity provider cannot
// block every request behind the token cache's lock.
func withTokenHTTPClient(ctx context.Context, s settings) context.Context {
	if s.httpClient == nil {
		return ctx
	}
	if _, ok := ctx.Value(oauth2.HTTPClient).(*http.Client); ok {
		return ctx
	}
	tokenClient := *s.httpClient
	if tokenClient.Timeout == 0 {
		tokenClient.Timeout = tokenFetchTimeout
	}
	return context.WithValue(ctx, oauth2.HTTPClient, &tokenClient)
}

// parseInputs parses baseURL and applies the options: the checks every
// constructor runs before it contacts anything.
func parseInputs(baseURL string, options []Option) (*url.URL, settings, error) {
	root, err := parseBaseURL(baseURL)
	if err != nil {
		return nil, settings{}, err
	}
	s := defaultSettings()
	for _, opt := range options {
		if opt == nil {
			continue
		}
		if err := opt(&s); err != nil {
			return nil, settings{}, err
		}
	}
	return root, s, nil
}

// parseBaseURL trims a trailing /management/v1 and slashes from baseURL and
// checks that it names a host.
func parseBaseURL(baseURL string) (*url.URL, error) {
	root := strings.TrimSuffix(strings.TrimRight(baseURL, "/"), managementPathPrefix)
	parsed, err := url.Parse(strings.TrimRight(root, "/"))
	if err != nil {
		return nil, fmt.Errorf("parse base url: %w", err)
	}
	if parsed.Host == "" {
		return nil, errors.New("base URL must include a host")
	}
	return parsed, nil
}

// newClient calls the auth source's Init, assembles the Client around it
// and runs the optional bootstrap.
func newClient(ctx context.Context, root *url.URL, as core.AuthSource, settings settings) (*Client, error) {
	if err := as.Init(ctx); err != nil {
		return nil, fmt.Errorf("init auth source: %w", err)
	}

	cfg := managementv1.NewConfiguration()
	cfg.UserAgent = defaultUserAgent
	if settings.userAgent != "" {
		cfg.UserAgent = settings.userAgent
	}
	cfg.Servers = managementv1.ServerConfigurations{{URL: root.String()}}
	cfg.HTTPClient = newHTTPClient(as, settings)

	api := managementv1.NewAPIClient(cfg)
	server := &Server{api: api.ServerAPI}
	caps := newCapabilityCache(server)
	lakekeeper := gate{caps: caps, req: lakekeeperRequirement}
	server.gate = lakekeeper
	c := &Client{
		APIClient:  api,
		Warehouses: &Warehouses{api: api.WarehouseAPI, gate: lakekeeper},
		Projects:   &Projects{api: api.ProjectAPI, gate: lakekeeper},
		Roles:      &Roles{api: api.RoleAPI, gate: lakekeeper},
		Users:      &Users{api: api.UserAPI, gate: lakekeeper},
		Server:     server,
		Permissions: &Permissions{
			Warehouses: &WarehousePermissions{api: api.PermissionsOpenfgaAPI, gate: lakekeeper},
			Roles:      &RolePermissions{api: api.PermissionsOpenfgaAPI, gate: lakekeeper},
			Projects:   &ProjectPermissions{api: api.PermissionsOpenfgaAPI, gate: lakekeeper},
			Server:     &ServerPermissions{api: api.PermissionsOpenfgaAPI, gate: lakekeeper},
		},
		Cedar:        &Cedar{api: api.PermissionsCedarAPI, gate: gate{caps: caps, req: cedarRequirement}},
		TaskQueues:   &TaskQueues{api: api.TasksAPI, caps: caps},
		capabilities: caps,
		baseURL:      root,
		authSource:   as,
	}
	if settings.httpClient != nil {
		c.catalogTransport = settings.httpClient.Transport
	}

	if settings.bootstrap {
		// runBootstrap's errors already start with "bootstrap: ".
		if err := c.runBootstrap(ctx, settings); err != nil {
			return nil, err
		}
	}

	return c, nil
}

// BaseURL returns a copy of the configured base URL.
func (c *Client) BaseURL() *url.URL {
	u := *c.baseURL
	return &u
}

// AuthSource returns the AuthSource used for authentication. Useful for
// callers who need to obtain a raw token (e.g., to drive the Iceberg catalog
// directly without going through CatalogV1).
func (c *Client) AuthSource() core.AuthSource {
	return c.authSource
}

// CatalogV1 returns an Iceberg REST catalog client scoped to a specific
// project + warehouse, using apache/iceberg-go for the protocol layer.
//
// If the Client was built with WithHTTPClient, the catalog uses the same
// base transport, so a private CA or proxy applies to it as well. Transport
// options in opts take precedence: rest.WithCustomTransport and
// rest.WithTransportFactory replace it, and rest.WithTLSConfig applies to a
// clone of it (or to a fresh transport if it is not an *http.Transport).
//
// The catalog authenticates with the Client's AuthSource, asking it for the
// header on every request, so it keeps working after a token expires. A
// rest.WithAuthManager in opts replaces it.
func (c *Client) CatalogV1(ctx context.Context, projectID, warehouse string, opts ...rest.Option) (*rest.Catalog, error) {
	if c.catalogTransport != nil {
		// A factory, prepended: a transport or factory in opts overrides it,
		// and a TLS config in opts reaches it instead of conflicting with a
		// fixed transport.
		opts = append([]rest.Option{rest.WithTransportFactory(c.catalogTransportFactory)}, opts...)
	}
	if c.authSource != nil {
		// Prepended, so a caller's own rest.WithAuthManager wins. The catalog
		// asks the auth source for its header on every request, so it keeps
		// working after the first token expires. Creating the catalog still
		// asks once: iceberg-go fetches /v1/config with the auth header.
		opts = append([]rest.Option{rest.WithAuthManager(catalogAuthManager{source: c.authSource})}, opts...)
	}
	opts = append(opts, rest.WithWarehouseLocation(fmt.Sprintf("%s/%s", projectID, warehouse)))

	catalogURL := *c.baseURL
	catalogURL.Path = strings.TrimRight(c.baseURL.Path, "/") + "/catalog"

	return rest.NewCatalog(ctx, "rest", catalogURL.String(), opts...)
}

// catalogTransportFactory is the rest.TransportFactory behind CatalogV1. It
// returns the supplied transport, which stays caller-owned, unless the
// catalog options set a TLS config.
func (c *Client) catalogTransportFactory(tlsConfig *tls.Config) (http.RoundTripper, func()) {
	if tlsConfig == nil {
		return c.catalogTransport, nil
	}
	t, ok := c.catalogTransport.(*http.Transport)
	if ok {
		t = t.Clone()
	} else {
		t = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	t.TLSClientConfig = tlsConfig
	return t, t.CloseIdleConnections
}

func (c *Client) runBootstrap(ctx context.Context, s settings) error {
	req := managementv1.NewBootstrapRequest(true)
	req.SetIsOperator(s.bootstrapAsOperator)
	if s.bootstrapUserType != nil {
		req.SetUserType(*s.bootstrapUserType)
	}
	return c.Server.BootstrapIfNeeded(ctx, req)
}

// newHTTPClient builds the client the generated APIClient sends through:
// the supplied client (or a pooled default) with its transport wrapped in
// core.AuthRoundTripper, under the retry layer unless retries are disabled.
func newHTTPClient(as core.AuthSource, s settings) *http.Client {
	base := &http.Client{Transport: cleanhttp.DefaultPooledTransport()}
	if s.httpClient != nil {
		copied := *s.httpClient
		base = &copied
	}
	base.Transport = &core.AuthRoundTripper{
		Base:       base.Transport,
		AuthSource: as,
	}
	if s.disableRetries {
		return base
	}

	retry := retryablehttp.NewClient()
	retry.HTTPClient = base
	retry.Logger = nil
	if s.retryMax > 0 {
		retry.RetryMax = s.retryMax
	}
	if s.retryWaitMin > 0 {
		retry.RetryWaitMin = s.retryWaitMin
	}
	if s.retryWaitMax > 0 {
		retry.RetryWaitMax = s.retryWaitMax
	}
	retry.CheckRetry = defaultCheckRetry
	if s.checkRetry != nil {
		retry.CheckRetry = s.checkRetry
	}
	if s.backoff != nil {
		retry.Backoff = s.backoff
	}
	// Hand the last response back once retries run out. retryablehttp's
	// default closes it and returns a bare "giving up after N attempt(s)"
	// error, so a 429 or 5xx would never reach WrapAPIError as an APIError.
	retry.ErrorHandler = retryablehttp.PassthroughErrorHandler
	if s.errorHandler != nil {
		retry.ErrorHandler = s.errorHandler
	}

	return retry.StandardClient()
}

// catalogAuthManager lets the Iceberg REST catalog ask the client's auth
// source for its header on every request.
// AuthHeaderWithContext passes the request's ctx on, so a catalog request
// stops waiting for a token when its ctx is done.
type catalogAuthManager struct {
	source core.AuthSource
}

var _ rest.ContextAuthManager = catalogAuthManager{}

func (m catalogAuthManager) AuthHeader() (string, string, error) {
	return m.source.Header(context.Background())
}

func (m catalogAuthManager) AuthHeaderWithContext(ctx context.Context) (string, string, error) {
	return m.source.Header(ctx)
}

// defaultCheckRetry is retryablehttp.DefaultRetryPolicy, except for requests
// that failed in the auth source: it retries those only when the failure is
// transient (see core.AuthSourceError.Transient).
func defaultCheckRetry(ctx context.Context, resp *http.Response, err error) (bool, error) {
	var authErr *core.AuthSourceError
	if errors.As(err, &authErr) && !authErr.Transient() {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		return false, nil
	}
	return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
}
