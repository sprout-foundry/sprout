//go:build !js

// browser_rod_profile.go provides the profile-scoped navigation path for the
// go-rod based BrowserRenderer: a named, headed, on-disk browser profile
// instead of a stateless incognito context.

package webcontent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/go-rod/rod"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

// navigateProfile opens the internal page of a named headed browser profile,
// enforces the profile's declared domain scope, navigates and applies the
// shared viewport/UA/instrumentation setup. The page is owned by the profile
// and is NOT closed by cleanup — the instance persists for the next call.
func (r *rodRenderer) navigateProfile(ctx context.Context, url string, opts BrowseOptions) (*rod.Page, string, func(), error) {
	// A profile owns its page and sign-in state; the incognito/session
	// machinery would fight it. Reject directly rather than silently ignore.
	if strings.TrimSpace(opts.SessionID) != "" {
		return nil, "", nil, agenterrors.NewInvalidInputError("profile cannot be combined with session_id", nil)
	}
	if opts.PersistSession || opts.CloseSession {
		return nil, "", nil, agenterrors.NewInvalidInputError("profile cannot be combined with persist_session/close_session", nil)
	}
	if len(opts.Cookies) > 0 || len(opts.Headers) > 0 {
		return nil, "", nil, agenterrors.NewInvalidInputError("profile cannot be combined with cookies or headers", nil)
	}
	mgr, err := r.profileManager()
	if err != nil {
		return nil, "", nil, fmt.Errorf("open browser profile: %w", err)
	}
	inst, err := mgr.Launch(ctx, strings.TrimSpace(opts.Profile))
	if err != nil {
		return nil, "", nil, fmt.Errorf("launch browser profile: %w", err)
	}
	host, err := URLHost(url)
	if err != nil {
		return nil, "", nil, agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q navigation refused: %v", inst.Name, err), err)
	}
	if !HostInScope(host, inst.Scope) {
		return nil, "", nil, agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q is scoped to %s; refusing to navigate to %s", inst.Name, strings.Join(inst.Scope, ", "), host), nil)
	}

	page := inst.Page
	var removeInstrumentation func() error
	unhook := func() {
		if removeInstrumentation != nil {
			_ = removeInstrumentation()
			removeInstrumentation = nil
		}
	}
	cleanup := func() {
		unhook()
	}

	if err := applyViewportAndUA(page, opts.ViewportWidth, opts.ViewportHeight, opts.UserAgent); err != nil {
		cleanup()
		return nil, "", nil, fmt.Errorf("apply viewport settings: %w", err)
	}

	if opts.IncludeConsole || opts.CaptureNetwork {
		hook, err := page.EvalOnNewDocument(browserInstrumentationScript)
		if err != nil {
			cleanup()
			return nil, "", nil, fmt.Errorf("install browser instrumentation: %w", err)
		}
		removeInstrumentation = hook
	}

	// Cookie and header injection is rejected in profile mode by the caller:
	// it would override the sign-in state the profile exists to persist.

	// A profile page is persistent: a call for the URL the page is already on
	// continues the live page (an open in-page dialog, a half-filled form)
	// instead of reloading it. A fresh load takes a reload step or another
	// URL. A native browser dialog (alert/confirm/prompt) is not handled by
	// the browse path and blocks page scripts; the capture is bounded by the
	// call's deadline so such a page times out instead of hanging.
	if !profilePageIsAt(page, url) {
		if err := navigateWithRetry(page, url); err != nil {
			cleanup()
			return nil, "", nil, fmt.Errorf("navigate to %s: %w", url, err)
		}
	}
	// Best-effort settle: a live page that never goes idle is not fatal.
	waitStableTolerant(page)

	if err := waitForSelectorIfNeeded(page, opts.WaitForSelector, opts.WaitTimeoutMs); err != nil {
		cleanup()
		return nil, "", nil, fmt.Errorf("wait for selector: %w", err)
	}

	return page, inst.Name, cleanup, nil
}

// profileManager resolves the profile manager for this renderer: a renderer
// given its own root (tests) uses that, otherwise the process-wide manager
// shared with the browser_profile tool.
func (r *rodRenderer) profileManager() (*ProfileManager, error) {
	if r.profiles != nil {
		return r.profiles, nil
	}
	return GetGlobalProfileManager()
}

// profilePageIsAt reports whether the live profile page is already on url,
// so the call can continue the page instead of reloading it. A page whose
// info cannot be read is treated as not there.
func profilePageIsAt(page *rod.Page, url string) bool {
	info, err := page.Info()
	if err != nil {
		return false
	}
	return SameBrowseURL(info.URL, url)
}

// profileStepGuard enforces the profile-specific navigation and fill rules:
// navigate steps must stay inside the profile's scope and fill/type steps
// must never fill a password input. The element lookup result is reused by
// the step itself, so a selector that will fail is left to the step.
func (r *rodRenderer) profileStepGuard(page *rod.Page, opts BrowseOptions, step BrowseStep, timeout time.Duration) error {
	mgr, err := r.profileManager()
	if err != nil {
		return err
	}
	inst := mgr.FindLiveInstance(opts.Profile)
	if inst == nil {
		return fmt.Errorf("profile %q is not running", opts.Profile)
	}
	action, err := NormalizeBrowseStepAction(step.Action, step.Selector)
	if err != nil {
		return err
	}
	switch action {
	case "navigate":
		target := strings.TrimSpace(step.Value)
		targetHost, err := URLHost(target)
		if err != nil {
			return agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q navigation refused: %v", inst.Name, err), err)
		}
		if !HostInScope(targetHost, inst.Scope) {
			return agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q is scoped to %s; refusing to navigate to %s", inst.Name, strings.Join(inst.Scope, ", "), targetHost), nil)
		}
	case "fill", "type":
		selector := strings.TrimSpace(step.Selector)
		if selector == "" {
			return fmt.Errorf("profile %q %s step requires a selector", inst.Name, action)
		}
		// Refuse on positive evidence only, but fail closed when the check
		// itself cannot complete: a guard that silently passes is not a guard.
		res, err := page.Timeout(timeout).Eval(`(sel) => {
			const isPassword = (el) => {
				if (!el || !el.matches) return false;
				try {
					return el.matches('input[type=password], textarea[type=password]');
				} catch (e) { return false; }
			};
			const walk = (root) => {
				let direct;
				try { direct = root.querySelectorAll(sel); } catch (e) { return 'error'; }
				for (const el of direct) {
					if (isPassword(el)) return 'password';
				}
				let hosts;
				try { hosts = root.querySelectorAll('*'); } catch (e) { return 'error'; }
				for (const host of hosts) {
					const root2 = host.shadowRoot;
					if (root2) {
						const found = walk(root2);
						if (found === 'password') return 'password';
						if (found === 'error') return 'error';
					}
				}
				return '';
			};
			return walk(document);
		}`, selector)
		if err != nil || res == nil || res.Value.Nil() {
			return fmt.Errorf("profile %q %s: password guard could not evaluate %q: %w", inst.Name, action, selector, err)
		}
		if res.Value.Str() == "password" {
			return agenterrors.NewInvalidInputError(fmt.Sprintf("profile %q %s refused: %q is a password field. Sign-in is always human-driven; the agent never fills passwords", inst.Name, action, selector), nil)
		}
		if res.Value.Str() == "error" {
			return fmt.Errorf("profile %q %s: password guard could not resolve %q (invalid selector or shadow-root scan failure)", inst.Name, action, selector)
		}
	}
	return nil
}
