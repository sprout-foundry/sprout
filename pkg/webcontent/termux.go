package webcontent

import (
	"os"
	"path/filepath"
	"strings"
)

// isTermux reports whether sprout is running inside a Termux (Android)
// environment. Termux exports TERMUX_VERSION into every spawned process and
// sets PREFIX to the package prefix (/data/data/com.termux/files/usr, or
// /data/user/<id>/com.termux/files/usr for secondary users), so both are
// reliable signals that need no filesystem probe.
func isTermux() bool {
	if os.Getenv("TERMUX_VERSION") != "" {
		return true
	}
	// Only the Android/Termux package prefixes are a signal; anything else
	// with a matching substring would be a false positive.
	return strings.HasSuffix(os.Getenv("PREFIX"), "/com.termux/files/usr")
}

// termuxBrowserBins returns the pkg-installed Chromium binaries, derived from
// $PREFIX rather than a hardcoded path so secondary-user Termux installs resolve.
func termuxBrowserBins() []string {
	prefix := os.Getenv("PREFIX")
	if prefix == "" {
		prefix = "/data/data/com.termux/files/usr"
	}
	return []string{
		filepath.Join(prefix, "bin", "chromium-browser"),
		filepath.Join(prefix, "bin", "chromium"),
	}
}
