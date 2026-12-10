package client

import (
	"time"

	"github.com/apache/iceberg-go/catalog/rest"

	"github.com/lakekeeper/go-lakekeeper/pkg/core"
)

// SupportedVersionsFrom exposes the range derivation for a spec release other
// than the one the SDK is built from.
func SupportedVersionsFrom(edition Edition, specRelease string) VersionRange {
	return supportedVersionsFrom(edition, specRelease)
}

// CatalogAuthManager returns the auth manager CatalogV1 gives the catalog.
func CatalogAuthManager(as core.AuthSource) rest.ContextAuthManager {
	return catalogAuthManager{source: as}
}

// SetTokenFetchTimeout replaces the default token fetch timeout and returns
// a function that restores it.
func SetTokenFetchTimeout(d time.Duration) (restore func()) {
	saved := tokenFetchTimeout
	tokenFetchTimeout = d
	return func() { tokenFetchTimeout = saved }
}
