// Package version carries build metadata injected with -ldflags.
package version

// Version is set at build time: -ldflags "-X github.com/daminow/schemasweep/internal/version.Version=v1.2.3".
var Version = "dev"
