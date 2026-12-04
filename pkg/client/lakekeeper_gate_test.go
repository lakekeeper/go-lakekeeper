package client_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/client"
	"github.com/lakekeeper/go-lakekeeper/pkg/permissions"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

// lakekeeperCall is one call of a Lakekeeper façade method, with arguments
// that pass its own checks, so the request reaches the server.
type lakekeeperCall struct {
	op   string
	call func(ctx context.Context, c *client.Client) error
}

func assignment[A any](t *testing.T, relation string) []A {
	t.Helper()
	a, err := permissions.BuildAssignment[A](relation, permissions.PrincipalUser, permUserID)
	require.NoError(t, err)
	return []A{a}
}

// lakekeeperCalls lists every Lakekeeper façade method that sends a request,
// except Server.Info, the source of the capabilities. A façade method
// added without diagnosis fails TestLakekeeperFacades_OnOlderServerAreServerTooOld
// once it is listed here.
func lakekeeperCalls(t *testing.T) []lakekeeperCall {
	t.Helper()
	project := client.WithProject("p-1")
	ignore := func(_ any, err error) error { return err }
	return []lakekeeperCall{
		{"create warehouse", func(ctx context.Context, c *client.Client) error {
			req := managementv1.CreateWarehouseRequest{
				StorageProfile: managementv1.StorageProfileS3AsStorageProfile(&managementv1.StorageProfileS3{}),
			}
			return ignore(c.Warehouses.Create(ctx, &req))
		}},
		{"get warehouse", func(ctx context.Context, c *client.Client) error { return ignore(c.Warehouses.Get(ctx, "wh-1")) }},
		{"delete warehouse", func(ctx context.Context, c *client.Client) error { return c.Warehouses.Delete(ctx, "wh-1") }},
		{"list warehouses", func(ctx context.Context, c *client.Client) error { return ignore(c.Warehouses.List(ctx, nil)) }},
		{"rename warehouse", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Warehouses.Rename(ctx, "wh-1", &managementv1.RenameWarehouseRequest{}))
		}},
		{"activate warehouse", func(ctx context.Context, c *client.Client) error { return c.Warehouses.Activate(ctx, "wh-1") }},
		{"deactivate warehouse", func(ctx context.Context, c *client.Client) error { return c.Warehouses.Deactivate(ctx, "wh-1") }},
		{"set warehouse protection", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Warehouses.SetProtection(ctx, "wh-1", &managementv1.SetProtectionRequest{}))
		}},
		{"update warehouse delete profile", func(ctx context.Context, c *client.Client) error {
			req := managementv1.UpdateWarehouseDeleteProfileRequest{
				DeleteProfile: managementv1.TabularDeleteProfileHardAsTabularDeleteProfile(&managementv1.TabularDeleteProfileHard{}),
			}
			return ignore(c.Warehouses.UpdateDeleteProfile(ctx, "wh-1", &req))
		}},
		{"get warehouse statistics", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Warehouses.Statistics(ctx, "wh-1", nil))
		}},

		{"create project", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Projects.Create(ctx, &managementv1.CreateProjectRequest{}))
		}},
		{"get project", func(ctx context.Context, c *client.Client) error { return ignore(c.Projects.Get(ctx)) }},
		{"delete project", func(ctx context.Context, c *client.Client) error { return c.Projects.Delete(ctx, project) }},
		{"list projects", func(ctx context.Context, c *client.Client) error { return ignore(c.Projects.List(ctx)) }},
		{"rename project", func(ctx context.Context, c *client.Client) error {
			return c.Projects.Rename(ctx, &managementv1.RenameProjectRequest{})
		}},

		{"create role", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Roles.Create(ctx, &managementv1.CreateRoleRequest{}))
		}},
		{"get role", func(ctx context.Context, c *client.Client) error { return ignore(c.Roles.Get(ctx, "r-1")) }},
		{"delete role", func(ctx context.Context, c *client.Client) error { return c.Roles.Delete(ctx, "r-1") }},
		{"list roles", func(ctx context.Context, c *client.Client) error { return ignore(c.Roles.List(ctx, nil)) }},
		{"update role", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Roles.Update(ctx, "r-1", &managementv1.UpdateRoleRequest{}))
		}},
		{"search roles", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Roles.Search(ctx, &managementv1.SearchRoleRequest{}))
		}},

		{"create user", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Users.Create(ctx, &managementv1.CreateUserRequest{}))
		}},
		{"get user", func(ctx context.Context, c *client.Client) error { return ignore(c.Users.Get(ctx, "u-1")) }},
		{"delete user", func(ctx context.Context, c *client.Client) error { return c.Users.Delete(ctx, "u-1") }},
		{"list users", func(ctx context.Context, c *client.Client) error { return ignore(c.Users.List(ctx, nil)) }},
		{"update user", func(ctx context.Context, c *client.Client) error {
			return c.Users.Update(ctx, "u-1", &managementv1.UpdateUserRequest{})
		}},
		{"whoami", func(ctx context.Context, c *client.Client) error { return ignore(c.Users.Whoami(ctx)) }},
		{"search users", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Users.Search(ctx, &managementv1.SearchUserRequest{}))
		}},
		{"get user actions", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Users.Actions(ctx, "u-1", nil))
		}},
		{"list user roles", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Users.Roles(ctx, "u-1", nil))
		}},
		{"list user transitive roles", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Users.TransitiveRoles(ctx, "u-1", nil))
		}},

		{"bootstrap", func(ctx context.Context, c *client.Client) error {
			return c.Server.Bootstrap(ctx, managementv1.NewBootstrapRequest(true))
		}},

		{"get warehouse access", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Permissions.Warehouses.Access(ctx, "wh-1", nil))
		}},
		{"get warehouse assignments", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Permissions.Warehouses.Assignments(ctx, "wh-1", nil))
		}},
		{"grant warehouse assignments", func(ctx context.Context, c *client.Client) error {
			return c.Permissions.Warehouses.Grant(ctx, "wh-1", assignment[managementv1.WarehouseAssignment](t, "ownership"))
		}},
		{"revoke warehouse assignments", func(ctx context.Context, c *client.Client) error {
			return c.Permissions.Warehouses.Revoke(ctx, "wh-1", assignment[managementv1.WarehouseAssignment](t, "ownership"))
		}},
		{"get role access", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Permissions.Roles.Access(ctx, "r-1", nil))
		}},
		{"get role assignments", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Permissions.Roles.Assignments(ctx, "r-1", nil))
		}},
		{"grant role assignments", func(ctx context.Context, c *client.Client) error {
			return c.Permissions.Roles.Grant(ctx, "r-1", assignment[managementv1.RoleAssignment](t, "ownership"))
		}},
		{"revoke role assignments", func(ctx context.Context, c *client.Client) error {
			return c.Permissions.Roles.Revoke(ctx, "r-1", assignment[managementv1.RoleAssignment](t, "ownership"))
		}},
		{"get project access", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Permissions.Projects.Access(ctx, nil))
		}},
		{"get project assignments", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Permissions.Projects.Assignments(ctx, nil))
		}},
		{"grant project assignments", func(ctx context.Context, c *client.Client) error {
			return c.Permissions.Projects.Grant(ctx, assignment[managementv1.ProjectAssignment](t, "project_admin"), project)
		}},
		{"revoke project assignments", func(ctx context.Context, c *client.Client) error {
			return c.Permissions.Projects.Revoke(ctx, assignment[managementv1.ProjectAssignment](t, "project_admin"), project)
		}},
		{"get server access", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Permissions.Server.Access(ctx, nil))
		}},
		{"get server assignments", func(ctx context.Context, c *client.Client) error {
			return ignore(c.Permissions.Server.Assignments(ctx, nil))
		}},
		{"grant server assignments", func(ctx context.Context, c *client.Client) error {
			return c.Permissions.Server.Grant(ctx, assignment[managementv1.ServerAssignment](t, "admin"))
		}},
		{"revoke server assignments", func(ctx context.Context, c *client.Client) error {
			return c.Permissions.Server.Revoke(ctx, assignment[managementv1.ServerAssignment](t, "admin"))
		}},

		{"get tabular_purge queue config", func(ctx context.Context, c *client.Client) error {
			return ignore(c.TaskQueues.TabularPurgeConfig(ctx, "wh-1"))
		}},
		{"set tabular_purge queue config", func(ctx context.Context, c *client.Client) error {
			return c.TaskQueues.SetTabularPurgeConfig(ctx, "wh-1", &managementv1.SetPurgeQueueConfig{})
		}},
		{"get soft_deletion queue config", func(ctx context.Context, c *client.Client) error {
			return ignore(c.TaskQueues.SoftDeletionConfig(ctx, "wh-1"))
		}},
		{"set soft_deletion queue config", func(ctx context.Context, c *client.Client) error {
			return c.TaskQueues.SetSoftDeletionConfig(ctx, "wh-1", &managementv1.SetSoftDeletionQueueConfig{})
		}},
		{"get task_log_cleanup queue config", func(ctx context.Context, c *client.Client) error {
			return ignore(c.TaskQueues.TaskLogCleanupConfig(ctx))
		}},
		{"set task_log_cleanup queue config", func(ctx context.Context, c *client.Client) error {
			return c.TaskQueues.SetTaskLogCleanupConfig(ctx, &managementv1.SetTaskLogCleanupConfig{})
		}},
	}
}

