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
`K8sServiceAccountAuthSource`. `Init` checks each one at
`client.NewWithAuthSource`, so an empty access token or an unreadable
service-account token surfaces there rather than at the first request.
`TokenSourceAuthSource.Init` does not fetch a token, so an interactive
source does not start a login just because a client is created;
`lkctl` and `client.NewWithClientCredentials` (behind
`lakekeeper.NewOAuthClientCredentials`) fetch the first token through
`core.NewClientCredentialsAuthSource`, so a misconfigured token URL still
fails at construction.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="diagrams/authentication-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="diagrams/authentication-light.svg">
  <img alt="Authentication: lkctl picks an auth source by --auth-mode, the umbrella constructors pick one by constructor, and application code can pass any AuthSource; in OAuth2 mode lkctl and the umbrella constructor go through NewWithClientCredentials, which fetches the first token from the identity provider, sending the resource indicator when one is set, and shares the remaining construction steps with NewWithAuthSource; the other paths reach NewWithAuthSource, which applies the options and calls Init once on the OAuth2 client credentials, static access token or Kubernetes service account source, checking only that the OAuth2 token source is set; AuthRoundTripper calls Header on the auth source for every request, the OAuth2 source requesting a new token from the identity provider when none is cached, and sends the Authorization header to the Lakekeeper server; if WithInitialBootstrap is set, construction calls Server.Info and then Bootstrap" src="diagrams/authentication-light.svg">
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
- **`NewWithAuthSource`**: `client.NewWithAuthSource`, the constructor the
  other paths end in. It applies the options, calls `Init`, wires
  `AuthRoundTripper` and, if asked, runs the bootstrap.
- **Resource indicator**: the optional `resource` parameter (RFC 8707) on
  every token request, set with `--resource` in `lkctl` or `WithResource`
  in the SDK. Its value is the Lakekeeper server URL, or a token audience
  URN that the identity provider defines.
- **`Init`**: the auth source's one-time check during construction. An
  error fails the constructor with `init auth source: …`. It never fetches
  an OAuth2 token.
- **`Header`**: the auth source's method that returns the `Authorization`
  header. `AuthRoundTripper` calls it on every request, retries included.
- **OAuth2 client credentials**, **static access token** and **Kubernetes
  service account**: the three auth sources, described in the sections
  below.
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
context. A client with a `Timeout` is used unchanged for every fetch; one
without gets the 30 second timeout on a copy:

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
