package core

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	retryablehttp "github.com/hashicorp/go-retryablehttp"
	"golang.org/x/oauth2"
)

// AuthSourceError is the error AuthRoundTripper returns when its AuthSource
// fails to produce a header. The request was not sent.
type AuthSourceError struct {
	Err error
}

// Error returns the auth source's error, prefixed with "auth source: ".
func (e *AuthSourceError) Error() string { return "auth source: " + e.Err.Error() }

// Unwrap returns the auth source's error.
func (e *AuthSourceError) Unwrap() error { return e.Err }

// Transient reports whether asking the auth source again may succeed: the
// token endpoint answered 429 or 5xx, or could not be reached for a reason
// retryablehttp.DefaultRetryPolicy retries, such as a refused connection or a
// timeout. A missing or expired ID token, credentials the token endpoint
// rejects, an untrusted certificate or an unsupported URL scheme fail the
// same way on every attempt.
func (e *AuthSourceError) Transient() bool {
	var retrieveErr *oauth2.RetrieveError
	if errors.As(e.Err, &retrieveErr) {
		if retrieveErr.Response == nil {
			return false
		}
		code := retrieveErr.Response.StatusCode
		return code == http.StatusTooManyRequests || code >= http.StatusInternalServerError
	}
	var urlErr *url.Error
	if errors.As(e.Err, &urlErr) {
		// With no response, the policy judges only the error, and it reads
		// the context only to stop retrying once that is done.
		retry, _ := retryablehttp.DefaultRetryPolicy(context.Background(), nil, urlErr)
		return retry
	}
	return false
}

// AuthRoundTripper injects the auth header from an AuthSource into every
// outgoing request. Pre-existing values for the same header are not
// overwritten, so callers can override per-request if needed.
type AuthRoundTripper struct {
	Base       http.RoundTripper
	AuthSource AuthSource
}

func (t *AuthRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}

	if t.AuthSource == nil {
		return base.RoundTrip(req)
	}

	key, value, err := t.AuthSource.Header(req.Context())
	if err != nil {
		return nil, &AuthSourceError{Err: err}
	}

	if req.Header.Get(key) == "" {
		clone := req.Clone(req.Context())
		clone.Header.Set(key, value)
		req = clone
	}

	return base.RoundTrip(req)
}
