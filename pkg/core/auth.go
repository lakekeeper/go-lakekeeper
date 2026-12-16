package core

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
	"golang.org/x/sync/singleflight"
)

// DefaultK8sServiceAccountTokenPath is the standard projected-volume mount
// for a pod's service-account token. Used both as the SDK fallback when
// K8sServiceAccountAuthSource.ServiceAccountTokenPath is nil and as the
// lkctl --k8s-token-path default.
const DefaultK8sServiceAccountTokenPath = "/var/run/secrets/kubernetes.io/serviceaccount/token"

// TokenKind selects which token of a token response an auth source sends.
type TokenKind int

const (
	// TokenKindAccess sends the access_token of the token response. It is
	// the default.
	TokenKindAccess TokenKind = iota
	// TokenKindID sends the id_token of the token response.
	TokenKindID
)

type (
	// AuthSource authenticates the client's requests: the Management API
	// and the catalogs from Client.CatalogV1 ask it for a header on every
	// request.
	AuthSource interface {
		// Init is called once, when the client is created. It should check
		// the configuration without starting an interactive login.
		Init(context.Context) error

		// Header returns an authentication header. When no error is returned, the
		// key and value should never be empty.
		Header(context.Context) (key, value string, err error)

		// GetToken returns the token that Header sends, without the scheme.
		GetToken(context.Context) (string, error)
	}

	// TokenSourceAuthSource wraps any `golang.org/x/oauth2.TokenSource`: the
	// OAuth 2.0 client-credentials flow (typically via
	// `(*clientcredentials.Config).TokenSource(ctx)`) or any other flow that
	// yields an `oauth2.TokenSource`. New login flows plug in here. The wrapper
	// delegates caching and refresh-before-expiry to the underlying
	// TokenSource; for the standard sources that is `oauth2.ReuseTokenSource`,
	// which is goroutine-safe and refreshes ~10 seconds before stated expiry
	// without any custom timer.
	//
	// When the token source must fetch, Header and GetToken wait only until
	// their ctx is done. The fetch keeps running, shared by concurrent
	// callers; with a caching token source such as oauth2.ReuseTokenSource
	// (which this package's constructors use), its result serves later callers.
	// Bound the fetch itself with an HTTP client timeout;
	// NewClientCredentialsAuthSource sets one by default.
	//
	// Use a TokenSourceAuthSource by pointer; do not copy it after first use.
	//
	// A token source keeps the context it was built with, such as the ctx of
	// (*clientcredentials.Config).TokenSource(ctx), for every later fetch.
	// Build it with a context that outlives the client: once that context is
	// cancelled or past its deadline, every request fails. To keep only the
	// context's values, pass context.WithoutCancel(ctx), as
	// NewClientCredentialsAuthSource does.
	TokenSourceAuthSource struct {
		TokenSource oauth2.TokenSource

		// TokenKind selects which token from the token response is sent:
		// TokenKindAccess (the default) or TokenKindID.
		//
		// TokenKindID suits flows that run a full grant on every fetch, such as
		// client credentials or JWT bearer, against identity providers that
		// issue the token Lakekeeper should accept as an ID token. A refresh
		// response may omit id_token (OpenID Connect Core 1.0, section 12.2);
		// the auth source then returns an error rather than sending the access
		// token. Token exchange (RFC 8693) returns the issued token in
		// access_token even when it is an ID token, so it uses TokenKindAccess.
		//
		// Token caching follows the token source's Expiry, which comes from
		// the access token. Cache with ReuseIDTokenSource instead, so the
		// token source refreshes before the ID token expires. An ID token
		// that expires within 5 seconds is an error, never sent: it could
		// expire while the request is in flight.
		TokenKind TokenKind

		// fetch shares one in-flight Token call among callers, so a caller
		// that stops waiting leaves nothing queued behind it.
		fetch singleflight.Group
	}

	// OAuthClientCredentialsAuthSource is the former name of
	// TokenSourceAuthSource.
	//
	// Deprecated: use TokenSourceAuthSource.
	OAuthClientCredentialsAuthSource = TokenSourceAuthSource

	// AccessTokenAuthSource is an AuthSource that uses a static access token.
	// The token is added to the Authorization header using the Bearer scheme.
	// There is no expiry handling — if the token expires, requests start
	// returning 401. Use `TokenSourceAuthSource` for long-running
	// processes.
	AccessTokenAuthSource struct {
		Token string
	}

	// K8sServiceAccountAuthSource is an AuthSource that loads the projected
	// Kubernetes service-account token from a file path at request time.
	//
	// The token is **re-read on every request** (file reads against tmpfs are
	// ~1µs and atomic by virtue of the kubelet's rename-on-rotate write
	// pattern), so a long-running pod will pick up the kubelet's hourly
	// rotations without restart. `Init` validates that the path is readable at
	// construction so misconfigurations surface eagerly.
	K8sServiceAccountAuthSource struct {
		// ServiceAccountTokenPath is the path to the service account token
		// file. Defaults to DefaultK8sServiceAccountTokenPath when nil.
		ServiceAccountTokenPath *string
	}
)

