package configuration

import (
	"sync"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// The platform implicit default: when the sprout CLI is signed in to a
// platform account (`sprout login`) and nothing else is specified — no
// explicit provider, no explicit model, no SPROUT_PROVIDER/SPROUT_MODEL env,
// no persisted last_used_provider — the platform's managed models are the
// default. The callback is set by the platform-auth package (it owns the
// sign-in state) so the configuration package does not import it.
//
// Set with SetPlatformSignInChecker; nil means "no implicit default" (the
// behaviour for signed-out users and for tests that never register a checker).
var (
	platformSignInCheckerMu sync.RWMutex
	platformSignInChecker   func() bool
)

// SetPlatformSignInChecker registers the callback used by
// ResolveProviderModel to decide whether the CLI is signed in to the platform.
func SetPlatformSignInChecker(fn func() bool) {
	platformSignInCheckerMu.Lock()
	defer platformSignInCheckerMu.Unlock()
	platformSignInChecker = fn
}

// PlatformSignedIn reports whether the CLI is signed in to the platform —
// the same check the implicit default and provider listing use. The
// platform's managed models are available without any local API key.
func PlatformSignedIn() bool {
	return platformSignInCheckerHook()
}

func platformSignInCheckerHook() bool {
	platformSignInCheckerMu.RLock()
	defer platformSignInCheckerMu.RUnlock()
	if platformSignInChecker == nil {
		return false
	}
	return platformSignInChecker()
}

// platformDefaultProvider returns the platform's managed provider when the
// CLI is signed in and nothing explicit resolved; otherwise "". modelCandidate
// must be empty (an explicit model steers the resolution itself).
func platformDefaultProvider() (api.ClientType, string) {
	if !platformSignInCheckerHook() {
		return "", ""
	}
	return api.PlatformClientType, ""
}