// lakekeeperInfoVersion is lakekeeperInfo on the given Lakekeeper version.
func lakekeeperInfoVersion(version string) map[string]any {
	info := lakekeeperInfo()
	info["version"] = version
	info["lakekeeper-version"] = version
	return info
}

// A Lakekeeper server older than the Lakekeeper spec release answers a route
// it does not know with a 404 and no error body: every Lakekeeper façade
// method then reports the server as too old for the operation.
func TestLakekeeperFacades_OnOlderServerAreServerTooOld(t *testing.T) {
	t.Parallel()
	for _, tc := range lakekeeperCalls(t) {
		t.Run(tc.op, func(t *testing.T) {
			t.Parallel()
			mux, c := testutil.ServerMux(t)
			testutil.Respond(t, mux, "/", http.StatusNotFound, nil)
			testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, lakekeeperInfoVersion("0.13.2"))

			err := tc.call(t.Context(), c)

			require.ErrorIs(t, err, client.ErrUnsupported)
			require.EqualError(t, err, tc.op+": requires Lakekeeper "+managementv1.LakekeeperSpecRelease+
				" or later; server is Lakekeeper 0.13.2")
			var unsupported *client.UnsupportedError
			require.ErrorAs(t, err, &unsupported)
			assert.Equal(t, client.ReasonServerTooOld, unsupported.Reason)
			assert.Equal(t, http.StatusNotFound, unsupported.APIError.StatusCode)
		})
	}
}

