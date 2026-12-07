// Package profile holds ergonomic builders for the StorageProfile* variants
// emitted by the OpenAPI generator under managementv1, and for the
// TabularDeleteProfile of a warehouse (NewHardDeleteProfile,
// NewSoftDeleteProfile).
//
// Each provider has a constructor (NewS3Profile, NewGCSProfile, NewADLSProfile)
// that takes the required spec-mandated fields positionally and accepts a
// variadic list of With*-style options for the optional ones.
//
// Builders return the StorageProfile union directly — callers pass the result
// straight to request setters without an intermediate wrap step:
//
//	sp := profile.NewS3Profile("my-bucket", "us-east-1",
//	    profile.WithS3Endpoint("http://minio:9000"),
//	    profile.WithS3STSEnabled(),
//	)
//	req.StorageProfile = sp
package profile

import managementv1 "github.com/lakekeeper/go-lakekeeper/pkg/apis/management/v1"

// Discriminator values of the StorageProfile oneOf (the "type" field), taken
// from the spec. Exported so callers can switch on a profile's type without
// repeating the strings.
const (
	StorageProfileTypeS3   = "s3"
	StorageProfileTypeGCS  = "gcs"
	StorageProfileTypeADLS = "adls"

	// StorageProfileTypeMemory is the in-memory storage in the Lakekeeper+
	// spec, which only test builds of the server offer.
	StorageProfileTypeMemory  = "memory"
	StorageProfileTypeOneLake = "onelake"
	StorageProfileTypeStackit = "stackit"
)

// ptrTo is a small helper used internally to take the address of a literal.
// Exported types from managementv1 use *T for optional scalars.
func ptrTo[T any](v T) *T { return &v }

// Re-export the managementv1 enum types that callers commonly need to pass
// into options. Avoids forcing a managementv1 import for a single value.
type (
	S3Flavor                = managementv1.S3Flavor
	S3UrlStyleDetectionMode = managementv1.S3UrlStyleDetectionMode
	StorageLayout           = managementv1.StorageLayout
)

// AsS3 returns the S3 variant of a StorageProfile union, or (nil, false)
// if the union holds a different variant. Symmetric with NewS3Profile;
// removes the `if sp.StorageProfileS3 != nil { ... sp.StorageProfileS3 ... }`
// ladder from response-handling code.
func AsS3(sp managementv1.StorageProfile) (*managementv1.StorageProfileS3, bool) {
	if sp.StorageProfileS3 == nil {
		return nil, false
	}
	return sp.StorageProfileS3, true
}

// AsGCS returns the GCS variant of a StorageProfile union, or (nil, false)
// if the union holds a different variant.
func AsGCS(sp managementv1.StorageProfile) (*managementv1.StorageProfileGcs, bool) {
	if sp.StorageProfileGcs == nil {
		return nil, false
	}
	return sp.StorageProfileGcs, true
}

// AsADLS returns the ADLS variant of a StorageProfile union, or (nil, false)
// if the union holds a different variant.
func AsADLS(sp managementv1.StorageProfile) (*managementv1.StorageProfileAdls, bool) {
	if sp.StorageProfileAdls == nil {
		return nil, false
	}
	return sp.StorageProfileAdls, true
}

// AsMemory returns the in-memory variant of a StorageProfile union, or
// (nil, false) if the union holds a different variant. The variant is in the
// Lakekeeper+ spec, but only test builds of the server offer it.
func AsMemory(sp managementv1.StorageProfile) (*managementv1.StorageProfileMemory, bool) {
	if sp.StorageProfileMemory == nil {
		return nil, false
	}
	return sp.StorageProfileMemory, true
}

// AsOneLake returns the Microsoft OneLake variant of a StorageProfile union,
// or (nil, false) if the union holds a different variant.
func AsOneLake(sp managementv1.StorageProfile) (*managementv1.StorageProfileOneLake, bool) {
	if sp.StorageProfileOneLake == nil {
		return nil, false
	}
	return sp.StorageProfileOneLake, true
}

// AsStackit returns the STACKIT variant of a StorageProfile union, or
// (nil, false) if the union holds a different variant.
func AsStackit(sp managementv1.StorageProfile) (*managementv1.StorageProfileStackit, bool) {
	if sp.StorageProfileStackit == nil {
		return nil, false
	}
	return sp.StorageProfileStackit, true
}