// check the implementations
var (
	_ AuthSource = (*TokenSourceAuthSource)(nil)
	_ AuthSource = (*AccessTokenAuthSource)(nil)
	_ AuthSource = (*K8sServiceAccountAuthSource)(nil)
)

// Init only checks that a TokenSource is set. It does not fetch a token: for
// an interactive source (a browser login, say) that would start the login
// just by creating a client. The first request fetches the first token.
// Constructors that want configuration errors at construction, such as
// client.NewWithClientCredentials, fetch the first token themselves.
func (as *TokenSourceAuthSource) Init(_ context.Context) error {
	if as.TokenSource == nil {
		return errors.New("TokenSourceAuthSource: TokenSource is nil")
	}
	return nil
}

// NewClientCredentialsAuthSource returns a TokenSourceAuthSource for the
// OAuth 2.0 client-credentials flow that sends the token kind selects, and
// fetches its first token, so a wrong token URL, wrong credentials or a
// response without the selected token fail here rather than on the first
// request. The token source caches the token and fetches a new one before
// it expires; with TokenKindID, also before the ID token expires, as
// ReuseIDTokenSource does. TokenKindID needs the openid scope in cfg.Scopes.
// A token response without expires_in expires at the access token's exp
// claim if the access token is a JWT, or else 5 minutes after the fetch.
//
// ctx bounds the first fetch only. Later fetches use ctx's values, such as
// an HTTP client set with the oauth2.HTTPClient key, but not its deadline or
// cancellation, so the auth source keeps working after ctx ends.
//
// Every fetch, the first included, has a timeout, so a token endpoint that
// never answers fails the fetch rather than blocking every request behind
// the token cache's lock. To use another transport or timeout, set an
// *http.Client with the oauth2.HTTPClient key in ctx. Fetches use a copy of
// it, with a 30 second Timeout if it has none. Without a client in ctx,
// fetches use http.DefaultTransport and the 30 second timeout.
//
// Token requests follow no redirects, whatever the client's CheckRedirect
// says: on a 307 or 308, Go would send the client secret again to the new
// location, on any host. A redirect fails the fetch with its status.
func NewClientCredentialsAuthSource(ctx context.Context, cfg *clientcredentials.Config, kind TokenKind) (*TokenSourceAuthSource, error) {
	ctx = withTokenFetchClient(ctx)
	fetch := tokenFetch{ctx: context.WithoutCancel(ctx), fetch: cfg.Token}
	first, err := fetch.within(ctx)
	if err != nil {
		return nil, fmt.Errorf("initial token fetch failed (check token URL and credentials): %w", err)
	}
	return newTokenSourceAuthSource(first, fetch, kind)
}

// newTokenSourceAuthSource returns the TokenSourceAuthSource that sends the
// token kind selects, from the first token and fetch, which gets every later
// token. The token source caches the token and fetches a new one before it
// expires; with TokenKindID, also before the ID token expires, as
// ReuseIDTokenSource does, and the first token's ID token is checked. It
// fails when first lacks the selected token. The constructors of auth sources
// that fetch their first token share it.
func newTokenSourceAuthSource(first *oauth2.Token, fetch oauth2.TokenSource, kind TokenKind) (*TokenSourceAuthSource, error) {
	if kind == TokenKindID {
		var err error
		if first, err = idTokenExpiryOf(first); err != nil {
			return nil, fmt.Errorf("initial token: %w", err)
		}
		fetch = withIDTokenExpiry(fetch)
	}
	as := &TokenSourceAuthSource{TokenSource: oauth2.ReuseTokenSource(first, fetch), TokenKind: kind}
	if _, err := as.selectToken(first); err != nil {
		return nil, fmt.Errorf("initial token: %w", err)
	}
	return as, nil
}

