package credentials

import (
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

// defaultProbeTimeout bounds the auto-detect keyring probe. go-keyring's
// secretServiceProvider.findItem → SecretService.Unlock → handlePrompt waits
// on a channel forever when a locked keyring shows an unlock prompt, so an
// unbounded probe hangs the CLI. The bound is short: a healthy keyring answers
// in milliseconds, so 2s is generous.
const defaultProbeTimeout = 2 * time.Second

// Seam variables (tests override them).
var (
	// keyringProbeTimeout bounds the probe. Kept as a var so tests can use a
	// small deadline.
	keyringProbeTimeout = defaultProbeTimeout
	// keyringProbe is the availability probe. Defaults to IsKeyringAvailable,
	// which cannot be interrupted once it starts (it blocks inside go-keyring
	// on a locked keyring); the bounded wrapper below turns that into a
	// regular "unavailable" verdict instead of a hang.
	keyringProbe = IsKeyringAvailable
	// probeInteractive reports whether the session looks interactive enough
	// to allow an unlock prompt to be raised. Tests override it.
	probeInteractive = isProbeInteractive
)

// isProbeInteractive reports whether sprout is running interactively enough
// for the auto-detect probe to raise an unlock prompt and persist keyring mode.
// A probe in a non-interactive session can only hang the run (an unlock prompt
// has no human to answer), so it is skipped entirely instead.
func isProbeInteractive() bool {
	if os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != "" {
		return false
	}
	if os.Getenv("SPROUT_DAEMON") != "" || os.Getenv("SPROUT_SERVICE") != "" {
		return false
	}
	// SSH daemon / headless browser environments.
	if strings.TrimSpace(os.Getenv("BROWSER")) == "none" {
		return false
	}
	// Set by the CLI (cmd/root.go) when the invocation is non-interactive
	// (-y/--skip-prompt, --daemon, the serve alias).
	if v := strings.TrimSpace(os.Getenv("SPROUT_NON_INTERACTIVE")); v != "" &&
		!strings.EqualFold(v, "0") && !strings.EqualFold(v, "false") {
		return false
	}
	// Explicit override for tests and diagnostic harnesses that want the
	// probe to run even without a TTY (mirrors SPROUT_FORCE_INTERACTIVE in
	// pkg/agent/edit_approval.go). It only bypasses the TTY check — never
	// the CI/daemon/headless gates above.
	if strings.TrimSpace(os.Getenv("SPROUT_FORCE_INTERACTIVE")) == "1" {
		return true
	}
	// No TTY on stdin: piped/scripted/CI runs.
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// isKeyringAvailableBounded runs the availability probe with a short deadline.
// On timeout the probe is treated as "unavailable" — the probe goroutine may
// leak if the underlying library never returns (nothing can interrupt it),
// but the caller always returns and the process can exit.
func isKeyringAvailableBounded() bool {
	// Capture the probe and timeout in locals before launching the goroutine:
	// a leaked goroutine then holds no reference to the package seam variables,
	// so a test cleanup writing them back cannot race the in-flight probe.
	probe := keyringProbe
	timeout := keyringProbeTimeout

	type result struct{ available bool }
	results := make(chan result, 1)
	go func() { results <- result{probe()} }()

	select {
	case r := <-results:
		return r.available
	case <-time.After(timeout):
		return false
	}
}
