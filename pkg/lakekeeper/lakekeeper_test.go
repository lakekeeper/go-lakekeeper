package lakekeeper_test

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"
	"github.com/lakekeeper/go-lakekeeper/pkg/core"
	"github.com/lakekeeper/go-lakekeeper/pkg/lakekeeper"
	"github.com/lakekeeper/go-lakekeeper/pkg/testutil"
)

// TestUmbrellaTypeIdentity confirms the umbrella's type aliases resolve to
// the same types in the underlying packages, so values flow between the two
// imports without conversion. This is the load-bearing assumption that makes
// the umbrella a drop-in convenience instead of a parallel API.
//
// We assert identity by passing umbrella-built values to functions whose
// parameters are typed against the underlying managementv1 package — this
// only compiles if the aliases preserve type identity. Doing it via
// function calls (rather than explicit `var x managementv1.T = ...`)
// keeps staticcheck's redundant-type rule satisfied.
func TestUmbrellaTypeIdentity(t *testing.T) {
	t.Parallel()

	bucketOf := func(p managementv1.StorageProfile) string {
		return p.StorageProfileS3.Bucket
	}
	hasAccessKey := func(c managementv1.StorageCredential) bool {
		return c.StorageCredentialAccessKey != nil
	}
	whName := func(req *managementv1.CreateWarehouseRequest) string {
		return req.WarehouseName
	}

	sp := lakekeeper.NewS3Profile("bucket", "us-east-1",
		lakekeeper.WithS3Endpoint("http://minio:9000"))
	require.NotNil(t, sp.StorageProfileS3)
	assert.Equal(t, "bucket", bucketOf(sp))

	sc := lakekeeper.NewS3AccessKey("ak", "sk")
	require.True(t, hasAccessKey(sc))

	req := lakekeeper.NewCreateWarehouseRequest(sp, "test")
	require.NotNil(t, req)
	assert.Equal(t, "test", whName(req))
}

// TestUmbrellaPermissionConsts confirms the principal-kind re-exports
// resolve to the same constant value the underlying package uses, so a
// caller can mix umbrella and pkg/permissions imports without surprises.
func TestUmbrellaPermissionConsts(t *testing.T) {
	t.Parallel()

	out, err := lakekeeper.BuildAssignmentSet([]string{"admin"},
		lakekeeper.PrincipalSet{Users: []string{"alice"}})
	require.NoError(t, err)
	require.Len(t, out, 1)
	row, ok := lakekeeper.DescribeAssignment(out[0])
	require.True(t, ok)
	assert.Equal(t, "user", row.PrincipalType)
	assert.Equal(t, lakekeeper.PrincipalTypeUser, row.PrincipalType)
	assert.Equal(t, "alice", row.PrincipalID)
	assert.Equal(t, "admin", row.Relation)
}

// TestUmbrellaDeleteProfile confirms the delete profile re-exports build the
// generated union and that the request built from it is the generated type.
func TestUmbrellaDeleteProfile(t *testing.T) {
	t.Parallel()

	profileOf := func(req *managementv1.UpdateWarehouseDeleteProfileRequest) managementv1.TabularDeleteProfile {
		return req.DeleteProfile
	}

	dp, err := lakekeeper.NewSoftDeleteProfile(time.Hour)
	require.NoError(t, err)
	req := lakekeeper.NewUpdateWarehouseDeleteProfileRequest(dp)
	soft, ok := lakekeeper.AsSoftDeleteProfile(profileOf(req))
	require.True(t, ok)
	assert.Equal(t, lakekeeper.DeleteProfileTypeSoft, soft.GetType())
	assert.Equal(t, int64(3600), soft.GetExpirationSeconds())

	hard, ok := lakekeeper.AsHardDeleteProfile(lakekeeper.NewHardDeleteProfile())
	require.True(t, ok)
	assert.Equal(t, lakekeeper.DeleteProfileTypeHard, hard.GetType())
}

// TestUmbrellaFacadeCallOptions confirms the umbrella exposes the façade call
// option and list options, so umbrella-only callers can scope a warehouse
// list to a project.
func TestUmbrellaFacadeCallOptions(t *testing.T) {
	t.Parallel()

	mux, c := testutil.ServerMux(t)
	reqs := testutil.Respond(t, mux, "GET /management/v1/warehouse", http.StatusOK, map[string]any{"warehouses": []any{}})

	var opts []lakekeeper.CallOption
	opts = append(opts, lakekeeper.WithProject("11111111-1111-1111-1111-111111111111"))
	_, err := c.Warehouses.List(t.Context(), &lakekeeper.ListWarehousesOptions{}, opts...)

	require.NoError(t, err)
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", reqs.Last(t).Header.Get("x-project-id"))
}

