// Package version holds release metadata injected at build time.
package version

import (
	"os"
	"time"
)

// Version is the semantic release version (overridden via -ldflags on release builds).
var Version = "0.28.0"

// Commit is the git short SHA at build time (overridden via -ldflags on release builds).
var Commit = "dev"

// ExecutableUpdatedAt returns the modification time of the running build.
func ExecutableUpdatedAt() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return info.ModTime().UTC().Format(time.RFC3339)
}
