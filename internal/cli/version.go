package cli

import (
	"fmt"
	"runtime"
)

// Injected via -ldflags at release time (see .github/workflows/release.yml).
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// VersionString renders --version output.
func VersionString() string {
	return fmt.Sprintf("disk-scanner %s (commit %s, built %s, %s, %s/%s)",
		version, commit, date, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}
