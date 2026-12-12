// Package version holds the build-injected application version.
package version

// Version is set at link time via -ldflags; defaults to "dev" for local builds.
var Version = "dev"
