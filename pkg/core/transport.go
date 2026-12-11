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
// token endpoint answered 429 or a 5xx other than 501, or could not be
// reached for a reason retryablehttp.DefaultRetryPolicy retries, such as a
// refused connection or a timeout. A missing or expired ID token, credentials
// the token endpoint rejects, an untrusted certificate, an unsupported URL
// scheme or a cancelled token source context fail the same way on every
// attempt.
//
// A token source keeps the context it was built with for every later fetch,
// so once that context is cancelled, it never fetches again. The deadline of
// that context cannot be told apart from an HTTP client timeout, so a token
// source context that has passed its deadline still counts as transient: build
// the token source with a context that outlives the client.
//
// A request that stopped waiting for a token because its own context was
// done gets that context's error from the auth source, not wrapped in a
// *url.Error. It is not transient, so the client does not retry it.
func (e *AuthSourceError) Transient() bool {
	if errors.Is(e.Err, context.Canceled) {
		return false
	}
	var retrieveErr *oauth2.RetrieveError
	if errors.As(e.Err, &retrieveErr) {
		if retrieveErr.Response == nil {
			return false
		}
		code := retrieveErr.Response.StatusCode
		// The same statuses retryablehttp.DefaultRetryPolicy retries.
		return code == http.StatusTooManyRequests ||
			(code >= http.StatusInternalServerError && code != http.StatusNotImplemented)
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