// defaultTokenFetchTimeout bounds each token fetch whose HTTP client has no
// Timeout; withTokenFetchClient applies it. A variable so tests can shorten
// it.
var defaultTokenFetchTimeout = 30 * time.Second

// withTokenFetchClient returns ctx with the oauth2.HTTPClient for token
// requests: a copy of ctx's own client, or a new client, that follows no
// redirects and has a Timeout, defaultTokenFetchTimeout if the client has
// none. A token endpoint has no reason to redirect, and on a 307 or 308 Go
// sends the form again to the new location, on any host, so the client
// secret or the assertion would go along. The redirect's response is
// returned instead and fails the fetch. ctx's client is not changed.
func withTokenFetchClient(ctx context.Context) context.Context {
	var c http.Client
	if ctxClient, ok := ctx.Value(oauth2.HTTPClient).(*http.Client); ok && ctxClient != nil {
		c = *ctxClient
	}
	if c.Timeout == 0 {
		c.Timeout = defaultTokenFetchTimeout
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return context.WithValue(ctx, oauth2.HTTPClient, &c)
}

// tokenFetch fetches a new token on every call. It holds a context because
// oauth2.TokenSource.Token takes none. A token whose response gave no expiry
// gets one (see withExpiry).
type tokenFetch struct {
	ctx   context.Context
	fetch func(ctx context.Context) (*oauth2.Token, error)
}

func (f tokenFetch) Token() (*oauth2.Token, error) {
	return f.within(f.ctx)
}

// within fetches a new token within ctx instead of f's own context.
func (f tokenFetch) within(ctx context.Context) (*oauth2.Token, error) {
	t, err := f.fetch(ctx)
	if err != nil {
		return nil, err
	}
	return withExpiry(t), nil
}

// defaultTokenLifetime is how long a token is cached when its response has
// no expires_in and its access token is no JWT with an exp claim.
const defaultTokenLifetime = 5 * time.Minute

// withExpiry returns t with an Expiry when the token response gave none
// (RFC 6749, section 5.1 only recommends expires_in): the access token's exp
// claim if the access token is a JWT that has one, else defaultTokenLifetime
// from now. Without an Expiry, oauth2.ReuseTokenSource would cache the token
// forever, and once the server expired it every request would fail with 401.
// The access token's signature is not verified: the client only reads exp
// to schedule the refresh. t itself is not changed.
func withExpiry(t *oauth2.Token) *oauth2.Token {
	if !t.Expiry.IsZero() {
		return t
	}
	adjusted := *t
	if exp, err := jwtExpiry(t.AccessToken, "access token"); err == nil && !exp.IsZero() {
		adjusted.Expiry = exp
	} else {
		adjusted.Expiry = time.Now().Add(defaultTokenLifetime)
	}
	return &adjusted
}

// Header returns the Authorization header carrying the token TokenKind
// selects, with the Bearer scheme. It asks the TokenSource on every call, so
// a caching source decides when to fetch a new token. When the source must
// fetch, Header waits only until ctx is done and then returns ctx's error;
// the fetch keeps running, shared by concurrent callers, and with a caching
// source its result serves later callers.
func (as *TokenSourceAuthSource) Header(ctx context.Context) (string, string, error) {
	tok, err := as.token(ctx)
	if err != nil {
		return "", "", err
	}
	// Always Bearer: token_type describes the token response, not the scheme
	// Lakekeeper expects. Token exchange (RFC 8693) returns "N_A" for issued
	// tokens that are not access tokens, and Lakekeeper accepts only Bearer.
	// token() refuses access tokens of other types.
	return "Authorization", "Bearer " + tok, nil
}

// GetToken returns the token TokenKind selects, without a scheme. Like
// Header, it waits for a fetch only until ctx is done.
func (as *TokenSourceAuthSource) GetToken(ctx context.Context) (string, error) {
	tok, err := as.token(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to get token: %w", err)
	}
	return tok, nil
}

// sendsAsBearer reports whether an access token of the token_type tokenType
// may be sent with the Bearer scheme: a Bearer token, a token response that
// gives no type, or a token exchange result that is no access token ("N_A",
// RFC 8693, section 2.2.1). Another type, such as a DPoP-bound token, needs
// a scheme or proof that Lakekeeper does not accept.
func sendsAsBearer(tokenType string) bool {
	return tokenType == "" || strings.EqualFold(tokenType, "Bearer") || strings.EqualFold(tokenType, "N_A")
}

// idTokenExpiryMargin is how long an ID token must still be valid to be
// sent, so it does not expire while the request is in flight. It is shorter
// than the 10 seconds before expiry at which oauth2.ReuseTokenSource, and so
// ReuseIDTokenSource, fetches a new token: a token that cache returns always
// passes.
const idTokenExpiryMargin = 5 * time.Second

// token returns the token selected by TokenKind from the source's current
// token response. A ctx that is already done returns its error without
// asking the source. Otherwise token waits for the source until ctx is done;
// concurrent callers share one Token call. A call that outlives its callers
// serves later callers only through a caching source; otherwise its result
// is dropped.
func (as *TokenSourceAuthSource) token(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("waiting for a token: %w", err)
	}
	select {
	case <-ctx.Done():
		return "", fmt.Errorf("waiting for a token: %w", ctx.Err())
	case r := <-as.fetch.DoChan("token", func() (any, error) { return as.TokenSource.Token() }):
		if r.Err != nil {
			return "", r.Err
		}
		return as.selectToken(r.Val.(*oauth2.Token))
	}
}