// TestUmbrellaListRolesOptions confirms umbrella-only callers can page roles.
func TestUmbrellaListRolesOptions(t *testing.T) {
	t.Parallel()

	mux, c := testutil.ServerMux(t)
	reqs := testutil.Respond(t, mux, "GET /management/v1/role", http.StatusOK, map[string]any{"roles": []any{}})

	_, err := c.Roles.List(t.Context(), &lakekeeper.ListRolesOptions{PageSize: 5})

	require.NoError(t, err)
	assert.Equal(t, "5", reqs.Last(t).Query.Get("pageSize"))
}

// TestUmbrellaPredefinedPoliciesOptions confirms umbrella-only callers can
// ask for the predefined Cedar policies' rules.
func TestUmbrellaPredefinedPoliciesOptions(t *testing.T) {
	t.Parallel()

	mux, c := testutil.ServerMux(t)
	reqs := testutil.Respond(t, mux, "GET /management/v1/permissions/cedar/project/predefined-policies", http.StatusOK,
		map[string]any{"curated": false, "predefined-policies-enabled": true, "policies": []any{}})

	_, err := c.Cedar.ListProjectPredefinedPolicies(t.Context(), &lakekeeper.PredefinedPoliciesOptions{IncludePolicy: true})

	require.NoError(t, err)
	assert.Equal(t, "true", reqs.Last(t).Query.Get("include-policy"))
}

// TestUmbrellaErrUnsupported confirms umbrella-only callers can match an
// unsupported operation and read why.
func TestUmbrellaErrUnsupported(t *testing.T) {
	t.Parallel()

	mux, c := testutil.ServerMux(t)
	testutil.Respond(t, mux, "GET /management/v1/permissions/cedar/schema", http.StatusNotFound, nil)
	testutil.Respond(t, mux, "GET /management/v1/info", http.StatusOK, `{
  "authz-backend": "openfga", "aws-system-identities-enabled": false,
  "azure-system-identities-enabled": false, "bootstrapped": true,
  "default-project-id": "00000000-0000-0000-0000-000000000000",
  "gcp-system-identities-enabled": false, "lakekeeper-version": "0.15.1",
  "license-status": {"license-type": "none", "valid": true},
  "managed-role-providers": [], "queues": [], "server-id": "srv", "version": "0.15.1"}`)

	_, err := c.Cedar.Schema(t.Context())

	require.ErrorIs(t, err, lakekeeper.ErrUnsupported)
	var unsupported *lakekeeper.UnsupportedError
	require.ErrorAs(t, err, &unsupported)
	assert.Equal(t, lakekeeper.ReasonNotLakekeeperPlus, unsupported.Reason)
	assert.Equal(t, lakekeeper.EditionLakekeeper, unsupported.Server.Edition)
}

// TestNewOAuthClientCredentialsFailsEarly confirms a bad token URL or bad
// credentials still fail at construction, now that the auth source fetches
// lazily: the constructor fetches the first token itself.
func TestNewOAuthClientCredentialsFailsEarly(t *testing.T) {
	t.Parallel()

	tokenURL := testutil.FailingTokenEndpoint(t, http.StatusUnauthorized)

	_, err := lakekeeper.NewOAuthClientCredentials(t.Context(), "http://lakekeeper.invalid", tokenURL, "id", "wrong", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "initial token fetch failed")
}

// TestNewOAuthClientCredentialsSendsResource confirms umbrella callers can
// ask for a token bound to the server with WithResource.
func TestNewOAuthClientCredentialsSendsResource(t *testing.T) {
	t.Parallel()

	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

	_, err := lakekeeper.NewOAuthClientCredentials(t.Context(), "http://lakekeeper.invalid", tokenURL, "id", "secret",
		[]string{"lakekeeper"}, lakekeeper.WithResource("https://lakekeeper.example.com"))

	require.NoError(t, err)
	form := tokens.Last(t)
	assert.Equal(t, "https://lakekeeper.example.com", form.Get("resource"))
	assert.Equal(t, "lakekeeper", form.Get("scope"))
}

// TestNewWithJWTBearerSendsResource confirms umbrella callers reach the JWT
// bearer login: the constructor signs an assertion, sends it with the
// resource indicator WithResource sets, and fetches the first token.
func TestNewWithJWTBearerSendsResource(t *testing.T) {
	t.Parallel()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	tokenURL, tokens := testutil.TokenEndpoint(t, time.Hour)

	_, err = lakekeeper.NewWithJWTBearer(t.Context(), "http://lakekeeper.invalid", &core.JWTBearerConfig{
		Key:      key,
		Issuer:   "service-account",
		Subject:  "service-account",
		Audience: tokenURL,
		TokenURL: tokenURL,
	}, lakekeeper.WithResource("https://lakekeeper.example.com"))

	require.NoError(t, err)
	form := tokens.Last(t)
	assert.Equal(t, "urn:ietf:params:oauth:grant-type:jwt-bearer", form.Get("grant_type"))
	assert.NotEmpty(t, form.Get("assertion"))
	assert.Equal(t, "https://lakekeeper.example.com", form.Get("resource"))
}