// Lakekeeper+ is built on Lakekeeper: its Lakekeeper version decides whether
// it is too old for a Lakekeeper operation.
func TestLakekeeperFacades_OnLakekeeperPlusComparesItsLakekeeperVersion(t *testing.T) {
	t.Parallel()
	mux, c := testutil.ServerMux(t)
	testutil.Respond(t, mux, "/", http.StatusMethodNotAllowed, nil)
	info := lakekeeperPlusInfo(client.AuthzBackendCedar)
	info["lakekeeper-version"] = "0.13.2"
	testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, info)

	_, err := c.Warehouses.Get(t.Context(), "wh-1")

	require.EqualError(t, err, "get warehouse: requires Lakekeeper "+managementv1.LakekeeperSpecRelease+
		" or later; server is Lakekeeper+ 0.15.2")
}

// A server on the spec release is not too old: an empty 404 there stays the
// server's answer.
func TestLakekeeperFacades_NotFoundOnSpecReleaseStaysAPIError(t *testing.T) {
	t.Parallel()
	mux, c := testutil.ServerMux(t)
	testutil.Respond(t, mux, "/", http.StatusNotFound, nil)
	testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK,
		lakekeeperInfoVersion(managementv1.LakekeeperSpecRelease))

	_, err := c.Warehouses.Get(t.Context(), "wh-1")

	require.NotErrorIs(t, err, client.ErrUnsupported)
	var apiErr *client.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusNotFound, apiErr.StatusCode)
}

// A 404 with a Lakekeeper error body is a genuine not-found (here, a missing
// warehouse): nothing in the capabilities can explain it, so it is returned
// without a server info request.
func TestLakekeeperFacades_NotFoundWithErrorBodyCostsNoServerInfo(t *testing.T) {
	t.Parallel()
	mux, c := testutil.ServerMux(t)
	testutil.Respond(t, mux, "GET /management/v1/warehouse/{id}", http.StatusNotFound,
		`{"error":{"code":404,"message":"Warehouse not found","type":"WarehouseNotFound","stack":[]}}`)
	info := testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, lakekeeperInfoVersion("0.13.2"))

	_, err := c.Warehouses.Get(t.Context(), "wh-1")

	require.NotErrorIs(t, err, client.ErrUnsupported)
	var apiErr *client.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "WarehouseNotFound", apiErr.Model.GetType())
	assert.Zero(t, info.Len(), "server info requests")
}

// A successful call costs no server info request.
func TestLakekeeperFacades_SuccessCostsNoServerInfo(t *testing.T) {
	t.Parallel()
	mux, c := testutil.ServerMux(t)
	testutil.Respond(t, mux, "DELETE /management/v1/warehouse/{id}", http.StatusNoContent, nil)
	info := testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, lakekeeperInfo())

	require.NoError(t, c.Warehouses.Delete(t.Context(), "wh-1"))
	assert.Zero(t, info.Len(), "server info requests")
}
