# Package Reference

Every Go package in `go-lakekeeper` — its purpose, key types, and how the
packages depend on each other. Complements [GENERATION.md](GENERATION.md)
(which covers the generated/manual split) and [ARCHITECTURE.md](ARCHITECTURE.md)
(which covers the request lifecycle).

## Package Layers

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="diagrams/package-layers-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="diagrams/package-layers-light.svg">
  <img alt="Package layers: application code imports the umbrella package, which re-exports the permissions helpers, the storage helpers and the resource façades; lkctl imports the permissions helpers, the storage helpers and the resource façades, its only way to the API, and forbidigo forbids it the escape hatch; the resource façades call the generated SDK's services and use AuthSource and AuthRoundTripper from core; the escape hatch embeds the generated SDK's APIClient; the generated SDK sends HTTPS requests to the Management API" src="diagrams/package-layers-light.svg">
</picture>

Explorable version: [`diagrams/package-layers.html`](diagrams/package-layers.html)
(GitHub shows its source: download or clone and open it locally). See the
[diagram index](diagrams/README.md) for the other diagrams.

The diagram draws the imports that show where code belongs, not every
import. Not drawn: the umbrella package also imports `pkg/core` and the
generated SDK; `lkctl` also imports `pkg/core`, the generated SDK's model
types, `pkg/common` and `pkg/version`; `pkg/client` also imports
`pkg/version` and `apache/iceberg-go`; and the storage helpers import the
generated SDK. The permissions helpers import nothing else from this
module. The generated SDK and `pkg/core` import nothing from it either.