// selectToken returns the token TokenKind selects from the token response t,
// or an error when t has none that may be sent.
func (as *TokenSourceAuthSource) selectToken(t *oauth2.Token) (string, error) {
	switch as.TokenKind {
	case TokenKindAccess:
		if !sendsAsBearer(t.TokenType) {
			return "", fmt.Errorf("TokenSourceAuthSource: the access token has token_type %q; "+
				"Lakekeeper accepts only Bearer tokens", t.TokenType)
		}
		return t.AccessToken, nil
	case TokenKindID:
		idToken, exp, err := idTokenOf(t)
		if err != nil {
			return "", fmt.Errorf("TokenSourceAuthSource: %w", err)
		}
		if idToken == "" {
			return "", errors.New("TokenSourceAuthSource: the token response has no id_token; " +
				"ask for the openid scope, or send the access token")
		}
		if !exp.IsZero() && !time.Now().Add(idTokenExpiryMargin).Before(exp) {
			return "", fmt.Errorf("TokenSourceAuthSource: the ID token expires at %s, less than %s from now; "+
				"cache the token source with core.ReuseIDTokenSource so it refreshes before the ID token expires",
				exp.Format(time.RFC3339), idTokenExpiryMargin)
		}
		return idToken, nil
	default:
		return "", fmt.Errorf("TokenSourceAuthSource: unknown TokenKind %d", as.TokenKind)
	}
}

// Init rejects an empty token at construction so the misconfiguration surfaces
// here rather than as an opaque 401 from the server later.
func (as *AccessTokenAuthSource) Init(context.Context) error {
	if as.Token == "" {
		return errors.New("AccessTokenAuthSource: Token is empty")
	}
	return nil
}

func (as *AccessTokenAuthSource) Header(context.Context) (string, string, error) {
	return "Authorization", "Bearer " + as.Token, nil
}

func (as *AccessTokenAuthSource) GetToken(context.Context) (string, error) {
	return as.Token, nil
}

// Init normalises the token path and validates that the file is readable
// right now. Subsequent Header / GetToken calls re-read the file each time
// so kubelet rotations are picked up without restart.
func (as *K8sServiceAccountAuthSource) Init(_ context.Context) error {
	if as.ServiceAccountTokenPath == nil {
		as.ServiceAccountTokenPath = Ptr(DefaultK8sServiceAccountTokenPath)
	}
	if _, err := as.readToken(); err != nil {
		return err
	}
	return nil
}

// readToken reads the configured service-account token file and returns its
// trimmed contents. Trims trailing whitespace / newline because those are a
// common kubelet artefact and would otherwise corrupt the Authorization
// header. Returns a clear error on missing-file, empty-file, or read-error.
func (as *K8sServiceAccountAuthSource) readToken() (string, error) {
	path := DefaultK8sServiceAccountTokenPath
	if as.ServiceAccountTokenPath != nil {
		path = *as.ServiceAccountTokenPath
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read service account token from %q: %w", path, err)
	}
	tok := strings.TrimRight(string(b), " \r\n\t")
	if tok == "" {
		return "", fmt.Errorf("service account token at %q is empty", path)
	}
	return tok, nil
}

func (as *K8sServiceAccountAuthSource) Header(context.Context) (header, value string, err error) {
	tok, err := as.readToken()
	if err != nil {
		return "", "", err
	}
	return "Authorization", "Bearer " + tok, nil
}

func (as *K8sServiceAccountAuthSource) GetToken(context.Context) (string, error) {
	return as.readToken()
}
