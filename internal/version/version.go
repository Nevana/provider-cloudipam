// Package version holds the provider version, set at build time.
package version

// Version of the provider; overridden with -ldflags "-X .../internal/version.Version=v1.2.3".
var Version = "dev"