The diagram uses the terms application code, `lkctl`, umbrella package,
resource façade, generated SDK, escape hatch and Management API as defined
under [ARCHITECTURE.md System Context](ARCHITECTURE.md#system-context),
and these:

- **Permissions helpers**: [`pkg/permissions`](#pkgpermissions), which
  builds and reads the generated assignment types generically.
- **Storage helpers**: [`pkg/storage/profile`](#pkgstorageprofile) and
  [`pkg/storage/credential`](#pkgstoragecredential), builders for the
  generated storage profile and credential types.
- **Core**: [`pkg/core`](#pkgcore), the auth sources, `AuthRoundTripper`
  and the per-request helpers.
- **forbidigo rule**: the `forbidigo` linter settings in
  [`.golangci.yml`](../.golangci.yml). For `cmd/` only, they reject
  references to `Client.APIClient`, the `Client.<Name>API` fields,
  `managementv1.NewAPIClient`, `managementv1.APIClient` and the
  `*APIService` types. `lkctl` may still use the generated model types.
  When `lkctl` needs an operation that has no façade, add the façade
  method in `pkg/client` first.

---

## Building requests

Most request types are constructed through a generator-emitted
`New<Resource>Request` constructor that takes only the spec-required fields
positionally, plus `Set<Field>(value)` mutators for everything else:

```go
req := managementv1.NewCreateWarehouseRequest(sp, "main")  // required: profile, name
req.SetStorageCredential(sc)                               // optional
```

This is mildly more verbose than the AWS SDK's struct-literal idiom
(`&ec2.RunInstancesInput{...}`). The trade-off is that the `Set*` mutators
take plain values and hide the wrapper each optional field needs:

- Optional fields are pointers (`*string`, `*bool`, …); `req.SetX(v)` stores
  `&v`.
- Optional fields the spec marks nullable (e.g. `Description` on
  `CreateRoleRequest`) are `NullableX` wrappers with three states:
  - `req.SetDescription("x")` sends the value;
  - `req.SetDescriptionNil()` sends an explicit `null`;
  - leaving it unset (or `req.UnsetDescription()`) omits the field.

  Read them back with `.Get()`, which returns `nil` for both null and unset.

Struct literals work too, but you wrap each field yourself:
`managementv1.PtrString("x")` for a pointer field,
`*managementv1.NewNullableString(managementv1.PtrString("x"))` for a nullable
one. The setters are the recommended idiom for that reason.

For request types whose only required input is the body itself
(`SetProtectionRequest`, `RenameWarehouseRequest`, …), the umbrella's
`New<Resource>Request` is a simple value constructor with no setters
afterwards.

---

## `pkg/lakekeeper` (umbrella)

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper`

Convenience umbrella that re-exports the most-used types and constructors
from `pkg/client`, `pkg/storage/{profile,credential}`, `pkg/permissions`,
and a curated subset of `pkg/apis/management/v1`. The goal is a single
import for the common call site:

```go
import "github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper"

c, err := lakekeeper.New(ctx, baseURL, token)
sp := lakekeeper.NewS3Profile("bucket", "us-east-1",
    lakekeeper.WithS3Endpoint("http://minio:9000"))
sc := lakekeeper.NewS3AccessKey("ak", "sk")

req := lakekeeper.NewCreateWarehouseRequest(sp, "main")
req.SetStorageCredential(sc)

wh, err := c.Warehouses.Create(ctx, req, lakekeeper.WithProject(projectID))
```

What it re-exports:
- `Client`, `Option`, every constructor and client option from
  [`pkg/client`](#pkgclient) except `NewWithJWTBearer`, `APIError` and
  `WrapAPIError`, plus two convenience constructors of its own
  (`NewOAuthClientCredentials`, `NewK8sServiceAccount`). `NewWithJWTBearer` is
  the one exception: with this many inputs a positional umbrella constructor
  adds nothing over filling a `core.JWTBearerConfig`, so call
  `client.NewWithJWTBearer` directly.
- `CallOption`, `WithProject`, `WithBreakGlass`, and the façade `…Options`
  types (`ListWarehousesOptions`, `PredefinedPoliciesOptions`, …).
- `Capabilities`, `Edition`, `AuthzBackend`, `Queue`, `ErrUnsupported`,
  `UnsupportedError`, `UnsupportedReason`, `VersionRange` and
  `SupportedVersions`, and their constants (`EditionLakekeeperPlus`,
  `AuthzBackendCedar`, `QueueOptimize`, `ReasonNotLakekeeperPlus`, …).
- All storage profile, delete profile and credential builders from
  `pkg/storage/{profile,credential}`, their read-side accessors
  (`AsS3Profile`, `AsSoftDeleteProfile`, `AsS3AccessKey`, …), and the
  profiles' discriminator constants (`StorageProfileTypeS3`,
  `DeleteProfileTypeSoft`, …).
- Permission helpers (`PrincipalSet`, `BuildAssignment`,
  `BuildAssignmentSet`, `DescribeAssignment`) and the principal constants
  (`PrincipalUser`, `PrincipalTypeUser`, …).
- Common request and response types — `Warehouse`, `Project`, `Role`,
  `User`, `CreateWarehouseRequest`, `*Assignment` family, etc. — as
  identity-preserving aliases. Values flow between the umbrella and the
  underlying `managementv1` import without conversion.

What it does **not** re-export:
- The full Management API surface. Reach for `managementv1`
  when you need a less-common type.
- Generated enum constants. Use `managementv1.<ENUM>_<VALUE>` directly
  (`managementv1.WAREHOUSESTATUS_ACTIVE`, `managementv1.S3FLAVOR_AWS`);
  an alias would only add a second name for the same value.

The umbrella is a thin file (~400 LoC) that runs `go vet` clean. Apart
from the two convenience constructors (`NewK8sServiceAccount` builds an
`AuthSource` and calls `NewWithAuthSource`; `NewOAuthClientCredentials`
builds a `clientcredentials.Config` and calls `NewWithClientCredentials`,
which fetches the first token, so bad credentials fail at construction),
it provides no behaviour of its own: every symbol resolves through
`type X = …` aliases, `const X = …` or
`var X = …` function-value references.

---

## `pkg/client`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/client`

The top-level facade and the public SDK interface. `Client` carries the
resource façades (`Warehouses`, `Projects`, `Roles`, `Users`, `Server`,
`Permissions`, `Cedar`), auth wiring (via `core.AuthSource` and a custom
`http.RoundTripper`), optional retry behaviour, optional bootstrap on
construction, and a `CatalogV1` helper that delegates to
`apache/iceberg-go`. It also embeds the generated
`*managementv1.APIClient` as the escape hatch, so each generated service
handle is reachable as a public field directly on `Client`.

### Constructors

```go
// Static OAuth bearer token.
client, err := client.New(ctx, baseURL, token, options...)

// Pluggable auth via AuthSource.
client, err := client.NewWithAuthSource(ctx, baseURL, authSource, options...)

// OAuth 2.0 client credentials; fetches the first token.
client, err := client.NewWithClientCredentials(ctx, baseURL, cfg, options...)

// OAuth 2.0 JWT bearer grant for a service account with a private key;
// fetches the first token.
client, err := client.NewWithJWTBearer(ctx, baseURL, jwtCfg, options...)
```

`AuthSource.Init` is invoked **once during construction** — no lazy
initialisation on the first request.

`NewWithClientCredentials` takes a `*clientcredentials.Config`, copies it
deeply (it never changes the caller's, and later changes to the caller's
have no effect), and fetches the first token through
`core.NewClientCredentialsAuthSource`, so a wrong token URL or wrong
credentials fail at construction. It checks the base URL and options
first. With `WithResource`, the copy's `EndpointParams` carry `resource`.

`NewWithJWTBearer` takes a `*core.JWTBearerConfig`, copies it deeply (the
signer in `Key` stays shared), and fetches the first token through
`core.NewJWTBearerAuthSource`, so a wrong token URL or a rejected assertion
fails at construction. It always sends the access token. With
`WithResource`, the copy's `Resource` is replaced. See
[JWT bearer](#jwtbearerconfig--jwt-bearer-login).

`baseURL` is the server root (`https://host`). A trailing `/management/v1`
(with or without a trailing slash) is trimmed, because the generated client
prepends it to every path; `BaseURL()` returns the trimmed root, and
`CatalogV1` derives `/catalog` from it.

### Resource façades (one-call ergonomic surface)

For the common case — single-body request, single-response result — reach
for the resource façades on `*Client`. Each one compresses the generator's
three-call fluent pattern (`c.WarehouseAPI.X(ctx).Body(*req).Execute()`)
into a single method call returning `(value, error)` instead of the
generator's `(value, *http.Response, error)` triple.

| Field | Purpose |
|---|---|
| `c.Warehouses` | Create and List (project-scoped); Get / Rename / Activate / Deactivate / SetProtection / UpdateDeleteProfile / Statistics / Delete (by warehouse id) |
| `c.Projects` | Create / Get / Delete / List / Rename (Get and Rename act on the `WithProject` project, else the server's default project; Delete requires `WithProject`) |
| `c.Roles` | Create / Get / Delete / List / Update / Search (project-scoped; `List` takes `client.ListRolesOptions` for paging) |
| `c.Users` | Create / Get / Delete / List (paged, server-side name filter) / Update / Whoami / Search / Actions; not project-scoped. Roles / TransitiveRoles (paged, take `client.ListUserRolesOptions`) list the user's role assignments and are project-scoped |
| `c.Server` | Info / Bootstrap / BootstrapIfNeeded (both take `*managementv1.BootstrapRequest`; BootstrapIfNeeded skips a bootstrapped server); not project-scoped. `WithInitialBootstrap` calls BootstrapIfNeeded |
| `c.Permissions` | Access / Assignments / Grant / Revoke, per resource kind: `.Warehouses`, `.Roles`, `.Projects` (project-scoped), `.Server` |
| `c.Cedar` | Schema; ListProjectPolicies / GetProjectPolicy / ApplyProjectPolicies (`WithProject`); ListWarehousePolicies / GetWarehousePolicy / ApplyWarehousePolicies; BreakGlassStatus (`WithProject`, sent as the `project-id` query parameter); PolicySources / EntitySources; ListServerPolicies (takes the generated `ListCedarPoliciesQuery`, paged); ResolveEntities (no `WithProject`: the spec gives it no `x-project-id` header). List and Apply accept `WithBreakGlass`. Predefined policies: List / Set / Reset ProjectPredefinedPolicies (`WithProject`) and List / Set / Reset WarehousePredefinedPolicies; List and Set take `*client.PredefinedPoliciesOptions` (`IncludePolicy`) and accept `WithBreakGlass`, Set takes `[]managementv1.PredefinedPolicyChange`. Lakekeeper+ with the Cedar authorization backend; see [Capabilities and `ErrUnsupported`](#capabilities-and-errunsupported) |
| `c.TaskQueues` | `<Queue>Config` / `Set<Queue>Config` per task queue: TabularPurge, SoftDeletion (by warehouse id), TaskLogCleanup (project-scoped); ExpireSnapshots, Optimize, RemoveOrphanFiles (by warehouse id; Lakekeeper+ running the queue). `Schedule<Queue>` for those three (by warehouse id; take the generated `Schedule…TaskRequest`, return `ScheduleTaskResponse`). See [Task-queue configuration](#task-queue-configuration) |

```go
wh, err := c.Warehouses.Get(ctx, id)                // façade — one call
wh, _, err := c.WarehouseAPI.GetWarehouse(ctx, id). // generator — full control
    Execute()
```

**Coverage.** The façades cover every operation `lkctl` uses on
warehouses, projects, roles, users, and the server, plus access,
assignments, grant, and revoke for warehouse, role, project, and server
permissions. `lkctl` commands call only the façades. Not covered, and
reachable only through the [embedded generated
services](#escape-hatch-embedded-generated-services): tags, task listing and control, grants,
authorization checks, namespace and tabular protections, warehouse managed
access, and the less common warehouse operations (storage credential and
profile updates, undrop, tabular search, …). For those, custom request
options, or the raw `*http.Response`, use the escape hatch.

### Façade conventions

- **Entities and request bodies** are the generated `managementv1` models.
  Read fields through their `GetX()` accessors.
- **Query parameters** are the only façade-owned types: one
  `<Operation>Options` struct per list or query operation (for example
  `client.ListWarehousesOptions`, `client.GetWarehouseStatisticsOptions`),
  passed as a pointer. `nil` or a zero field sends nothing for that
  parameter.
- **List results** are the generated list response; page with its
  `GetNextPageToken()` accessor.
- [Project scoping](ARCHITECTURE.md#project-scoping) is a trailing `...client.CallOption`;
  `client.WithProject(id)` sends `x-project-id`, omitting it lets the
  server apply its default project, and `WithProject("")` fails with
  `client.ErrEmptyProjectID`. The destructive project-level calls
  (`Projects.Delete`, `Permissions.Projects.Grant` / `Revoke`) require
  the option and fail with `client.ErrProjectRequired` without it. See
  [ARCHITECTURE.md](ARCHITECTURE.md#project-scoping).
- **Break-glass** is the call option `client.WithBreakGlass(reason)`, sent
  as `x-break-glass`. Only the operations whose spec accepts that header
  take it (listing and applying Cedar scope policies, listing and setting
  predefined Cedar policies). A call option an
  operation cannot send (`WithBreakGlass` elsewhere, `WithProject` on a
  warehouse-scoped Cedar operation) fails with
  `client.ErrCallOptionNotAccepted` before any request, and
  `WithBreakGlass("")` with `client.ErrEmptyBreakGlassReason`.

```go
resp, err := c.Warehouses.List(ctx,
    &client.ListWarehousesOptions{Status: []managementv1.WarehouseStatus{managementv1.WAREHOUSESTATUS_ACTIVE}},
    client.WithProject(projectID))

stats, err := c.Warehouses.Statistics(ctx, warehouseID,
    &client.GetWarehouseStatisticsOptions{PageSize: 50, PageToken: token})
next := stats.GetNextPageToken() // "" on the last page

users, err := c.Users.List(ctx,
    &client.ListUserOptions{Name: "peter", PageSize: 50, PageToken: token})
```

### Permissions façade

`c.Permissions` holds one sub-façade per resource kind (`Warehouses`,
`Roles`, `Projects`, `Server`). Each has the same four methods, taking the
resource id and the resource's generated types:

| Method | Request | Returns |
|---|---|---|
| `Access(ctx, id, *<Op>Options)` | allowed actions; options name another principal (`PrincipalUser` / `PrincipalRole`) | generated access response |
| `Assignments(ctx, id, *<Op>Options)` | assignments; options filter by `Relations` | generated assignments response |
| `Grant(ctx, id, []<Resource>Assignment)` | the update request's `writes` | `error` |
| `Revoke(ctx, id, []<Resource>Assignment)` | the update request's `deletes` | `error` |

Grant and Revoke build the update request themselves and reject an empty
slice before any request is sent. Pass what
[`permissions.BuildAssignmentSet`](#pkgpermissions) builds. Warehouse and
role ids select their project, so these methods take no
`client.CallOption`.

`Projects` and `Server` have no `id` argument. `Projects` methods name
the project with a trailing `client.WithProject(id)`. Without it,
`Access` and `Assignments` use the server's default project, while
`Grant` and `Revoke` fail with `client.ErrProjectRequired`. The server is
a single resource and is not project-scoped.

```go
err := c.Permissions.Projects.Grant(ctx, projectSet, client.WithProject(projectID))
resp, err := c.Permissions.Server.Assignments(ctx,
    &client.GetServerAssignmentsOptions{Relations: []managementv1.ServerRelation{managementv1.SERVERRELATION_ADMIN}})
```

```go
set, err := permissions.BuildAssignmentSet[managementv1.WarehouseAssignment](
    []string{"select"}, permissions.PrincipalSet{Roles: []string{roleID}})
if err != nil {
    return err
}
if err := c.Permissions.Warehouses.Grant(ctx, warehouseID, set); err != nil {
    return err
}
access, err := c.Permissions.Warehouses.Access(ctx, warehouseID,
    &client.GetWarehouseAccessByIDOptions{PrincipalRole: roleID})
```

`Roles.Access` reads the role's authorizer actions
(`GetAuthorizerRoleActions`); `Warehouses.Access`, `Projects.Access`, and
`Server.Access` read the deprecated-upstream `/access` endpoints
(`GetWarehouseAccessById`, `GetProjectAccess`, `GetServerAccess`). They
return the action sets `lkctl` already printed, so its output is
unchanged. `Projects` uses the header variants of the project endpoints,
not the `…ById` path variants.

### Errors

When the server answers with an error status, every façade returns a
`*client.APIError`:

| Field | Meaning |
|---|---|
| `StatusCode` | HTTP status code; `0` when unknown (no response was available) |
| `Body` | Full raw response body; `Error()` includes it truncated to 1 KiB |
| `Model` | Decoded `*managementv1.ErrorModel` (code, message, type); `nil` when the body does not parse |

`APIError` unwraps to the generated `*managementv1.GenericOpenAPIError`,
so `errors.As` reaches either type. Compare `StatusCode` to tell
not-found from forbidden from conflict; there are no `IsNotFound`-style
helpers. Transport failures and context cancellation are not `APIError`s;
they come back wrapped with `%w`, so `errors.Is(err, context.Canceled)`
works.

A façade method that returns an entity never returns `(nil, nil)`: a
success status with an empty body fails with `client.ErrEmptyResponse`.

`client.WrapAPIError(op, err, resp)` is the one constructor. Callers of
the embedded generated services use it to get the same error the façades
return:

```go
out, resp, err := c.TasksAPI.ListTasks(ctx, warehouseID).Execute()
if err != nil {
    return client.WrapAPIError("list tasks", err, resp)
}
```

`resp` may be `nil`; the status is then unknown.

### Capabilities and `ErrUnsupported`

`c.Capabilities(ctx)` returns a `*client.Capabilities`: the server's
edition (`client.EditionLakekeeper` or `client.EditionLakekeeperPlus`),
Lakekeeper version, Lakekeeper+ version (empty on Lakekeeper),
authorization backend and task queues. It is fetched once per client and
cached. [ARCHITECTURE.md](ARCHITECTURE.md#editions-and-capabilities)
describes editions, capabilities and the lazy diagnosis.

A façade call that the server rejects with 404 or 405 returns an `*client.UnsupportedError` when the capabilities explain
why, and the original `*APIError` otherwise:

| Field | Meaning |
|---|---|
| `Feature` | What the operation belongs to, for example `"Cedar"` |
| `Reason` | `client.ReasonNotLakekeeperPlus` (`not-lakekeeper-plus`), `client.ReasonAuthzBackend` (`authz-backend`), `client.ReasonQueueNotConfigured` (`queue-not-configured`) or `client.ReasonServerTooOld` (`server-too-old`) |
| `Server` | The server's `Capabilities` |
| `APIError` | The server's original answer; not unwrapped, so `errors.As(err, &apiErr)` does not match. Nil when the server answered with success: a Lakekeeper+ queue configuration read with nothing set, from a server without that queue |

```go
schema, err := c.Cedar.Schema(ctx)
var unsupported *client.UnsupportedError
switch {
case errors.As(err, &unsupported):
    // e.g. "get cedar schema: requires Lakekeeper+; server is Lakekeeper 0.15.1"
    log.Printf("skipping %s: %s", unsupported.Feature, unsupported.Reason)
case err != nil:
    return err
}
```

`errors.Is(err, client.ErrUnsupported)` matches every `UnsupportedError`.

**Supported versions.** `client.SupportedVersions(edition)` returns the
`client.VersionRange` the SDK supports for an edition: the minor of that
edition's spec release and the minor before it (`String()`:
`"Lakekeeper 0.14.x and 0.15.x"`). `caps.InSupportedVersions()` checks one
server; the SDK never refuses a call because of it.
`c.CachedCapabilities()` returns the capabilities an earlier server info
fetch read (`Server.Info`, `WithInitialBootstrap`, `Capabilities` or a
diagnosis), and false when none has, so a tool can warn without a request
of its own. See
[ARCHITECTURE.md](ARCHITECTURE.md#supported-versions).

**Diagnosing a new façade.** What an operation needs is declared once, as a
`requirement` value next to the façade type: `cedarRequirement` in
`pkg/client/cedar.go` (Lakekeeper+ and the `cedar` backend), or the shared
`lakekeeperRequirement` (a server recent enough for the Lakekeeper spec)
for the Lakekeeper façades. The façade holds a `gate`, the client's
capability cache with that requirement, set when `client.New` builds it,
and finishes every call through `gatedResult` (a call with a result) or
`gatedError` (one without), which wrap the error and diagnose it:

```go
out, resp, err := c.api.GetCedarSchema(ctx).Execute()
return gatedResult(ctx, c.gate, op, out, resp, err)
```

A requirement can also name a task queue (`queue`); the Lakekeeper+ queue
façades build theirs with `plusQueueRequirement(queue)` in
`pkg/client/task_queues.go`.

### Task-queue configuration

`c.TaskQueues` reads and sets the configuration of every task queue the
same way. Each getter returns the generated `Get…QueueConfig` (heartbeat
setting and `QueueConfig`); each setter takes the generated
`Set…QueueConfig` and replaces the stored configuration with it.

A setter sends the request as given, and an unset field in the queue
configuration stays unset on the server, so the warehouse keeps inheriting
the server default. Build the configuration from its zero value and set
only the fields you mean; the generated `New…` constructors of some queue
configurations set defaults explicitly.

```go
cfg := managementv1.ExpireSnapshotsQueueConfig{}
cfg.SetMaxSnapshotAgeMs(7 * 24 * time.Hour.Milliseconds())
err := c.TaskQueues.SetExpireSnapshotsConfig(ctx, warehouseID,
    &managementv1.SetExpireSnapshotsQueueConfig{QueueConfig: cfg})
```

Each queue has a `client.Queue` constant (`QueueTabularPurge`,
`QueueSoftDeletion`, `QueueTaskLogCleanup`, `QueueExpireSnapshots`,
`QueueOptimize`, `QueueRemoveOrphanFiles`), its name in the server info's
`queues`. The Lakekeeper+ queues are capability-gated: on Lakekeeper they fail
with `not-lakekeeper-plus`, and on a Lakekeeper+ server whose `queues`
lack the queue with `queue-not-configured`. The Lakekeeper queues are
diagnosed like the other Lakekeeper façades, with `server-too-old` only.

`ScheduleExpireSnapshots`, `ScheduleOptimize` and `ScheduleRemoveOrphanFiles`
schedule a task of their queue for one entity of a warehouse and return
the task id. They are gated like the queue's configuration; a missing
warehouse or entity stays a not-found `*APIError`. Optimize steps are the
`managementv1.OptimizeStep` constants:

```go
req := managementv1.NewScheduleOptimizeTaskRequest(
    managementv1.WarehouseTaskEntityIdTableAsWarehouseTaskEntityId(
        managementv1.NewWarehouseTaskEntityIdTable(tableID, "table")))
req.SetPayload(managementv1.ScheduleOptimizeTaskRequestPayload{
    Steps: []managementv1.OptimizeStep{managementv1.OPTIMIZESTEP_COMPACTION},
})
task, err := c.TaskQueues.ScheduleOptimize(ctx, warehouseID, req)
```

### Escape hatch: embedded generated services

`Client` embeds the generated `*managementv1.APIClient`, so every generated
service is exposed as a field on `*Client`, with the generator's fluent
builders and its `(value, *http.Response, error)` result:

| Field | Purpose |
|---|---|
| `c.ServerAPI` | Server info, bootstrap |
| `c.ProjectAPI` | Projects |
| `c.UserAPI` | Users |
| `c.RoleAPI` | Roles |
| `c.WarehouseAPI` | Warehouses, namespaces, tabular protections |
| `c.PermissionsOpenfgaAPI` | Assignments and access checks |
| `c.AuthorizationAPI` | Authorization metadata and action checks |
| `c.GrantAPI` | Grants |
| `c.TagAPI` | Tags |
| `c.TasksAPI` | Background task introspection |

On a project-scoped endpoint, name the project with the builder's
`XProjectId(id)` (the `x-project-id` header) and leave the deprecated
`ProjectId(id)` query builder and `project-id` body field unset; see
[ARCHITECTURE.md](ARCHITECTURE.md#project-scoping). Wrap errors with
[`client.WrapAPIError`](#errors) to get the façades' error type.

### Catalog helper

```go
catalog, err := client.CatalogV1(ctx, projectID, warehouse, opts...)
```

Returns an `*apache/iceberg-go/catalog/rest.Catalog` configured with the
`/catalog` URL and `<projectID>/<warehouse>` as its warehouse location. It
authenticates with the client's auth source, asking it for the header on
every request, so a long-lived catalog keeps working after a token expires;
a `rest.WithAuthManager` in `opts` replaces that. While the client has an
auth source, `rest.WithOAuthToken` and `rest.WithCredential` in `opts` have
no effect: iceberg-go uses them only when no auth manager is set. If the client was
built with `WithHTTPClient`, the catalog uses the same base transport (only
the transport; `Timeout`, `CheckRedirect` and `Jar` stay with the
Management API client). Transport options in `opts` take precedence:
`rest.WithCustomTransport` and `rest.WithTransportFactory` replace it, and
`rest.WithTLSConfig` applies to a clone of it.

### Options

| Option | Effect |
|---|---|
| `WithUserAgent(ua)` | Override the `User-Agent` header (default: `go-lakekeeper/<version>`) |
| `WithResource(r)` | `NewWithClientCredentials` and `NewWithJWTBearer` send `r` as the `resource` parameter (RFC 8707 resource indicator) on every token request: the server URL or a token audience URN the identity provider defines. Replaces any `resource` in the client credentials config's `EndpointParams` or the JWT bearer config's `Resource`. Empty adds none and leaves a `resource` already in `EndpointParams` (a no-op); any other `r` must be an absolute URI without a fragment or user information, with a host for `http` and `https`, or construction fails. Identity providers without resource indicators ignore it. `New` and `NewWithAuthSource` build no token requests and fail construction on a non-empty `r` |
| `WithHTTPClient(hc)` | Build on `hc`: its `Transport` (nil → `http.DefaultTransport`) sits under the auth and retry layers; `Timeout`, `CheckRedirect` and `Jar` carry over. `hc` is copied, never mutated. Also used by `WithInitialBootstrap` and by the token requests of `NewWithClientCredentials` and `NewWithJWTBearer`, `Jar` and `CheckRedirect` included (a copy with a 30 second `Timeout` if `hc` has none; an `oauth2.HTTPClient` in `ctx` wins); `CatalogV1` uses its transport (see [Catalog helper](#catalog-helper)). For a private CA, `InsecureSkipVerify`, a proxy, or timeouts. `nil` fails construction |
| `WithoutRetries()` | Disable the retry layer entirely |
| `WithRetryMax(n)` | Override the maximum retry count |
| `WithRetryWait(min, max)` | Override the backoff window |
| `WithCheckRetry(fn)` | Replace the retry predicate. The default is `retryablehttp.DefaultRetryPolicy`, except that a request whose auth source failed (`*core.AuthSourceError`) is retried only when `AuthSourceError.Transient` reports it; `fn` replaces that handling too |
| `WithBackoff(fn)` | Replace `retryablehttp`'s backoff algorithm |
| `WithErrorHandler(fn)` | Replace `retryablehttp`'s error handler |
| `WithInitialBootstrap(acceptTermsOfUse, isOperator, userType)` | Auto-bootstrap on first construction if the server is not yet bootstrapped. No-op when `acceptTermsOfUse` is false |

---

## `pkg/core`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/core`

Low-level HTTP primitives. Imports nothing else from this module; sits at
the dependency root alongside the generated client.

### Authentication

For a flow-by-flow guide that pairs each implementation below with the
equivalent `lkctl` setup, see [AUTHENTICATION.md](AUTHENTICATION.md).

`AuthSource` is the pluggable auth interface — any credential mechanism can
be swapped without changing application code.

```go
type AuthSource interface {
    Init(context.Context) error
    Header(context.Context) (key, value string, err error)
    GetToken(context.Context) (string, error)
}
```

| Method | Called | Purpose |
|---|---|---|
| `Init` | Once, during construction (`client.NewWithAuthSource`, `client.NewWithClientCredentials` or `client.NewWithJWTBearer`) | One-time check — e.g. that a file is readable; must not start a login |
| `Header` | Every request, by `AuthRoundTripper` | Returns the `Authorization` header key+value to inject |
| `GetToken` | On demand | Returns the raw token that `Header` sends |

Three implementations ship in the package. Client credentials and [JWT bearer](#jwtbearerconfig--jwt-bearer-login) both build a `TokenSourceAuthSource`.

`Init` checks each implementation during construction: an
empty access token or an unreadable service-account file surfaces there rather
than as a deferred 401 on the first API call. `TokenSourceAuthSource.Init`
does not fetch a token (see below).

#### `TokenSourceAuthSource` — OAuth 2 token sources

The most common production choice, and where new login flows plug in.
Wraps any `golang.org/x/oauth2.TokenSource`; the standard client
credentials one (`clientcredentials.Config.TokenSource`, an
`oauth2.ReuseTokenSource`) caches the token and renews it shortly before
expiry. `OAuthClientCredentialsAuthSource` is its former name, kept as a
deprecated alias.

The umbrella's `lakekeeper.NewOAuthClientCredentials` is the shortest
construction path:

```go
import "github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper"

c, err := lakekeeper.NewOAuthClientCredentials(ctx,
    "https://lakekeeper.example.com",
    "https://keycloak.example.com/realms/iceberg/protocol/openid-connect/token",
    "my-client", "my-secret",
    []string{"lakekeeper"})
```

Add `lakekeeper.WithResource("<server URL or token audience URN>")` to ask
an identity provider that binds tokens to a resource (RFC 8707) for a token
for this server. To start from your own `clientcredentials.Config`, use
`client.NewWithClientCredentials` (see [Constructors](#constructors)).

The lower-level shape, when you need to pass a pre-built `oauth2.TokenSource`
(auth-code, device flow, refresh-only):

```go
import (
    "context"

    "golang.org/x/oauth2/clientcredentials"

    "github.com/lakekeeper/go-lakekeeper/pkg/client"
    "github.com/lakekeeper/go-lakekeeper/pkg/core"
)

cfg := &clientcredentials.Config{ /* … */ }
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

`Init` only checks that a token source is set; it does not fetch a token,
so an interactive source (a browser login, say) does not start a login
just because a client is created. `core.NewClientCredentialsAuthSource`
builds a client-credentials `TokenSourceAuthSource` and fetches its first
token, so a wrong token URL or wrong credentials still fail at
construction; `client.NewWithClientCredentials` (and so
`lakekeeper.NewOAuthClientCredentials`) and `lkctl` use it.
Its `ctx` bounds that first fetch only: later fetches keep the context's
values (such as an HTTP client set with `oauth2.HTTPClient`) but not its
deadline or cancellation, so the client keeps working after `ctx` ends.
Every fetch, the first included, has a timeout: an `*http.Client` set
with `oauth2.HTTPClient` is used unchanged if it has a `Timeout` and gets a
30 second one on a copy if not; without one, fetches use a client with a
30 second timeout.
`client.NewWithClientCredentials` sets the `WithHTTPClient` client there
when `ctx` has none. A token source you build yourself has no such default (see
[AUTHENTICATION.md](AUTHENTICATION.md#oauth2-client-credentials)).
`Header` asks the token
source for a token on every request. With the
standard client credentials token source, `golang.org/x/oauth2` returns
the cached token until it is about 10 seconds from expiry, then sends a
new `grant_type=client_credentials` request with the client ID and secret
to the identity provider's token endpoint and caches the result. The [authentication diagram](AUTHENTICATION.md#overview) shows
where this happens in a request.

When the token source must fetch, `Header` and `GetToken` wait only until
their `ctx` is done, then return its error, which is not transient, so the
client does not retry the request. Concurrent callers share one fetch
(`golang.org/x/sync/singleflight`); it keeps running after they stop
waiting, and with a caching token source such as `oauth2.ReuseTokenSource`
(which this package's constructors use), its result serves later
callers. `AuthRoundTripper` passes the request's context, and so does the
catalog's auth manager, so every
Management API and catalog request stops waiting at its own context. Use
a `TokenSourceAuthSource` by pointer; do not copy it after first use.

The header always uses the `Bearer` scheme: token exchange (RFC 8693)
returns `token_type` `N_A` for tokens that are not access tokens, and
Lakekeeper accepts only `Bearer`. An access token whose `token_type` is
neither `Bearer` (in any case), `N_A` nor empty, such as a DPoP-bound
token, is an error rather than a request the server would reject. The
`token_type` describes the access token, so it does not matter when the
ID token is sent.

**Which token is sent.** `TokenKind` selects the token from the token
response: `core.TokenKindAccess` (the default) or `core.TokenKindID`, for identity
providers that issue the token Lakekeeper should accept as an ID token.
`Header` and `GetToken` always return the same one. Lakekeeper checks the
ID token's `aud` claim like an access token's: it must name an audience
the server accepts (`LAKEKEEPER__OPENID_AUDIENCE`). An ID token's `aud` is
the requesting client's ID by default, so Lakekeeper rejects it unless
either the identity provider adds Lakekeeper's audience to the ID token
(the test realm in `tests/keycloak-realm.json` adds `lakekeeper` with an
audience mapper) or `LAKEKEEPER__OPENID_AUDIENCE`, a comma-separated list,
also names the client's ID. See
[AUTHENTICATION.md](AUTHENTICATION.md#oauth2-client-credentials).

```go
as := &core.TokenSourceAuthSource{TokenSource: ts, TokenKind: core.TokenKindID}
```

- A response without `id_token` is an error; the auth source never falls
  back to the access token. The ID token suits flows that run a full grant
  on every fetch (client credentials with the `openid` scope, JWT bearer).
  A refresh response may omit `id_token` (OpenID Connect Core 1.0,
  section 12.2).
- Token exchange returns the issued token in `access_token` even when it
  is an ID token, so it uses the default.
- The token source caches by the access token's expiry. Cache a source
  that fetches a new token on every call with `core.ReuseIDTokenSource`
  instead, so it refreshes before the ID token expires:
  `core.ReuseIDTokenSource(fetch)`. An ID token that expires within 5
  seconds is an error, never sent, so it cannot expire while the request
  is in flight; `ReuseIDTokenSource` fetches a new one 10 seconds before.
- For client credentials, `core.NewClientCredentialsAuthSource(ctx, cfg,
  core.TokenKindID)` does all of this: it caches like `ReuseIDTokenSource`
  and fails at construction when the first response has no `id_token`
  (`cfg.Scopes` needs `openid`).

#### `AccessTokenAuthSource` — static bearer token

For short-lived scripts, tests, or environments where a token is obtained
out-of-band.

```go
as := &core.AccessTokenAuthSource{Token: "eyJhbGci..."}
c, err := client.NewWithAuthSource(ctx, baseURL, as)

// Or, equivalently:
c, err := client.New(ctx, baseURL, "eyJhbGci...")
```

`Init` rejects an empty token. There is no expiry handling — once the
token expires, requests return 401. Use `TokenSourceAuthSource`
for long-running processes.

#### `K8sServiceAccountAuthSource` — Kubernetes service account

For workloads running inside a Kubernetes cluster. The projected service-account
token is mounted by the kubelet and **re-read on every request**, so the
hourly rotation is picked up without process restart.

The umbrella's `lakekeeper.NewK8sServiceAccount` is the shortest path:

```go
import "github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper"

// Default token path: /var/run/secrets/kubernetes.io/serviceaccount/token
c, err := lakekeeper.NewK8sServiceAccount(ctx, baseURL, "")

// Or specify a custom path (e.g. for audience-scoped tokens)
c, err = lakekeeper.NewK8sServiceAccount(ctx, baseURL, "/var/run/secrets/lakekeeper/token")
```

The lower-level shape:

```go
as := &core.K8sServiceAccountAuthSource{}                            // default path
as := &core.K8sServiceAccountAuthSource{ServiceAccountTokenPath: &p} // custom

c, err := client.NewWithAuthSource(ctx, baseURL, as)
```

`Init` validates the token file is readable at construction. Subsequent
`Header` calls re-read on each request — file reads against tmpfs are
sub-microsecond, and the kubelet writes via atomic rename, so partial
reads are impossible. Lakekeeper must be configured to trust your
cluster's OIDC issuer; the auth source sends the raw k8s JWT directly
without exchanging it through an IdP.

#### `JWTBearerConfig` — JWT bearer login

For a service account that holds a private key instead of a client secret.
`JWTBearerConfig` ([`pkg/core/jwtbearer.go`](../pkg/core/jwtbearer.go))
configures the OAuth 2.0 JWT bearer grant (RFC 7523): the SDK signs an
assertion with `Key`, trades it for a token at `TokenURL`, and signs a new
assertion whenever the token expires. `Key`, `Issuer`, `Subject`, `Audience`
and `TokenURL` are required; `KeyID`, `Algorithm`, `Lifetime`, `Scopes`,
`ExtraClaims`, `Resource`, `ClientID` and `ClientSecret` are optional.
[AUTHENTICATION.md](AUTHENTICATION.md#jwt-bearer-service-account-with-a-private-key)
explains each input, the algorithm default per key type and what the SDK
sends.

| Function | Use |
|---|---|
| `client.NewWithJWTBearer(ctx, baseURL, cfg, opts...)` | A client that sends the access token; fetches the first token at construction |
| `core.NewJWTBearerAuthSource(ctx, cfg, kind)` | A `TokenSourceAuthSource` for `client.NewWithAuthSource`; `core.TokenKindID` sends the ID token (needs the `openid` scope) |
| `(*core.JWTBearerConfig).TokenSource(ctx)` | A plain `oauth2.TokenSource` that fetches nothing until used; the entry point for chaining the grant into a later flow such as token exchange |
| `core.ParsePrivateKeyPEM(pemData)` | A `crypto.Signer` from PKCS#1, SEC 1 or PKCS#8 PEM text; `Key` also takes any other `crypto.Signer`, such as a KMS key |

The umbrella package has no constructor for it: its many inputs are
already named in `core.JWTBearerConfig`, so a positional constructor would add
nothing.

#### Choosing an `AuthSource`

| Scenario | Recommended |
|---|---|
| Production service with an OIDC IdP (Keycloak, Dex, …) | `TokenSourceAuthSource` (or `lakekeeper.NewOAuthClientCredentials`) |
| Short-lived script or manual testing | `AccessTokenAuthSource` (or `lakekeeper.New`) |
| Service account that holds a private key, not a client secret | `TokenSourceAuthSource` from `core.NewJWTBearerAuthSource` (or `client.NewWithJWTBearer`) |
| Workload running inside Kubernetes | `K8sServiceAccountAuthSource` (or `lakekeeper.NewK8sServiceAccount`) |
| Custom token logic (refresh token, device flow, …) | Build an `oauth2.TokenSource` and wrap it in `TokenSourceAuthSource`, or implement `AuthSource` directly |

### Other types in `pkg/core`

| Type / function | Description |
|---|---|
| `AuthRoundTripper` | `http.RoundTripper` that injects the `AuthSource`'s header on every outbound request. Used by `pkg/client` to wire auth into the generated client's underlying `*http.Client` |
| `AuthSourceError` | The error `AuthRoundTripper` returns when the `AuthSource` fails to produce a header; the request was not sent. Detect it with `errors.As`. `Transient()` reports whether asking again may succeed: the token endpoint answered 429 or a 5xx other than 501, or could not be reached for a reason `retryablehttp.DefaultRetryPolicy` retries; not for a missing or expired ID token, rejected credentials, an untrusted certificate, an unsupported URL scheme or a cancelled token source context |
| `TokenKind`, `TokenKindAccess`, `TokenKindID` | Which token of a token response `TokenSourceAuthSource` sends (see [TokenSourceAuthSource](#tokensourceauthsource--oauth-2-token-sources)) |
| `NewClientCredentialsAuthSource(ctx, cfg, kind)` | Builds a client-credentials `TokenSourceAuthSource` that sends the token `kind` selects, and fetches its first token. With `TokenKindID`, it refreshes before the ID token's `exp` too |
| `JWTBearerConfig` | The configuration of the JWT bearer login (see [below](#jwtbearerconfig--jwt-bearer-login)) |
| `JWTAlgorithm`, `JWTAlgRS256` … `JWTAlgES512` | The nine signing algorithms of `JWTBearerConfig.Algorithm` |
| `NewJWTBearerAuthSource(ctx, cfg, kind)` | Builds a JWT bearer `TokenSourceAuthSource` that sends the token `kind` selects, and fetches its first token. With `TokenKindID`, it refreshes before the ID token's `exp` too |
| `ParsePrivateKeyPEM(pemData)` | Turns PKCS#1, SEC 1 or PKCS#8 PEM text of an RSA or EC key into a `crypto.Signer` for `JWTBearerConfig.Key` |
| `ValidateResource(resource)` | Checks a resource indicator the way `client.WithResource` and `JWTBearerConfig.Resource` need it: an absolute URI without a fragment or user information, with a host for `http` and `https` |
| `ReuseIDTokenSource(fetch)` | Caches the tokens of an uncached `oauth2.TokenSource`, like `oauth2.ReuseTokenSource`, and refreshes before the ID token's `exp` as well as before the access token's expiry |
| `RequestOptionFunc`, `WithHeader`, `WithHeaders`, `WithContext`, `WithQueryParams` | Per-request modifiers |
| `Ptr[T any](v T) *T` | Convenience helper for taking the address of a literal — useful when calling generated setters that expect `*T` |

---

## `pkg/apis/management/v1`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1`
**Linter alias:** `managementv1` (enforced by `importas` in `.golangci.yml`)

**This package is generated from the OpenAPI spec.** See
[GENERATION.md](GENERATION.md) for the full picture.

It contains the generated `*APIClient`, per-resource `*APIService` types
(`ProjectAPIService`, `WarehouseAPIService`, `RoleAPIService`,
`UserAPIService`, `ServerAPIService`, `PermissionsOpenfgaAPIService`,
`AuthorizationAPIService`, `GrantAPIService`, `TagAPIService`,
`TasksAPIService`), and a few hundred model types (one file per model,
prefix `model_`).

The generated client is normally accessed through
[`pkg/client`](#pkgclient) rather than instantiated directly. Use the
resource façades on `*client.Client` for routine operations and the
embedded service fields only for operations without a façade. The
`managementv1` model types stay the entities and request bodies the
façades take and return (e.g. `managementv1.NewBootstrapRequest(true)`).

---

## `pkg/permissions`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/permissions`

For the authorization model, common assignment values, and end-to-end
grant/revoke workflows, see [AUTHORIZATION.md](AUTHORIZATION.md).

Generic helpers on top of the generated `*Assignment` union types. Every
resource-specific assignment in the generated client (`ServerAssignment`,
`ProjectAssignment`, `WarehouseAssignment`, `RoleAssignment`, …)
serializes to the same wire shape: `{"type": <relation>, "user"|"role": <id>}`.
This package consumes and produces that shape generically, so callers don't
hard-code which discriminator branch each relation belongs to.

| Symbol | Description |
|---|---|
| `PrincipalKind` (constants `PrincipalUser`, `PrincipalRole`) | Principal kind passed to `BuildAssignment` |
| `PrincipalTypeUser`, `PrincipalTypeRole` | Wire-format principal types (`"user"`, `"role"`): the values of `AssignmentRow.PrincipalType` |
| `PrincipalSet` | `{Users []string; Roles []string}` for multi-relation grant/revoke |
| `AssignmentRow` | Flattened `{PrincipalType, PrincipalID, Relation}` projection used by display layers |
| `BuildAssignment[T any](relation string, kind PrincipalKind, id string) (T, error)` | Builds a typed `*Assignment` for any resource by JSON-roundtripping the wire shape into the union's generated `UnmarshalJSON` |
| `BuildAssignmentSet[T any](relations []string, set PrincipalSet) ([]T, error)` | Expands `relations × (set.Users + set.Roles)` into a slice of `*Assignment` values for assignment to a request's `Writes` (grant) or `Deletes` (revoke) field. Replaces the four-line nested loop that previously appeared at every grant/revoke call site |
| `DescribeAssignment(a any) (AssignmentRow, bool)` | Inverse of `BuildAssignment` — extracts the wire shape from any `*Assignment` value |

The `lkctl` `grant` / `revoke` / `assignments` subcommands use these
helpers; see [`cmd/lkctl/commands/`](../cmd/lkctl/commands/) for examples.

### Relation strings

`BuildAssignment` / `BuildAssignmentSet` take the relation as a `string`
to keep them resource-generic, but the spec exports a typed enum per
resource: `managementv1.WarehouseRelation`, `ProjectRelation`,
`RoleRelation`, `ServerRelation`, `NamespaceRelation`, `TableRelation`,
`ViewRelation`. Their constants
(`managementv1.WAREHOUSERELATION_OWNERSHIP`,
`managementv1.PROJECTRELATION_DESCRIBE`, …) are typed strings that pass
straight in via conversion:

```go
writes, err := permissions.BuildAssignmentSet[managementv1.WarehouseAssignment](
    []string{string(managementv1.WAREHOUSERELATION_OWNERSHIP)},
    permissions.PrincipalSet{Users: []string{userID}},
)
```

Using the constants instead of bare `"ownership"` literals catches typos
at compile time when the spec eventually changes a relation name. The
SDK still accepts arbitrary strings so a relation introduced server-side
before a client regen can be passed without a code change.

---

## `pkg/storage/profile`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/storage/profile`

Ergonomic builders for the `StorageProfile{S3,Gcs,Adls}` variants emitted
by the generator, and for the warehouse `TabularDeleteProfile` (see
[Delete profiles](#delete-profiles)). Each provider has a `New<Provider>Profile` constructor
that takes the spec-mandated fields positionally and accepts a variadic
list of `With*` options for the optional ones.

```go
import "github.com/lakekeeper/go-lakekeeper/pkg/storage/profile"

sp := profile.NewS3Profile("my-bucket", "us-east-1",
    profile.WithS3Endpoint("http://minio:9000"),
    profile.WithS3PathStyleAccess(),
)
req.StorageProfile = sp
```

Constructors return the `managementv1.StorageProfile` umbrella union
directly — callers pass the value straight to request setters without an
intermediate `…AsStorageProfile` wrap step.

For the read direction, use the `As*` accessors — symmetric with the
builders:

```go
wh, err := c.Warehouses.Get(ctx, id)

if s3, ok := profile.AsS3(wh.GetStorageProfile()); ok {
    fmt.Println(s3.GetBucket(), s3.GetRegion())
}
```

The accessors return `(*<variant>, false)` when the union holds a
different variant, replacing the
`if wh.StorageProfile.StorageProfileS3 != nil { … }` ladder.

`AsMemory`, `AsOneLake` and `AsStackit` read the other variants; they have
no builders. The `memory` variant comes from the Lakekeeper+ spec, which is
generated with every server feature on. Release builds of the server leave
it out and reject a `memory` profile, so only a test build returns one.

`profile.AsS3` / `AsGCS` / `AsADLS` / `AsMemory` / `AsOneLake` / `AsStackit`
and `credential.AsS3AccessKey` / `AsS3AwsSystemIdentity` / etc. are also
re-exported from the umbrella as `lakekeeper.AsS3Profile` etc.

The `StorageProfileTypeS3` / `GCS` / `ADLS` / `Memory` / `OneLake` /
`Stackit` constants hold the union's `type` discriminator values.

### Delete profiles

A warehouse's `TabularDeleteProfile` decides what happens to dropped tables
and views: a hard profile removes them immediately, a soft profile keeps
them until the expiration passes, and until then they can be restored
with undrop. Build one with
`NewHardDeleteProfile` or `NewSoftDeleteProfile`, and pass it to
`CreateWarehouseRequest.SetDeleteProfile` or to
`c.Warehouses.UpdateDeleteProfile`:

```go
dp, err := profile.NewSoftDeleteProfile(7 * 24 * time.Hour)
if err != nil {
    return err
}
wh, err := c.Warehouses.UpdateDeleteProfile(ctx, id,
    managementv1.NewUpdateWarehouseDeleteProfileRequest(dp))

if soft, ok := profile.AsSoftDeleteProfile(wh.GetDeleteProfile()); ok {
    fmt.Println(soft.GetExpirationSeconds())
}
```

The API counts the expiration in whole seconds, so `NewSoftDeleteProfile`
truncates its `time.Duration`. It returns an error for an expiration under
one second: the server does not check the value, and stores a zero or
negative retention as given. `DeleteProfileTypeHard` and
`DeleteProfileTypeSoft` hold the `type` discriminator values. All of these
are re-exported from the umbrella under the same names.

---

## `pkg/storage/credential`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/storage/credential`

Ergonomic builders for the `StorageCredential` variants. Unlike `profile`,
these constructors return the umbrella `managementv1.StorageCredential`
union directly, because the credential variants don't usually need
additional options.

```go
import "github.com/lakekeeper/go-lakekeeper/pkg/storage/credential"

cred := credential.NewS3AccessKey("access-key-id", "secret-access-key")
req.SetStorageCredential(cred)
```

Available constructors include `NewS3AccessKey`,
`NewS3AccessKeyWithExternalID`, `NewS3AwsSystemIdentity`,
`NewS3CloudflareR2`, `NewGCSServiceAccountKey`, `NewGCSSystemIdentity`,
`NewAZClientCredentials`, `NewAZSharedAccessKey`, and
`NewAZManagedIdentity`. See
[`pkg/storage/credential/`](../pkg/storage/credential/) for the full list.

---

## `pkg/apis/management/v1tests`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1tests`

Wire-format round-trip tests for the generated assignment models. Lives
**outside** `pkg/apis/management/v1/` so test fixtures don't bleed into the
generated package (which is rebuilt wholesale by `make generate`).

When the spec or the generator config changes shape, the tests in here are the
fastest signal that something has broken.

---

## `pkg/common`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/common`

Environment-variable names and defaults shared between the CLI and any
embedding code.

| Symbol | Value |
|---|---|
| `EnvBaseURL` | `LAKEKEEPER_BASE_URL` |
| `EnvTokenURL` | `LAKEKEEPER_TOKEN_URL` |
| `EnvClientID` | `LAKEKEEPER_CLIENT_ID` |
| `EnvClientSecret` | `LAKEKEEPER_CLIENT_SECRET` |
| `EnvScope` | `LAKEKEEPER_SCOPE` |
| `EnvBootstrap` | `LAKEKEEPER_BOOTSTRAP` |
| `DefaultBaseURL` | `http://localhost:8181` |
| `DefaultScope` | `["lakekeeper"]` |

---

## `pkg/version`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/version`

Build-time version info injected via `ldflags` by goreleaser and
`make build`. Returns a struct with `Version`, `Commit`, `Date`, and
`TreeState`. The `User-Agent` header sent by `client.Client` is
`go-lakekeeper/<version>`.

---

## `pkg/testutil`

**Import path:** `github.com/lakekeeper/go-lakekeeper/pkg/testutil`

The `httptest` harness for façade and `lkctl` command tests. Not intended
for use outside tests.

| Helper | Purpose |
|---|---|
| `NewServer(t)` | Starts a test server; returns its `*http.ServeMux` and base URL |
| `ServerMux(t)` | `NewServer` plus a `*client.Client` pointed at it (static token, no retries) |
| `Respond(t, mux, pattern, status, body)` | Registers a canned response and returns a `*RequestLog` |
| `RequestLog.Last(t)` / `Len()` | The recorded requests as `CapturedRequest` (method, path, query, header, body) |
| `FailingTokenEndpoint(t, status)` | Starts an OAuth 2.0 token endpoint that fails every request with `status` (4xx or 5xx), with the OAuth error that status carries; returns its URL |
| `TokenEndpoint(t, lifetime, opts...)` | Starts an OAuth 2.0 token endpoint that grants every request with a new Bearer token (`token-1`, `token-2`, …) valid for `lifetime`; returns its URL and a `*TokenRequests`. A lifetime under 10 seconds makes every use fetch a new token. `WithTokenRefreshToken(rt)` adds a refresh token to every response, `WithTokenIDToken(f)` an `id_token` that `f(n)` returns for the n-th request |
| `TokenRequests.Last(t)` / `All()` / `Len()` | The form values (`url.Values`) of the token requests received |
| `TokenRequests.LastHeader(t)` / `Headers()` | The headers of the token requests received, for checking `Authorization` |

Façade tests live in `package client_test`, and tests in `pkg/core` that use
`testutil` in `package core_test` (an internal test importing `testutil`
would be an import cycle).

`pkg/testutil/jwttest` builds unsigned JWTs (`jwttest.Unsigned(t, claims)`)
for tests that read ID token claims, and reads a token's `aud` claim
without verifying it (`jwttest.Audience(t, token)`), for the integration
and e2e tests that check a token bound to a resource. It imports no package
of this module, so the internal tests of `pkg/core` can use it too.

---

## `cmd/lkctl`

The CLI binary entry point. Delegates immediately to
`cmd/lkctl/commands.NewCommand()`, which builds the Cobra command tree.
Commands call the `pkg/client` façades only, never a generated
`*APIService`; they use `managementv1` for model types. A `forbidigo` rule
in `.golangci.yml` enforces this for `cmd/` (`make lint`).
See [CLI.md](CLI.md) for the full command reference.
