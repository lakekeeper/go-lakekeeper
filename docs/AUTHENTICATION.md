# Authentication

This guide walks from "which auth flow do I want?" to a working setup on
both `lkctl` and the Go SDK. For the underlying reference material:

- SDK: see [PACKAGES.md `pkg/core` Authentication](PACKAGES.md#authentication)
  for the `AuthSource` interface, all three implementations, and the OAuth2
  sequence diagram.
- CLI: see [CLI.md Global flags & environment variables](CLI.md#global-flags--environment-variables)
  for the full flag table and per-mode invocations.

## Overview

`AuthSource` ([`pkg/core/auth.go`](../pkg/core/auth.go)) is the single
abstraction both surfaces consume. `lkctl` selects an implementation from
`--auth-mode`; the SDK accepts one directly via
`client.NewWithAuthSource`. Three implementations ship in `pkg/core`:
`TokenSourceAuthSource`, `AccessTokenAuthSource`,
`K8sServiceAccountAuthSource`. Two logins use `TokenSourceAuthSource`, with
different token sources: OAuth2 client credentials, and the JWT bearer
login of a service account with a private key. `Init` checks each one at
`client.NewWithAuthSource`, so an empty access token or an unreadable
service-account token surfaces there rather than at the first request.
`TokenSourceAuthSource.Init` does not fetch a token, so an interactive
source does not start a login just because a client is created;
`lkctl` and `client.NewWithClientCredentials` (behind
`lakekeeper.NewOAuthClientCredentials`) fetch the first token through
`core.NewClientCredentialsAuthSource`, and `client.NewWithJWTBearer` through
`core.NewJWTBearerAuthSource`, so a misconfigured token URL still fails at
construction.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="diagrams/authentication-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="diagrams/authentication-light.svg">
  <img alt="Authentication: lkctl picks an auth source by --auth-mode, the umbrella constructors pick one by constructor, and application code can pass any AuthSource or build a JWT bearer config for NewWithJWTBearer; in OAuth2 mode lkctl and the umbrella constructor go through NewWithClientCredentials, which fetches the first token from the identity provider, sending the resource indicator when one is set, and shares the remaining construction steps with NewWithAuthSource; NewWithJWTBearer does the same for a service account's private key, through the JWT bearer source, which signs an assertion for the identity provider and sends the resource indicator when one is set; the other paths reach NewWithAuthSource, which applies the options and calls Init once on the OAuth2 client credentials, JWT bearer, static access token or Kubernetes service account source, checking only that the OAuth2 and JWT bearer token source is set; AuthRoundTripper calls Header on the auth source for every request, the OAuth2 and JWT bearer sources requesting a new token from the identity provider when none is cached, and sends the Authorization header to the Lakekeeper server; if WithInitialBootstrap is set, construction calls Server.Info and then Bootstrap" src="diagrams/authentication-light.svg">
</picture>

Explorable version: [`diagrams/authentication.html`](diagrams/authentication.html)
(GitHub shows its source: download or clone and open it locally). See the
[diagram index](diagrams/README.md) for the other diagrams.

The diagram uses the terms `lkctl`, application code, umbrella package,
auth source, identity provider, Lakekeeper server and Management API as
defined under
[ARCHITECTURE.md System Context](ARCHITECTURE.md#system-context), and
[`AuthRoundTripper`](ARCHITECTURE.md#request-lifecycle) as defined under
Request Lifecycle, and these:

- **Auth mode**: `lkctl`'s `--auth-mode` flag (or `LAKEKEEPER_AUTH_MODE`):
  `oauth2` (the default), `token` or `k8s`. It picks one of the three auth
  sources. Before building it, `lkctl` checks the flags that mode needs and
  rejects an unknown mode.
- **Umbrella constructors**: `lakekeeper.NewOAuthClientCredentials`,
  `lakekeeper.New` (static access token) and
  `lakekeeper.NewK8sServiceAccount`. `New` and `NewK8sServiceAccount` build
  one auth source and call `NewWithAuthSource`; `NewOAuthClientCredentials`
  builds a `clientcredentials.Config` and calls
  `client.NewWithClientCredentials`, which fetches the first token.
- **`NewWithClientCredentials`**: `client.NewWithClientCredentials`, the
  constructor for the OAuth2 client-credentials flow. `lkctl`'s `oauth2`
  mode and `lakekeeper.NewOAuthClientCredentials` end in it. It fetches the
  first token, so a wrong token URL or wrong credentials fail at
  construction, then runs the same steps as `NewWithAuthSource`.
- **`NewWithJWTBearer`**: `client.NewWithJWTBearer`, the constructor for the
  JWT bearer login, re-exported as `lakekeeper.NewWithJWTBearer`. Only
  application code reaches it: `lkctl` has no mode for it. Like
  `NewWithClientCredentials`, it fetches the first token, so a wrong token
  URL or a rejected assertion fail at construction, then runs the same
  steps as `NewWithAuthSource`.
- **`NewWithAuthSource`**: `client.NewWithAuthSource`, the constructor the
  other paths end in. It applies the options, calls `Init`, wires
  `AuthRoundTripper` and, if asked, runs the bootstrap.
- **Service account**: an identity at an identity provider that a program,
  not a person, logs in as. The JWT bearer login is for one that holds a
  private key instead of a client secret.
- **Assertion**: the short-lived signed JWT that a service account trades
  for a token at the token endpoint (RFC 7523, section 2.1). The SDK signs a
  new one whenever the token expires. Not a client assertion, the signed JWT
  a client authenticates itself with (`private_key_jwt`, section 2.2).
- **Resource indicator**: the optional `resource` parameter (RFC 8707) on
  every token request, set with `--resource` in `lkctl` or `WithResource`
  in the SDK. Its value is the Lakekeeper server URL, or a token audience
  URN that the identity provider defines.
- **`Init`**: the auth source's one-time check during construction. An
  error fails the constructor with `init auth source: …`. It never fetches
  an OAuth2 token.
- **`Header`**: the auth source's method that returns the `Authorization`
  header. `AuthRoundTripper` calls it on every request, retries included.
- **OAuth2 client credentials**, **JWT bearer**, **static access token** and
  **Kubernetes service account**: the four logins, described in the sections
  below. The first two are `TokenSourceAuthSource`s.
- **`WithInitialBootstrap`**: the client option that bootstraps the server
  during construction; see [Bootstrap](#bootstrap).

The umbrella package adds two convenience constructors for the common
cases: `NewOAuthClientCredentials` builds the `clientcredentials.Config`
for `client.NewWithClientCredentials`, and `NewK8sServiceAccount` hides the
two-line `core.K8sServiceAccountAuthSource{}` + `client.NewWithAuthSource`
setup:

```go
import "github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper"

// OAuth client-credentials in one call
c, err := lakekeeper.NewOAuthClientCredentials(ctx, baseURL, tokenURL, clientID, clientSecret, []string{"lakekeeper"})

// Kubernetes service account, default token path
c, err := lakekeeper.NewK8sServiceAccount(ctx, baseURL, "")

// Bearer token (the umbrella's lakekeeper.New is the shortest path)
c, err := lakekeeper.New(ctx, baseURL, token)
```

## Choosing a flow

| Scenario | Mode |
|---|---|
| Production service with an OIDC IdP (Keycloak, Dex, …) | `oauth2` |
| Short-lived script, CI job, manual testing | `token` |
| Workload running inside a Kubernetes pod | `k8s` |
| Service account that holds a private key, not a client secret | JWT bearer (SDK only) |
| Custom token logic (refresh token, device flow, …) | wrap an `oauth2.TokenSource` in `TokenSourceAuthSource`, or implement `AuthSource` directly (SDK only) |

The remaining sections show each flow on the CLI and the SDK side by side.

## OAuth2 client credentials

The default mode. Tokens are obtained from an OIDC token endpoint and
re-fetched transparently when expired by `golang.org/x/oauth2`.

**CLI** — see [CLI.md auth-mode examples](CLI.md#auth-mode-examples) for
the full flag table:

```sh
export LAKEKEEPER_BASE_URL=http://localhost:8181
# LAKEKEEPER_AUTH_MODE=oauth2 is the default — no need to set it
export LAKEKEEPER_TOKEN_URL=http://localhost:30080/realms/iceberg/protocol/openid-connect/token
export LAKEKEEPER_CLIENT_ID=<your-client-id>
export LAKEKEEPER_CLIENT_SECRET=<your-client-secret>
export LAKEKEEPER_SCOPE=lakekeeper
# Optional: a resource indicator (RFC 8707), see below
export LAKEKEEPER_RESOURCE=http://localhost:8181

lkctl whoami        # smoke test
```

Some identity providers bind a token to one resource (RFC 8707) and expect
a `resource` parameter on the token request. `--resource` (or
`LAKEKEEPER_RESOURCE`) sends it on every token request. Its value is the
Lakekeeper server URL, or a token audience URN that the identity provider
defines. An empty value sends nothing. Any other value must be an absolute
URI without a fragment or user information, with a host for `http` and
`https`, or `lkctl` fails before the token request. It applies only to
`--auth-mode=oauth2`; the other modes ignore it with a warning. Identity
providers without resource indicators ignore the parameter.

An identity provider that binds the token puts the resource in its `aud`
claim, often in place of the usual audience. Add the resource to the
audiences the server accepts (`LAKEKEEPER__OPENID_AUDIENCE`, a
comma-separated list), or the server rejects the token. The test realm's
Keycloak binds tokens to `http://localhost:8181` through its
`resource-indicators` feature, and the test server accepts that audience.

**SDK** — see [PACKAGES.md `TokenSourceAuthSource`](PACKAGES.md#tokensourceauthsource--oauth-2-token-sources)
for the sequence diagram and full reference. The umbrella package's
`NewOAuthClientCredentials` is the shortest path:

```go
import "github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper"

c, err := lakekeeper.NewOAuthClientCredentials(ctx,
    "http://localhost:8181",
    "http://localhost:30080/realms/iceberg/protocol/openid-connect/token",
    "<your-client-id>", "<your-client-secret>",
    []string{"lakekeeper"})
```

In the SDK, `WithResource` sends the `resource` parameter (RFC 8707) on
every token request. Its value is the Lakekeeper server URL, or a token
audience URN that the identity provider defines. An empty value sends
nothing. Any other value must be an absolute URI without a fragment or user
information, with a host for `http` and `https`, or construction fails. Identity providers
without resource indicators ignore it.

```go
c, err := lakekeeper.NewOAuthClientCredentials(ctx, baseURL, tokenURL, clientID, clientSecret,
    []string{"lakekeeper"}, lakekeeper.WithResource("<server URL or token audience URN>"))
```

To start from your own `clientcredentials.Config` (extra `EndpointParams`,
an `AuthStyle`), pass it to `client.NewWithClientCredentials`. It copies
the config, never changes it, and fetches the first token. A non-empty
`WithResource` replaces any `resource` already in `EndpointParams`. An
empty one, or none, leaves it there, so it is still sent.

```go
cfg := &clientcredentials.Config{ /* ... */ }
c, err := client.NewWithClientCredentials(ctx, baseURL, cfg,
    client.WithResource("https://lakekeeper.example.com"))
```

`New` and `NewWithAuthSource` send no token requests. They reject a
non-empty `WithResource` rather than ignore it; set `resource` in your own
token source instead.

If you need to pass a pre-built `oauth2.TokenSource` (e.g. for an
auth-code or device-flow source), drop down to the underlying type. It
does not fetch a token at construction; fetch one yourself if you want
configuration errors there. For client credentials,
`client.NewWithClientCredentials` (above) does this for you; by hand it
looks like this:

```go
import (
    "context"

    "golang.org/x/oauth2/clientcredentials"

    "github.com/lakekeeper/go-lakekeeper/pkg/client"
    "github.com/lakekeeper/go-lakekeeper/pkg/core"
)

cfg := &clientcredentials.Config{ /* ... */ }
// The token source keeps this context for every later fetch: it must outlive
// the client. context.WithoutCancel keeps its values without its deadline.
ts := cfg.TokenSource(context.WithoutCancel(ctx))
// Optional: fetch the first token now, so a wrong token URL or wrong
// credentials fail here rather than on the first request.
if _, err := ts.Token(); err != nil {
    return err
}
as := &core.TokenSourceAuthSource{TokenSource: ts}
c, err := client.NewWithAuthSource(ctx, baseURL, as)
```

To send the ID token of the token response instead of the access token,
set `TokenKind: core.TokenKindID`. Lakekeeper checks the ID token's `aud`
claim like an access token's, but an identity provider sets an ID token's
`aud` to the requesting client's ID by default, so Lakekeeper rejects it.
Do one of these:

- Configure the identity provider to add Lakekeeper's audience to the ID
  token, such as a Keycloak audience mapper with "Add to ID token" on. The
  test realm in `tests/keycloak-realm.json` does this for `lakekeeper`.
- Add the client's ID to the audiences Lakekeeper accepts:
  `LAKEKEEPER__OPENID_AUDIENCE` takes a comma-separated list.

For client credentials, pass `core.TokenKindID` to
`core.NewClientCredentialsAuthSource` and add the `openid` scope: it also
refreshes before the ID token expires, and fails at construction when the
response has no ID token. See
[PACKAGES.md](PACKAGES.md#tokensourceauthsource--oauth-2-token-sources).
For the JWT bearer login, see
[Sending the ID token](#sending-the-id-token).

**Timeouts for the token endpoint.** A request that needs a new token
waits for the fetch only until its own context is done, then fails with
that context's error and is not retried. Concurrent requests share one
fetch, which keeps running after they stop waiting; with a caching token
source such as `oauth2.ReuseTokenSource` (which the `core` constructors
use), its token serves later requests. The fetch itself is bounded only by
its HTTP client.

`core.NewClientCredentialsAuthSource` bounds every fetch, the first
included, with a 30 second timeout when its HTTP client has none.
`lkctl` and `lakekeeper.NewOAuthClientCredentials` use it, so they get this
default. A fetch that times out is transient, so the client retries the
request. With the default 4 retries (go-retryablehttp's default; see
`client.WithRetryMax`), a request with no deadline can wait through 5
fetches, about 2.5 minutes plus backoff, before it fails, so give requests
a deadline. For another timeout or transport, pass an HTTP client in the
context. Every fetch uses a copy of it, with the 30 second timeout if it
has no `Timeout`:

```go
ctx = context.WithValue(ctx, oauth2.HTTPClient, &http.Client{Timeout: 10 * time.Second})
as, err := core.NewClientCredentialsAuthSource(ctx, cfg, core.TokenKindAccess)
```

`client.NewWithClientCredentials` (and so
`lakekeeper.NewOAuthClientCredentials`) also sends token requests through
the client given to `client.WithHTTPClient`, so its proxy or private CA
reaches the identity provider too. Like a client in the context, it gets
the 30 second timeout on a copy if it has no `Timeout`. An HTTP client in
the context wins over it.

Token requests follow no redirects, whatever the HTTP client's
`CheckRedirect` says: on a 307 or 308, Go would send the client secret or
the assertion again to the new location, on any host. A token endpoint
that redirects fails the fetch with the redirect's status; set the token
URL to the final location.

**Token expiry.** The token is cached and renewed shortly before it
expires. A token response without `expires_in` (RFC 6749 only recommends
it) expires at the access token's `exp` claim if the access token is a JWT,
or else 5 minutes after the fetch, so the token is renewed even when the
identity provider does not say when it expires.

A token source you build yourself, such as `cfg.TokenSource(ctx)`, has no
default: `golang.org/x/oauth2` uses `http.DefaultClient`, which has no
timeout. Requests still stop waiting at their own context, but a token
endpoint that never answers keeps the fetch open, and every request that
needs a token waits for it until its context is done. Put an HTTP client
with a timeout in the context the token source is built with, as above.

## Static access token

Use when a bearer token is obtained out-of-band (CI secret, manual
impersonation, scripted tests). Renewal is the caller's problem — once
the token expires, requests return 401. For long-running processes, use
OAuth2 instead.

**CLI** — see [CLI.md static-access-token example](CLI.md#auth-mode-examples):

```sh
export LAKEKEEPER_BASE_URL=http://localhost:8181
export LAKEKEEPER_AUTH_MODE=token
export LAKEKEEPER_ACCESS_TOKEN=<your-bearer-token>

lkctl whoami        # smoke test
```

**SDK** — see [PACKAGES.md `AccessTokenAuthSource`](PACKAGES.md#accesstokenauthsource--static-bearer-token):

```go
as := &core.AccessTokenAuthSource{Token: "eyJhbGci..."}
c, err := client.NewWithAuthSource(ctx, baseURL, as)

// Equivalent shorthand:
c, err := client.New(ctx, baseURL, "eyJhbGci...")
```

## Kubernetes service account

For workloads running inside a pod whose projected service-account token
is accepted by the Lakekeeper server. The default token path
(`/var/run/secrets/kubernetes.io/serviceaccount/token`, see
[`pkg/core/auth.go:16`](../pkg/core/auth.go)) covers the standard
projected-volume mount; override only for non-default mounts (e.g.
audience-scoped tokens). **The token file is re-read on every request**, so
the kubelet's hourly rotation is picked up without process restart.

**CLI** — see [CLI.md k8s example](CLI.md#auth-mode-examples):

```sh
export LAKEKEEPER_BASE_URL=http://lakekeeper.lakekeeper.svc:8181
export LAKEKEEPER_AUTH_MODE=k8s
# --k8s-token-path / LAKEKEEPER_K8S_TOKEN_PATH only needed for non-default mounts

lkctl whoami        # smoke test
```

**SDK** — the umbrella's `NewK8sServiceAccount` is the shortest path:

```go
import "github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper"

// Default token path
c, err := lakekeeper.NewK8sServiceAccount(ctx, baseURL, "")

// Custom path (e.g. audience-scoped projected token)
c, err = lakekeeper.NewK8sServiceAccount(ctx, baseURL, "/var/run/secrets/lakekeeper/token")
```

The lower-level shape, when you need to pass extra `client.Option`s or
share an existing `core.AuthSource` across multiple clients:

```go
import (
    "github.com/lakekeeper/go-lakekeeper/pkg/client"
    "github.com/lakekeeper/go-lakekeeper/pkg/core"
)

as := &core.K8sServiceAccountAuthSource{}  // default path
c, err := client.NewWithAuthSource(ctx, baseURL, as)
```

## JWT bearer (service account with a private key)

For a program that runs as a **service account** that holds a private key
instead of a client secret. The program signs an **assertion** with the key
and trades it for a token at the identity provider's token endpoint: the
OAuth 2.0 JWT bearer grant (RFC 7523, section 2.1). The SDK signs a new
assertion whenever the token expires. This login is SDK only: `lkctl` has
no auth mode for it.

This is the JWT bearer authorization grant (RFC 7523, section 2.1). It does
not cover `private_key_jwt` client authentication (section 2.2), where a
client signs a JWT instead of sending its client secret, as Keycloak's
"Signed JWT" client authenticator does.

`core.JWTBearerConfig` ([`pkg/core/jwtbearer.go`](../pkg/core/jwtbearer.go))
holds the inputs. Your identity provider's documentation for its JWT bearer
grant says which value it expects for each one.

**Required inputs.** A missing one fails at construction.

| Field | Fill it with |
|---|---|
| `Key` | The private key, as a `crypto.Signer` (see [Loading the key](#loading-the-key)) |
| `Issuer` | The assertion's `iss` claim: who issued the assertion, as the identity provider knows the owner of the key |
| `Subject` | The assertion's `sub` claim: the service account's identifier at the identity provider |
| `Audience` | The assertion's `aud` claim, a single value: what the identity provider expects there, often its issuer URL or its token URL. The SDK never defaults it to `TokenURL` |
| `TokenURL` | The identity provider's token endpoint. Use `https`: the token request carries the assertion and any client secret. The SDK also accepts `http`, for test stacks and internal networks, as for client credentials |

**Optional inputs.**

| Field | Effect |
|---|---|
| `KeyID` | Sent as the `kid` header, so an identity provider that holds several public keys finds the right one. Leave it empty for one that trusts a single fixed key |
| `Algorithm` | The signing algorithm; empty follows the key (see [Algorithm](#algorithm)) |
| `Lifetime` | How long an assertion is valid, from `iat` to `exp`; default 2 minutes. Lower it to meet an identity provider's maximum. It must be more than 10 seconds, because `iat` lies 10 seconds back, and at most 1 hour; another value is an error |
| `Scopes` | Sent as the `scope` parameter of the token request, never as a claim. For an identity provider that wants a `scope` claim in the assertion too, set `ExtraClaims["scope"]` yourself |
| `ExtraClaims` | More claims for the assertion. A name the SDK sets itself (`iss`, `sub`, `aud`, `jti`, `iat`, `exp`) is an error, as is a value that cannot be encoded as JSON |
| `Resource` | The [resource indicator](#oauth2-client-credentials) (RFC 8707) sent as the `resource` parameter of the token request. It must be an absolute URI without a fragment or user information, as for `client.WithResource`, which replaces it |
| `ClientID`, `ClientSecret` | For an identity provider that also authenticates the client with this grant. They are sent only when `ClientID` is set; without it the token request carries no client authentication at all. With a `ClientSecret` they go as `AuthStyle` says; a `ClientID` alone goes in the form body (`client_id`). A `ClientSecret` without a `ClientID` is an error |
| `AuthStyle` | How `ClientID` and `ClientSecret` are sent: the zero value and `oauth2.AuthStyleInHeader` send HTTP Basic (RFC 6749, section 2.3.1), which every identity provider must accept; `oauth2.AuthStyleInParams` sends them in the form body (`client_id`, `client_secret`) for one that accepts only that. Unlike `golang.org/x/oauth2`, the zero value does not retry with the other style |

### Algorithm

An empty `Algorithm` follows the key:

| Key | Default |
|---|---|
| RSA | `RS256` |
| EC on P-256 | `ES256` |
| EC on P-384 | `ES384` |
| EC on P-521 | `ES512` |

Set `Algorithm` to one of `core.JWTAlgRS256`, `JWTAlgRS384`, `JWTAlgRS512`,
`JWTAlgPS256`, `JWTAlgPS384`, `JWTAlgPS512`, `JWTAlgES256`, `JWTAlgES384`
or `JWTAlgES512` when your identity provider requires a specific one. An
algorithm that does not fit the key, such as `ES256` on an RSA key or on a
P-384 key, fails at construction, before any request. The SDK signs with the
standard library only, through the `crypto.Signer`.

### Loading the key

`core.ParsePrivateKeyPEM` turns PEM text into a `crypto.Signer`. It accepts
an RSA key in PKCS#1 form (`RSA PRIVATE KEY`), an EC key in SEC 1 form
(`EC PRIVATE KEY`) and an RSA or EC key in PKCS#8 form (`PRIVATE KEY`). RSA
keys need at least 2048 bits (RFC 7518, section 3.3), for `Key` too, and EC
keys must be on P-256, P-384 or P-521. It reads the first private key in the
text and skips the blocks before it that hold none, such as the certificate
of a combined certificate and key file. Ed25519 keys and encrypted PEM are
errors.

`Key` takes any `crypto.Signer`, so a key held in a KMS or HSM works
without ever entering the program's memory: the SDK needs only the signer's
`Public` and `Sign` methods.

### Example

`client.NewWithJWTBearer` mirrors `client.NewWithClientCredentials`. It
copies the config deeply (later changes to it have no effect), fetches the
first token, so a wrong token URL or a rejected assertion fails at
construction, and sends the access token.

```go
import (
    "context"
    "os"

    "github.com/lakekeeper/go-lakekeeper/pkg/client"
    "github.com/lakekeeper/go-lakekeeper/pkg/core"
)

pemData, err := os.ReadFile("service-account-key.pem")
if err != nil {
    return err
}
key, err := core.ParsePrivateKeyPEM(pemData)
if err != nil {
    return err
}

cfg := &core.JWTBearerConfig{
    Key:      key,
    Issuer:   "<issuer the identity provider trusts>",
    Subject:  "<service account identifier>",
    Audience: "<audience the identity provider expects>",
    TokenURL: "https://idp.example.com/oauth2/token",
    // Optional: KeyID, Algorithm, Lifetime, Scopes, ExtraClaims,
    // Resource, ClientID, ClientSecret and AuthStyle.
}
c, err := client.NewWithJWTBearer(ctx, baseURL, cfg,
    client.WithResource("<server URL or token audience URN>"))
```

`WithResource` is optional. As with client credentials, it replaces the
config's `Resource`, and a value that is not an absolute URI without a
fragment or user information (with a host for `http` and `https`) fails
construction. `New` and `NewWithAuthSource` still reject it.

### What the SDK sends

- **The assertion.** Its header has `alg`, `typ: JWT` and, when `KeyID` is
  set, `kid`. Its claims are `iss`, `sub`, `aud`, a new unique `jti` for
  every assertion (identity providers that reject replays accept every
  login), `iat`, `exp` and your `ExtraClaims`. `iat` is 10 seconds in the
  past, so an identity provider that allows no clock skew accepts a client
  clock that runs a few seconds ahead. `exp` is `Lifetime` after `iat`, so
  an assertion stays valid for `Lifetime` minus 10 seconds after it is
  signed.
- **The token request.** A form POST to `TokenURL` with `grant_type`
  `urn:ietf:params:oauth:grant-type:jwt-bearer` and the `assertion`, plus
  `scope` when `Scopes` is set, `resource` when the resource indicator is
  set, and client authentication when `ClientID` is set: HTTP Basic with a
  `ClientSecret`, unless `AuthStyle` asks for the form body.
- **Renewal.** The token is cached and renewed shortly before it expires,
  with a new assertion each time. A refresh token in the response is
  ignored. Concurrent requests share one fetch. A token response without
  `expires_in` is handled as for client credentials (see
  [Token expiry](#oauth2-client-credentials)).
- **Errors.** As for client credentials, a token endpoint that answers 429
  or a 5xx other than 501, or that cannot be reached for a reason
  go-retryablehttp's default policy retries, such as a timeout, is a
  transient failure, so the client retries the request. A rejected
  assertion or an untrusted certificate is not.
- **Timeouts and HTTP client.** Every fetch has the 30 second default
  timeout described under
  [Timeouts for the token endpoint](#oauth2-client-credentials), and the
  same rules: an `oauth2.HTTPClient` in the context wins, then the
  `WithHTTPClient` client, so token requests take the same proxy and CA as
  API calls.

### Sending the ID token

`NewWithJWTBearer` always sends the access token. To send the ID token, for
an identity provider whose ID token is the one Lakekeeper accepts, build the
auth source yourself with `core.TokenKindID` and add `openid` to `Scopes`:
without it the response has no ID token and construction fails. It
refreshes before the ID token expires, and the audience rules under
[OAuth2 client credentials](#oauth2-client-credentials) apply to it.

```go
cfg.Scopes = []string{"openid"}
as, err := core.NewJWTBearerAuthSource(ctx, cfg, core.TokenKindID)
if err != nil {
    return err
}
c, err := client.NewWithAuthSource(ctx, baseURL, as)
```

`NewJWTBearerAuthSource` fetches the first token, like
`NewWithJWTBearer`. Its `ctx` bounds that fetch only.

### Chaining into a later flow

`(*core.JWTBearerConfig).TokenSource(ctx)` returns a plain
`oauth2.TokenSource` for this grant. It checks the whole config and returns
every configuration error right away, but it fetches nothing itself: a wrong
token URL shows on the first `Token` call. It is the entry point for
wrapping the grant in another flow, such as a later token exchange login, or
for your own code.

```go
ts, err := cfg.TokenSource(context.WithoutCancel(ctx))
if err != nil {
    return err
}
tok, err := ts.Token()
```

## Bootstrap

Bootstrap is auth-adjacent: until a Lakekeeper server is bootstrapped,
the only operation it accepts is `POST /management/v1/bootstrap`. The
first authenticated principal that calls bootstrap becomes the
server's operator. Both `lkctl` and the SDK can perform this once during
setup — pick whichever surface owns your provisioning flow.

**CLI** — explicit, or auto-bootstrap via the global flag (see
[CLI.md `lkctl server`](CLI.md#lkctl-server)):

```sh
# Explicit one-shot
lkctl server bootstrap --accept-terms-of-use --as-operator

# Or have any command bootstrap-on-first-run
lkctl project list --bootstrap   # equivalent to LAKEKEEPER_BOOTSTRAP=true
```

**SDK** — `client.WithInitialBootstrap` (see
[PACKAGES.md client options](PACKAGES.md#options)):

```go
import (
    managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
    "github.com/lakekeeper/go-lakekeeper/pkg/client"
    "github.com/lakekeeper/go-lakekeeper/pkg/core"
)

c, err := client.NewWithAuthSource(ctx, baseURL, as,
    client.WithInitialBootstrap(
        true,                                       // acceptTermsOfUse
        true,                                       // isOperator
        core.Ptr(managementv1.USERTYPE_APPLICATION), // userType (optional)
    ),
)
```

`acceptTermsOfUse=false` makes the option a no-op. If the server is
already bootstrapped, the option is also a no-op — it's safe to leave
on across restarts.

## Environment variables reference

The CLI honours these variables (names in
[`pkg/common/env.go`](../pkg/common/env.go), defaults in
[`pkg/common/defaults.go`](../pkg/common/defaults.go); K8s token-path
default in [`pkg/core/auth.go`](../pkg/core/auth.go)). The SDK does
**not** read the environment — pass values explicitly to the
constructors, or reuse the same `pkg/common` constants if you want
symmetric behaviour in your own binaries.

| Var | Default | Used by | Notes |
|---|---|---|---|
| `LAKEKEEPER_BASE_URL` | `http://localhost:8181` | CLI | SDK takes baseURL as a `New*` argument |
| `LAKEKEEPER_AUTH_MODE` | `oauth2` | CLI | SDK selects mode by `AuthSource` type |
| `LAKEKEEPER_TOKEN_URL` | _(none)_ | CLI | OAuth2 only |
| `LAKEKEEPER_CLIENT_ID` | _(none)_ | CLI | OAuth2 only |
| `LAKEKEEPER_CLIENT_SECRET` | _(none)_ | CLI | OAuth2 only |
| `LAKEKEEPER_SCOPE` | `lakekeeper` | CLI | OAuth2 only; space-separated |
| `LAKEKEEPER_RESOURCE` | _(none)_ | CLI | OAuth2 only; resource indicator (RFC 8707), empty sends none. SDK: `WithResource` |
| `LAKEKEEPER_ACCESS_TOKEN` | _(none)_ | CLI | Token mode only |
| `LAKEKEEPER_K8S_TOKEN_PATH` | `/var/run/secrets/kubernetes.io/serviceaccount/token` | CLI | K8s mode only |
| `LAKEKEEPER_BOOTSTRAP` | `false` | CLI | Auto-bootstrap on first run |

## See also

- [AUTHORIZATION.md](AUTHORIZATION.md) — once authenticated, how assignments,
  roles, and access checks work
- [PACKAGES.md `pkg/core`](PACKAGES.md#pkgcore) — `AuthSource` interface
  and the three shipped implementations
- [CLI.md](CLI.md) — full `lkctl` command reference
