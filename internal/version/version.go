// Package version exposes build metadata injected at link time.
//
// Values are set with -ldflags, e.g.:
//
//	go build -ldflags "-X github.com/igun997/deploy-everything/internal/version.Version=v1.2.3" .
package version

import (
	"fmt"
	"runtime"
)

// Injected via -ldflags "-X <pkg>.<Var>=<value>".
var (
	// Version is the semver tag (release builds) or "dev" for untagged builds.
	Version = "dev"
	// Commit is the git SHA the binary was built from.
	Commit = "none"
	// Date is the RFC3339 build timestamp.
	Date = "unknown"
)

// String returns a single-line human readable build identifier.
func String() string {
	return fmt.Sprintf("%s (commit %s, built %s, %s/%s, %s)",
		Version, Commit, Date, runtime.GOOS, runtime.GOARCH, runtime.Version())
}
