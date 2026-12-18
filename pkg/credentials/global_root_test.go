package credentials

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain isolates the machine-global config root (HOME/XDG-derived) for the
// whole package. Resolution paths that read machine-wide state (the central
// credential store fallback, backend.mode, keyring_providers.json) would
// otherwise touch the developer's real ~/.config/sprout whenever an
// individual test only isolates SPROUT_CONFIG. SPROUT_CONFIG_DIR is
// deliberately NOT set here: envutil.ConfigDir gives it precedence over
// SPROUT_CONFIG, so setting it would defeat every per-test
// t.Setenv("SPROUT_CONFIG", ...). Individual tests can still override HOME /
// XDG_CONFIG_HOME / SPROUT_CONFIG_DIR with t.Setenv — t.Setenv restores to
// THIS baseline, not the ambient env.
func TestMain(m *testing.M) {
	if os.Getenv("SPROUT_CREDENTIALS_TEST_KEEP_REAL_GLOBAL") == "" {
		if tmp, err := os.MkdirTemp("", "sprout-creds-global-*"); err == nil {
			_ = os.Setenv("HOME", tmp)
			_ = os.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, ".config"))
		}
	}
	os.Exit(m.Run())
}
