package core

import (
	"context"
	"crypto"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// jwtBearerGrantType is the grant_type of the JWT bearer grant (RFC 7523,
// section 2.1).
const jwtBearerGrantType = "urn:ietf:params:oauth:grant-type:jwt-bearer"

// maxTokenResponseSize bounds how much of a token response is read.
const maxTokenResponseSize = 1 << 20

// maxExpiresIn caps a token response's expires_in, in seconds, as
// golang.org/x/oauth2 caps it, so a huge value cannot overflow the expiry
// into the past.
const maxExpiresIn = math.MaxInt32

// JWTBearerConfig configures the OAuth 2.0 JWT bearer grant (RFC 7523,
// section 2.1): a service account that holds a private key instead of a
// client secret signs a short-lived assertion with it and trades the
// assertion for a token at the token endpoint. Every fetch signs a new
// assertion; a refresh token in the response is ignored. It is not
// private_key_jwt client authentication (RFC 7523, section 2.2), where a
// client signs a JWT instead of sending its client secret.
//
// Key, Issuer, Subject, Audience and TokenURL are required.
type JWTBearerConfig struct {
	// Key signs the assertion. Any crypto.Signer works, so the private key
	// can stay in a KMS or HSM; ParsePrivateKeyPEM loads one from PEM text.
	// An RSA key needs at least 2048 bits.
	Key crypto.Signer

	// Issuer is the assertion's iss claim: who issued the assertion, as the
	// identity provider knows the key's owner.
	Issuer string

	// Subject is the assertion's sub claim: the service account the token
	// is issued for.
	Subject string

	// Audience is the assertion's aud claim, a single value: the identity
	// provider that accepts the assertion, often its issuer or token URL.
	// It is never defaulted to TokenURL.
	Audience string

	// TokenURL is the identity provider's token endpoint. Use https: the
	// token request carries the assertion and any client secret. http is
	// accepted too, for test stacks and internal networks.
	TokenURL string

	// KeyID, if set, is sent as the assertion's kid header, so an identity
	// provider that holds several public keys finds the right one.
	KeyID string

	// Algorithm is the signing algorithm. The zero value follows the key:
	// RS256 for an RSA key, ES256, ES384 or ES512 for an EC key on P-256,
	// P-384 or P-521.
	Algorithm JWTAlgorithm

	// Lifetime is how long the assertion is valid, from its iat claim to
	// its exp claim. iat lies 10 seconds before the assertion is signed, so
	// the assertion stays valid for Lifetime minus 10 seconds after that.
	// The zero value means 2 minutes; any other value must be more than 10
	// seconds and at most 1 hour.
	Lifetime time.Duration

	// Scopes, if set, are requested with the token request's scope
	// parameter.
	Scopes []string

	// ExtraClaims are added to the assertion's claims. A name the SDK sets
	// itself (iss, sub, aud, jti, iat, exp) is a configuration error.
	ExtraClaims map[string]any

	// Resource, if set, is sent as the token request's resource indicator
	// (RFC 8707), so the identity provider issues a token for that server
	// only.
	Resource string

	// ClientID and ClientSecret authenticate the client at the token
	// endpoint, for identity providers that require client authentication
	// with this grant. They are sent only when ClientID is set: without it,
	// the token request carries no client authentication at all. With a
	// ClientSecret, AuthStyle selects how both are sent; a ClientID alone
	// goes in the form body (client_id). A ClientSecret without a ClientID
	// is a configuration error.
	ClientID     string
	ClientSecret string

	// AuthStyle selects how ClientID and ClientSecret are sent when both
	// are set. oauth2.AuthStyleAutoDetect, the zero value, and
	// oauth2.AuthStyleInHeader send them with HTTP Basic (RFC 6749, section
	// 2.3.1), which every identity provider must accept.
	// oauth2.AuthStyleInParams sends them in the form body (client_id and
	// client_secret), for one that accepts only that. Unlike
	// golang.org/x/oauth2, the zero value never retries with the other
	// style: each try would need a new assertion, whose jti the identity
	// provider accepts only once. Another value is a configuration error.
	AuthStyle oauth2.AuthStyle
}

// TokenSource checks the configuration and returns a token source for the
// JWT bearer grant. Every missing required input and every other
// configuration error is returned here; TokenSource fetches nothing itself.
//
// The token source caches the token and, before it expires, signs a new
// assertion and fetches a new token. A token response without expires_in
// expires at the access token's exp claim if the access token is a JWT, or
// else 5 minutes after the fetch. It works on a deep copy of c, so later
// changes to c, to its Scopes or to its ExtraClaims have no effect on it; the
// signer in Key is shared.
//
// Every fetch has a timeout and follows no redirects, as with
// NewClientCredentialsAuthSource: fetches use a copy of an *http.Client set
// in ctx with the oauth2.HTTPClient key, with a 30 second Timeout if it has
// none; without one, they use http.DefaultTransport and the 30 second
// timeout. Fetches use ctx's values but not its deadline or cancellation.
func (c *JWTBearerConfig) TokenSource(ctx context.Context) (oauth2.TokenSource, error) {
	f, err := c.newFetch(withTokenFetchClient(ctx))
	if err != nil {
		return nil, err
	}
	return oauth2.ReuseTokenSource(nil, f), nil
}

// NewJWTBearerAuthSource returns a TokenSourceAuthSource for the JWT bearer
// grant (RFC 7523) that sends the token kind selects, and fetches its first
// token, so a configuration error, a wrong token URL, a rejected assertion
// or a response without the selected token fail here rather than on the
// first request. The token source caches the token and, before it expires,
// signs a new assertion and fetches a new token; with TokenKindID, also
// before the ID token expires, as ReuseIDTokenSource does, and the first
// token's ID token is checked. TokenKindID needs the openid scope in
// cfg.Scopes. A token response without expires_in expires as with
// TokenSource.
//
// ctx bounds the first fetch only. Later fetches use ctx's values, such as
// an HTTP client set with the oauth2.HTTPClient key, but not its deadline or
// cancellation, so the auth source keeps working after ctx ends. Every
// fetch, the first included, has a timeout, as with
// NewClientCredentialsAuthSource.
func NewJWTBearerAuthSource(ctx context.Context, cfg *JWTBearerConfig, kind TokenKind) (*TokenSourceAuthSource, error) {
	if cfg == nil {
		return nil, errors.New("NewJWTBearerAuthSource: cfg is nil")
	}
	ctx = withTokenFetchClient(ctx)
	fetch, err := cfg.newFetch(ctx)
	if err != nil {
		return nil, err
	}
	first, err := fetch.within(ctx)
	if err != nil {
		return nil, fmt.Errorf("initial token fetch failed (check token URL, key and assertion claims): %w", err)
	}
	return newTokenSourceAuthSource(first, fetch, kind)
}

// validate returns every configuration error of c, joined, except an extra
// claim value that cannot be encoded as JSON: snapshot reports that.
func (c *JWTBearerConfig) validate() error {
	var errs []error
	if c.Key == nil {
		errs = append(errs, errors.New("JWTBearerConfig: Key is required"))
	}
	if c.Issuer == "" {
		errs = append(errs, errors.New("JWTBearerConfig: Issuer is required"))
	}
	if c.Subject == "" {
		errs = append(errs, errors.New("JWTBearerConfig: Subject is required"))
	}
	if c.Audience == "" {
		errs = append(errs, errors.New("JWTBearerConfig: Audience is required"))
	}
	if c.TokenURL == "" {
		errs = append(errs, errors.New("JWTBearerConfig: TokenURL is required"))
	} else if u, err := url.Parse(c.TokenURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		errs = append(errs, fmt.Errorf("JWTBearerConfig: TokenURL %q is not an absolute http or https URL", c.TokenURL))
	}
	if c.Resource != "" {
		if err := ValidateResource(c.Resource); err != nil {
			errs = append(errs, fmt.Errorf("JWTBearerConfig: Resource: %w", err))
		}
	}
	if c.ClientSecret != "" && c.ClientID == "" {
		errs = append(errs, errors.New("JWTBearerConfig: ClientSecret is set but ClientID is not; "+
			"client authentication is sent only with a ClientID"))
	}
	switch c.AuthStyle {
	case oauth2.AuthStyleAutoDetect, oauth2.AuthStyleInHeader, oauth2.AuthStyleInParams:
	default:
		errs = append(errs, fmt.Errorf("JWTBearerConfig: unknown AuthStyle %d", c.AuthStyle))
	}
	if c.Key != nil {
		if _, err := c.resolvedAlgorithm(); err != nil {
			errs = append(errs, err)
		}
	}
	if err := c.validateClaims(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// newFetch checks c, reporting every configuration error at once, and
// returns a fetch on a deep copy of c whose context keeps ctx's values but
// not its cancellation.
func (c *JWTBearerConfig) newFetch(ctx context.Context) (tokenFetch, error) {
	cfg, encodeErr := c.snapshot()
	if err := errors.Join(c.validate(), encodeErr); err != nil {
		return tokenFetch{}, err
	}
	return tokenFetch{ctx: context.WithoutCancel(ctx), fetch: cfg.fetch}, nil
}

// snapshot returns a copy of c that shares no slice or map with it, so that
// later changes to c reach no token request. The signer in Key stays shared.
// An extra claim is only ever encoded as JSON, so each value is kept as its
// JSON encoding: that copies a value of any map or slice type, however
// deeply nested. It returns the copy with every extra claim value that cannot
// be encoded as JSON reported, joined.
func (c *JWTBearerConfig) snapshot() (*JWTBearerConfig, error) {
	cp := *c
	cp.Scopes = slices.Clone(c.Scopes)
	if c.ExtraClaims == nil {
		return &cp, nil
	}
	var errs []error
	cp.ExtraClaims = make(map[string]any, len(c.ExtraClaims))
	for name, value := range c.ExtraClaims {
		encoded, err := json.Marshal(value)
		if err != nil {
			errs = append(errs, fmt.Errorf("JWTBearerConfig: ExtraClaims %q: %w", name, err))
			continue
		}
		cp.ExtraClaims[name] = json.RawMessage(encoded)
	}
	return &cp, errors.Join(errs...)
}

// fetch signs a new assertion and trades it for a token within ctx.
func (c *JWTBearerConfig) fetch(ctx context.Context) (*oauth2.Token, error) {
	assertion, err := c.signAssertion(time.Now())
	if err != nil {
		return nil, err
	}
	form := url.Values{
		"grant_type": {jwtBearerGrantType},
		"assertion":  {assertion},
	}
	if c.Resource != "" {
		form.Set("resource", c.Resource)
	}
	// The SDK never puts scopes into an assertion claim; ExtraClaims can add
	// a scope claim for an identity provider that compares it with the
	// requested scopes.
	if len(c.Scopes) > 0 {
		form.Set("scope", strings.Join(c.Scopes, " "))
	}
	// Client authentication goes only with a client ID: an identity provider
	// that does not authenticate the client may reject an empty credential,
	// such as the empty Basic header that golang.org/x/oauth2's auth style
	// detection sends first.
	var basic *url.Userinfo
	switch {
	case c.ClientID == "":
	case c.ClientSecret != "" && c.AuthStyle != oauth2.AuthStyleInParams:
		basic = url.UserPassword(c.ClientID, c.ClientSecret)
	default:
		form.Set("client_id", c.ClientID)
		if c.ClientSecret != "" {
			form.Set("client_secret", c.ClientSecret)
		}
	}
	return postTokenRequest(ctx, c.TokenURL, form, basic)
}

// postTokenRequest posts form to the token endpoint tokenURL with the HTTP
// client in ctx under oauth2.HTTPClient and returns the token from the
// response. A non-nil basic is sent with HTTP Basic, user name and password
// form-encoded first (RFC 6749, section 2.3.1). A response with a status
// other than 2xx is an *oauth2.RetrieveError. A refresh token in the
// response is dropped; the response's other fields, such as id_token, are
// kept as the token's extra fields.
func postTokenRequest(ctx context.Context, tokenURL string, form url.Values, basic *url.Userinfo) (*oauth2.Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if basic != nil {
		password, _ := basic.Password()
		req.SetBasicAuth(url.QueryEscape(basic.Username()), url.QueryEscape(password))
	}
	httpClient, ok := ctx.Value(oauth2.HTTPClient).(*http.Client)
	if !ok || httpClient == nil {
		httpClient = http.DefaultClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResponseSize))
	if err != nil {
		return nil, fmt.Errorf("token request: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		retrieveErr := &oauth2.RetrieveError{Response: resp, Body: body}
		var oauthErr struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
			ErrorURI         string `json:"error_uri"`
		}
		if json.Unmarshal(body, &oauthErr) == nil {
			retrieveErr.ErrorCode = oauthErr.Error
			retrieveErr.ErrorDescription = oauthErr.ErrorDescription
			retrieveErr.ErrorURI = oauthErr.ErrorURI
		}
		return nil, retrieveErr
	}
	return parseTokenResponse(resp.Header.Get("Content-Type"), body)
}

// parseTokenResponse returns the token in the token response body. Like
// golang.org/x/oauth2, it reads a body of media type
// application/x-www-form-urlencoded or text/plain as form values and any
// other body as JSON.
func parseTokenResponse(contentType string, body []byte) (*oauth2.Token, error) {
	var raw map[string]any
	switch mediaType, _, _ := mime.ParseMediaType(contentType); mediaType {
	case "application/x-www-form-urlencoded", "text/plain":
		values, err := url.ParseQuery(string(body))
		if err != nil {
			return nil, fmt.Errorf("token response: %w", err)
		}
		raw = make(map[string]any, len(values))
		for name := range values {
			raw[name] = values.Get(name)
		}
	default:
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, fmt.Errorf("token response: %w", err)
		}
	}
	accessToken, _ := raw["access_token"].(string)
	if accessToken == "" {
		return nil, errors.New("token response: no access_token")
	}
	tokenType, _ := raw["token_type"].(string)
	tok := &oauth2.Token{AccessToken: accessToken, TokenType: tokenType}
	// A missing, unreadable or non-positive expires_in leaves Expiry zero;
	// tokenFetch then sets one.
	var expiresIn int64
	switch v := raw["expires_in"].(type) {
	case float64:
		// Converting a float outside the int64 range gives an
		// implementation-defined result, so clamp before converting.
		if v > 0 {
			expiresIn = int64(min(v, maxExpiresIn))
		}
	case string:
		// On overflow, ParseInt returns the largest int64 with its error.
		expiresIn, _ = strconv.ParseInt(v, 10, 64)
		expiresIn = min(expiresIn, maxExpiresIn)
	}
	if expiresIn > 0 {
		tok.ExpiresIn = expiresIn
		tok.Expiry = time.Now().Add(time.Duration(expiresIn) * time.Second)
	}
	// Every refresh signs a new assertion; the refresh token is never used.
	delete(raw, "refresh_token")
	return tok.WithExtra(raw), nil
}
