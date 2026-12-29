// Package version provides build information for the CLI and provider requests.
package version

import (
	"fmt"
	"runtime/debug"
)

// GoReleaser sets these values at link time.
var (
	Version string
	Commit  string
	Date    string
)

func init() {
	if Version != "" {
		return
	}
	// A versioned go install embeds a module checksum. Local builds can
	// have a VCS-derived version even when built from a working tree.
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Sum != "" {
		Version = info.Main.Version
	} else {
		Version = "dev"
	}
}

// String includes the commit and build date when supplied by GoReleaser.
func String() string {
	if Commit == "" || Date == "" {
		return Version
	}
	return fmt.Sprintf("%s (commit %s, built %s)", Version, Commit, Date)
}
