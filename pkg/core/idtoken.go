package core

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// ReuseIDTokenSource caches the tokens of fetch, like oauth2.ReuseTokenSource,
// and refreshes before the ID token expires as well as before the access token
// expires: each token's Expiry is the earlier of the access token's expiry and
// the ID token's exp claim. Use it for a token source whose ID token is sent
// (TokenKindID).
//
// fetch must fetch a new token on every call. For client credentials, that is
// a token source whose Token method calls (*clientcredentials.Config).Token;
// the source that (*clientcredentials.Config).TokenSource returns already
// caches by the access token's expiry, so it would keep returning its token
// after the ID token expires. NewClientCredentialsAuthSource with TokenKindID
// sets this up for client credentials.
//
// An id_token that is not a JWT is an error, even though the access token may
// be fine. A token without an id_token, or an ID token without exp, is cached
// by the access token's expiry. The ID token's signature is not verified: the
// server does that, the client only reads exp to schedule the refresh.
func ReuseIDTokenSource(fetch oauth2.TokenSource) oauth2.TokenSource {
	return oauth2.ReuseTokenSource(nil, withIDTokenExpiry(fetch))
}

// withIDTokenExpiry wraps a token source so that each token's Expiry is the
// earlier of the access token's expiry and the ID token's exp claim.
func withIDTokenExpiry(src oauth2.TokenSource) oauth2.TokenSource {
	return idTokenExpirySource{src: src}
}

type idTokenExpirySource struct {
	src oauth2.TokenSource
}

func (s idTokenExpirySource) Token() (*oauth2.Token, error) {
	t, err := s.src.Token()
	if err != nil {
		return nil, err
	}
	return idTokenExpiryOf(t)
}

// idTokenExpiryOf returns t with its Expiry set to the earlier of the access
// token's expiry and the ID token's exp claim. t itself is not changed.
func idTokenExpiryOf(t *oauth2.Token) (*oauth2.Token, error) {
	idToken, exp, err := idTokenOf(t)
	if err != nil {
		return nil, err
	}
	if idToken == "" || exp.IsZero() || (!t.Expiry.IsZero() && !exp.Before(t.Expiry)) {
		return t, nil
	}
	// Copy, so the source's own token keeps its expiry.
	adjusted := *t
	adjusted.Expiry = exp
	return &adjusted, nil
}

// idTokenField is the token response field that carries the ID token
// (OpenID Connect Core 1.0, section 3.1.3.3).
const idTokenField = "id_token"

// idTokenOf returns the ID token of a token response and its exp claim. It
// returns "" when the response has no ID token, and the zero time when the ID
// token has no exp claim.
func idTokenOf(t *oauth2.Token) (string, time.Time, error) {
	idToken, _ := t.Extra(idTokenField).(string)
	if idToken == "" {
		return "", time.Time{}, nil
	}
	exp, err := jwtExpiry(idToken, "ID token")
	if err != nil {
		return "", time.Time{}, err
	}
	return idToken, exp, nil
}

// jwtExpiry reads the exp claim of a JWT without verifying its signature;
// name names the token in errors. It returns the zero time when the token has
// no exp claim.
func jwtExpiry(token, name string) (time.Time, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}, fmt.Errorf("%s is not a JWT", name)
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return time.Time{}, fmt.Errorf("decode %s claims: %w", name, err)
	}
	var claims struct {
		Exp *json.Number `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return time.Time{}, fmt.Errorf("parse %s claims: %w", name, err)
	}
	if claims.Exp == nil {
		return time.Time{}, nil
	}
	// exp is a NumericDate, which may have a fractional part (RFC 7519,
	// section 2).
	exp, err := claims.Exp.Float64()
	if err != nil {
		return time.Time{}, fmt.Errorf("parse %s exp: %w", name, err)
	}
	// Converting a float outside the int64 range gives an
	// implementation-defined result. float64(math.MaxInt64) rounds up to
	// 2^63, which is itself out of range.
	if exp < math.MinInt64 || exp >= math.MaxInt64 {
		return time.Time{}, fmt.Errorf("%s exp %s is out of range", name, claims.Exp)
	}
	return time.Unix(int64(exp), 0), nil
}
