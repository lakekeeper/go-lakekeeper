package client

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
)

// Option customises a Client at construction time. Options apply in order,
// so when the same option is given more than once, the last one wins. All
// options take effect before WithInitialBootstrap sends its requests.
type Option func(*settings) error

// settings holds the values an Option may set. Kept unexported so that the
// surface stays append-only — new options don't widen the public API.
type settings struct {
	userAgent string

	// resource is sent as the resource parameter (RFC 8707) on every token
	// request of NewWithClientCredentials; "" sends none.
	resource string

	// httpClient, if set, is a copy of the client given to WithHTTPClient,
	// with a nil Transport resolved to http.DefaultTransport.
	httpClient *http.Client

	// Retry behaviour, applied to the http.Client used by the generated
	// APIClient. Zero values mean "use retryablehttp defaults".
	disableRetries bool
	retryMax       int
	retryWaitMin   time.Duration
	retryWaitMax   time.Duration
	checkRetry     retryablehttp.CheckRetry
	backoff        retryablehttp.Backoff
	errorHandler   retryablehttp.ErrorHandler

	// Bootstrap behaviour, applied once at construction time.
	bootstrap           bool
	bootstrapAsOperator bool
	bootstrapUserType   *managementv1.UserType
}

func defaultSettings() settings {
	return settings{}
}

// WithUserAgent overrides the default User-Agent header.
func WithUserAgent(userAgent string) Option {
	return func(s *settings) error {
		s.userAgent = userAgent
		return nil
	}
}

// WithResource sets the resource indicator (RFC 8707) that
// NewWithClientCredentials and NewWithJWTBearer send as the resource
// parameter on every token request: the Lakekeeper server URL, or a token
// audience URN that the identity provider defines. It asks the identity
// provider for a token bound to that resource. Identity providers without
// resource indicators ignore it. An empty resource adds none, so the option
// is a no-op.
//
// A non-empty resource must be an absolute URI without a fragment (RFC 8707,
// section 2), with something after the scheme and without user information,
// and an http or https one must have a host (RFC 9110, section 4.2); any other
// fails construction, so that a typo fails even against an identity provider
// that ignores the parameter. User information is rejected because the
// resource goes to the identity provider on every token request.
//
// A non-empty resource replaces any resource already in the config's
// EndpointParams (client credentials) or Resource (JWT bearer); an empty one
// leaves them. New and NewWithAuthSource send no token requests, so a
// non-empty resource fails their construction.
func WithResource(resource string) Option {
	return func(s *settings) error {
		if resource != "" {
			if err := validateResource(resource); err != nil {
				return err
			}
		}
		s.resource = resource
		return nil
	}
}

// validateResource returns an error unless resource is an absolute URI
// without a fragment or user information, with something after the scheme
// and, for http and https, with a host. The error never shows a password.
func validateResource(resource string) error {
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

// WithHTTPClient supplies the HTTP client whose settings the SDK builds on.
//
// The client's Transport becomes the base transport under the SDK's auth
// layer (and, unless WithoutRetries is given, the retry layer), so every
// request is still authenticated and retried. A nil Transport falls back to
// http.DefaultTransport, as net/http does. The other fields (Timeout,
// CheckRedirect, Jar) carry over. Use it for a custom TLS configuration
// (private CA, InsecureSkipVerify), a proxy, or timeouts.
//
// The supplied client is copied, never mutated. It also applies to the
// requests sent by WithInitialBootstrap and to the token requests of
// NewWithClientCredentials (see there), and CatalogV1 uses its transport
// (see CatalogV1). Token requests get all of it, its Jar and CheckRedirect
// included, so cookies and redirect rules reach the identity provider too.
// A nil client fails construction.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(s *settings) error {
		if httpClient == nil {
			return errors.New("http client must not be nil")
		}
		copied := *httpClient
		if copied.Transport == nil {
			copied.Transport = http.DefaultTransport
		}
		s.httpClient = &copied
		return nil
	}
}

// WithoutRetries disables the retry layer entirely.
func WithoutRetries() Option {
	return func(s *settings) error {
		s.disableRetries = true
		return nil
	}
}

// WithRetryMax overrides the maximum number of retries.
func WithRetryMax(n int) Option {
	return func(s *settings) error {
		s.retryMax = n
		return nil
	}
}

// WithRetryWait overrides the minimum and maximum wait between retries.
func WithRetryWait(minWait, maxWait time.Duration) Option {
	return func(s *settings) error {
		s.retryWaitMin = minWait
		s.retryWaitMax = maxWait
		return nil
	}
}

// WithCheckRetry overrides the retry policy. The default is
// retryablehttp.DefaultRetryPolicy, except that a request whose auth source
// failed (a *core.AuthSourceError) is retried only when its Transient method
// reports true. A custom policy replaces that handling too.
func WithCheckRetry(check retryablehttp.CheckRetry) Option {
	return func(s *settings) error {
		s.checkRetry = check
		return nil
	}
}

// WithBackoff overrides retryablehttp's Backoff callback.
func WithBackoff(backoff retryablehttp.Backoff) Option {
	return func(s *settings) error {
		s.backoff = backoff
		return nil
	}
}

// WithErrorHandler overrides the ErrorHandler retryablehttp calls once
// retries are exhausted. The default is retryablehttp.PassthroughErrorHandler,
// which returns the last response so the façades report its status as an
// *APIError. A handler that drops the response loses that.
func WithErrorHandler(handler retryablehttp.ErrorHandler) Option {
	return func(s *settings) error {
		s.errorHandler = handler
		return nil
	}
}

// WithInitialBootstrap arranges for the server to be bootstrapped at client
// construction time if it has not been bootstrapped yet.
//
// acceptTermsOfUse must be true for the bootstrap to proceed; if false, the
// option is a no-op.
//
// isOperator controls whether the bootstrapping user receives the operator
// role.
//
// userType is optional. If nil, the server falls back to the type encoded in
// the auth token.
func WithInitialBootstrap(acceptTermsOfUse, isOperator bool, userType *managementv1.UserType) Option {
	return func(s *settings) error {
		if !acceptTermsOfUse {
			return nil
		}
		s.bootstrap = true
		s.bootstrapAsOperator = isOperator
		s.bootstrapUserType = userType
		return nil
	}
}
