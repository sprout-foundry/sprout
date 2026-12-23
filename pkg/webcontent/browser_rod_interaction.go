//go:build !js

// browser_rod_interaction.go provides the Run() method and all step execution
// helpers for the go-rod based BrowserRenderer implementation.

package webcontent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/proto"
)

func (r *rodRenderer) Run(ctx context.Context, url string, opts BrowseOptions) (*BrowseResult, error) {
	// The record is keyed by the caller's ctx, not the timeout-wrapped one:
	// the adapter clears and takes with the caller's ctx, so a key mismatch
	// would leave the screenshots unreachable.
	callerCtx := ctx
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	page, sessionID, cleanup, err := r.navigate(ctx, url, opts)
	if err != nil {
		return nil, err
	}
	defer cleanup()
	result, err := r.collectResult(ctx, page, opts)
	if err != nil {
		return nil, err
	}
	result.SessionID = sessionID
	recordLastBrowseResult(callerCtx, result)
	return result, nil
}

// navigate opens a page (a persistent session's page when requested),
// applies the options and navigates. The caller runs cleanup when done with
// the page.
func (r *rodRenderer) navigate(ctx context.Context, url string, opts BrowseOptions) (*rod.Page, string, func(), error) {
	if strings.TrimSpace(opts.Profile) != "" {
		return r.navigateProfile(ctx, url, opts)
	}
	persistentSession := opts.PersistSession || strings.TrimSpace(opts.SessionID) != "" || opts.CloseSession
	var (
		page      *rod.Page
		sessionID string
		cleanup   func()
	)
	var removeInstrumentation func() error
	unhook := func() {
		if removeInstrumentation != nil {
			_ = removeInstrumentation()
			removeInstrumentation = nil
		}
	}

	if persistentSession {
		r.reapSessions(time.Now())
		session, err := r.acquireSession(ctx, opts.SessionID)
		if err != nil {
			return nil, "", nil, fmt.Errorf("acquire browser session: %w", err)
		}
		page = session.page
		sessionID = session.id
		cleanup = func() {
			unhook()
			session.lastUsed = time.Now()
			session.mu.Unlock()
			if opts.CloseSession {
				_ = r.closeSessionByID(session.id)
			}
		}
	} else {
		incognito, tempPage, err := r.openIncognitoPage(ctx)
		if err != nil {
			return nil, "", nil, fmt.Errorf("open browser page: %w", err)
		}
		page = tempPage
		cleanup = func() {
			unhook()
			_ = page.Close()
			_ = incognito.Close()
		}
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

	if err := injectCookiesAndHeaders(page, url, opts); err != nil {
		cleanup()
		return nil, "", nil, fmt.Errorf("inject cookies/headers: %w", err)
	}

	if err := navigateWithRetry(page, url); err != nil {
		cleanup()
		return nil, "", nil, fmt.Errorf("navigate to %s: %w", url, err)
	}
	// Best-effort settle: a busy page that never goes idle is not fatal;
	// collectResult captures the DOM as it stands.
	waitStableTolerant(page)

	if err := waitForSelectorIfNeeded(page, opts.WaitForSelector, opts.WaitTimeoutMs); err != nil {
		cleanup()
		return nil, "", nil, fmt.Errorf("wait for selector: %w", err)
	}

	return page, sessionID, cleanup, nil
}

// collectResult runs the steps on the navigated page and assembles the
// structured result Run returns.
func (r *rodRenderer) collectResult(ctx context.Context, page *rod.Page, opts BrowseOptions) (*BrowseResult, error) {
	result := &BrowseResult{}

	profileScoped := strings.TrimSpace(opts.Profile) != ""
	for i, step := range opts.Steps {
		timeout := defaultWaitTimeout
		if opts.WaitTimeoutMs > 0 {
			timeout = time.Duration(opts.WaitTimeoutMs) * time.Millisecond
		}
		if profileScoped {
			if err := r.profileStepGuard(page, opts, step, timeout); err != nil {
				return nil, fmt.Errorf("step[%d] %s: %w", i, step.Action, err)
			}
		}
		if err := executeBrowseStep(page, step, opts.WaitTimeoutMs, result); err != nil {
			return nil, fmt.Errorf("step[%d] %s: %w", i, step.Action, err)
		}
	}

	// The capture is bounded by the call's deadline: with the profile page
	// continued between calls, a native JS dialog left open blocks page
	// scripts, and an unbounded eval would hang the call instead of timing
	// out.
	page = page.Context(ctx)

	// Let the render settle before capturing: a click can leave the app
	// animating or fetching, and capturing mid-transition records a frame
	// that never matches the steady state the next call will see.
	if opts.ScreenshotPath != "" && len(opts.Steps) > 0 {
		waitStableTolerant(page)
	}

	info, err := page.Info()
	if err != nil {
		return nil, fmt.Errorf("page info: %w", err)
	}
	result.FinalURL = info.URL
	result.Title = info.Title
	if readyState, err := evalToJSONString(page, `() => document.readyState`); err == nil {
		result.ReadyState = strings.Trim(readyState, "\"")
	}
	if urls := collectNewTabURLs(page); len(urls) > 0 {
		result.NewTabURLs = urls
	}

	if opts.ScreenshotPath != "" {
		if err := r.captureCurrentPageScreenshot(page, opts.ScreenshotPath); err != nil {
			return nil, fmt.Errorf("capture screenshot: %w", err)
		}
		result.ScreenshotPath = opts.ScreenshotPath
	}

	if len(opts.CaptureSelectors) > 0 {
		captures, err := captureSelectors(page, opts.CaptureSelectors, opts.ResponseMaxChars)
		if err != nil {
			return nil, fmt.Errorf("capture selectors: %w", err)
		}
		result.SelectorCaptures = captures
	}

	if opts.CaptureDOM {
		html, err := page.HTML()
		if err != nil {
			return nil, fmt.Errorf("get HTML: %w", err)
		}
		result.DOM = truncateForBrowseResult(html, domLimit(opts.ResponseMaxChars))
	}

	if opts.CaptureText {
		html, err := page.HTML()
		if err != nil {
			return nil, fmt.Errorf("get HTML for text extraction: %w", err)
		}
		result.VisibleText = truncateForBrowseResult(HTMLToText(html), textLimit(opts.ResponseMaxChars))
	}

	if opts.IncludeConsole || opts.CaptureNetwork {
		consoleMessages, pageErrors, networkRequests, err := captureBrowserDiagnostics(page)
		if err != nil {
			return nil, fmt.Errorf("capture browser diagnostics: %w", err)
		}
		if opts.IncludeConsole {
			result.ConsoleMessages = truncateStringSlice(consoleMessages, 40, textLimit(opts.ResponseMaxChars))
			result.PageErrors = truncateStringSlice(pageErrors, 40, textLimit(opts.ResponseMaxChars))
		}
		if opts.CaptureNetwork {
			result.NetworkRequests = truncateNetworkRequests(markCORSBlockedRequests(networkRequests), 50, textLimit(opts.ResponseMaxChars))
		}
		result.CORSIssues = truncateStringSlice(detectCORSIssues(consoleMessages, pageErrors, networkRequests), 20, textLimit(opts.ResponseMaxChars))
	}
	if opts.CaptureCookies {
		cookies, err := captureStorageMap(page, `() => {
			const value = document.cookie || '';
			const out = {};
			for (const pair of value.split(';')) {
				if (!pair.trim()) continue;
				const idx = pair.indexOf('=');
				const key = idx >= 0 ? pair.slice(0, idx).trim() : pair.trim();
				const val = idx >= 0 ? pair.slice(idx + 1).trim() : '';
				out[key] = val;
			}
			return out;
		}`)
		if err != nil {
			return nil, fmt.Errorf("capture cookies: %w", err)
		}
		result.Cookies = cookies
	}
	if opts.CaptureStorage {
		localStorage, err := captureStorageMap(page, `() => Object.fromEntries(Object.entries(localStorage))`)
		if err != nil {
			return nil, fmt.Errorf("capture localStorage: %w", err)
		}
		sessionStorage, err := captureStorageMap(page, `() => Object.fromEntries(Object.entries(sessionStorage))`)
		if err != nil {
			return nil, fmt.Errorf("capture sessionStorage: %w", err)
		}
		result.LocalStorage = localStorage
		result.SessionStorage = sessionStorage
	}

	return result, nil
}

func waitForSelectorIfNeeded(page *rod.Page, selector string, timeoutMs int) error {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return nil
	}
	timeout := defaultWaitTimeout
	if timeoutMs > 0 {
		timeout = time.Duration(timeoutMs) * time.Millisecond
	}
	if _, err := page.Timeout(timeout).Element(selector); err != nil {
		return fmt.Errorf("wait for selector %q: %w", selector, err)
	}
	return nil
}

// browseStepHandler performs one browse step action. It mirrors the
// browseStepX function signatures in browser_rod_steps.go.
type browseStepHandler func(page *rod.Page, step BrowseStep, timeout time.Duration, record func(string), result *BrowseResult) error

// browseStepHandlers maps every canonical step verb (webcontent.browseStepActions)
// to its implementation. It is the dispatch table for executeBrowseStep, and
// the drift guard in browse_steps_actions_browser_test.go asserts its keys are
// exactly BrowseStepActions() — a verb must be added in both places.
var browseStepHandlers = map[string]browseStepHandler{
	"assert_selector":     browseStepAssertSelector,
	"assert_text":         browseStepAssertText,
	"assert_title":        browseStepAssertTitle,
	"assert_url":          browseStepAssertURL,
	"back":                browseStepBack,
	"click":               browseStepClick,
	"eval":                browseStepEval,
	"fill":                browseStepFill,
	"forward":             browseStepForward,
	"hover":               browseStepHover,
	"navigate":            browseStepNavigate,
	"press":               browseStepPress,
	"reload":              browseStepReload,
	"screenshot_selector": browseStepScreenshotSelector,
	"scroll_to":           browseStepScrollTo,
	"sleep":               browseStepSleep,
	"type":                browseStepType,
	"wait_for":            browseStepWaitFor,
	"wait_for_function":   browseStepWaitForFunction,
	"wait_for_text":       browseStepWaitForText,
}

func executeBrowseStep(page *rod.Page, step BrowseStep, timeoutMs int, result *BrowseResult) error {
	action, err := NormalizeBrowseStepAction(step.Action, step.Selector)
	if err != nil {
		return err
	}

	timeout := defaultWaitTimeout
	if timeoutMs > 0 {
		timeout = time.Duration(timeoutMs) * time.Millisecond
	}

	record := func(description string) {
		if result != nil {
			result.Actions = append(result.Actions, description)
		}
	}

	handler, ok := browseStepHandlers[action]
	if !ok {
		return fmt.Errorf("unknown browse step action: %s", step.Action)
	}
	return handler(page, step, timeout, record, result)
}

func requireElement(page *rod.Page, selector string, timeout time.Duration) (*rod.Element, error) {
	selector = strings.TrimSpace(selector)
	if selector == "" {
		return nil, fmt.Errorf("selector is required")
	}
	el, err := page.Timeout(timeout).Element(selector)
	if err != nil {
		return nil, fmt.Errorf("find selector %q: %w", selector, err)
	}
	return el, nil
}

func pressPageKey(page *rod.Page, raw string) error {
	key, err := lookupInputKey(raw)
	if err != nil {
		return fmt.Errorf("lookup input key: %w", err)
	}
	if err := page.Keyboard.Press(key); err != nil {
		return fmt.Errorf("press key %q: %w", raw, err)
	}
	if err := page.Keyboard.Release(key); err != nil {
		return fmt.Errorf("release key %q: %w", raw, err)
	}
	return nil
}

func lookupInputKey(raw string) (input.Key, error) {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case "enter", "return":
		return input.Enter, nil
	case "escape", "esc":
		return input.Escape, nil
	case "tab":
		return input.Tab, nil
	case "space", "spacebar":
		return input.Space, nil
	case "arrowleft", "left":
		return input.ArrowLeft, nil
	case "arrowright", "right":
		return input.ArrowRight, nil
	case "arrowup", "up":
		return input.ArrowUp, nil
	case "arrowdown", "down":
		return input.ArrowDown, nil
	case "backspace":
		return input.Backspace, nil
	case "delete":
		return input.Delete, nil
	}
	if len(raw) == 1 {
		return input.Key([]rune(raw)[0]), nil
	}
	return 0, fmt.Errorf("unsupported key %q", raw)
}

func captureSelectors(page *rod.Page, selectors []string, responseMaxChars int) ([]SelectorCapture, error) {
	captures := make([]SelectorCapture, 0, len(selectors))
	for _, selector := range selectors {
		selector = strings.TrimSpace(selector)
		if selector == "" {
			continue
		}
		elements, err := page.Elements(selector)
		if err != nil {
			return nil, fmt.Errorf("capture selector %q: %w", selector, err)
		}
		capture := SelectorCapture{
			Selector: selector,
			Found:    len(elements) > 0,
			Count:    len(elements),
		}
		if len(elements) > 0 {
			first := elements[0]
			text, _ := first.Text()
			html, _ := first.HTML()
			value, _ := first.Attribute("value")
			capture.Text = truncateForBrowseResult(text, textLimit(responseMaxChars))
			capture.HTML = truncateForBrowseResult(html, domLimit(responseMaxChars))
			if value != nil {
				capture.Value = truncateForBrowseResult(*value, textLimit(responseMaxChars))
			}
			if state, err := first.Eval(`() => {
				const rect = this.getBoundingClientRect();
				const style = window.getComputedStyle(this);
				return {
					visible: !!(rect.width || rect.height || this.getClientRects().length) && style.visibility !== 'hidden' && style.display !== 'none',
					enabled: !this.disabled,
					box: { x: rect.x, y: rect.y, width: rect.width, height: rect.height }
				};
			}`); err == nil && state != nil {
				var parsed struct {
					Visible bool       `json:"visible"`
					Enabled bool       `json:"enabled"`
					Box     ElementBox `json:"box"`
				}
				if err := json.Unmarshal([]byte(state.Value.JSON("", "")), &parsed); err == nil {
					capture.Visible = parsed.Visible
					capture.Enabled = parsed.Enabled
					capture.BoundingBox = &parsed.Box
				}
			}
			capture.Attributes = make(map[string]string)
			for _, attr := range []string{"id", "class", "name", "role", "href", "aria-label"} {
				v, _ := first.Attribute(attr)
				if v != nil && *v != "" {
					capture.Attributes[attr] = truncateForBrowseResult(*v, 256)
				}
			}
			if len(capture.Attributes) == 0 {
				capture.Attributes = nil
			}
		}
		captures = append(captures, capture)
	}
	return captures, nil
}

func injectCookiesAndHeaders(page *rod.Page, targetURL string, opts BrowseOptions) error {
	if len(opts.Headers) > 0 {
		dict := make([]string, 0, len(opts.Headers)*2)
		for k, v := range opts.Headers {
			dict = append(dict, k, v)
		}
		_, err := page.SetExtraHeaders(dict)
		if err != nil {
			return fmt.Errorf("set extra headers: %w", err)
		}
	}

	if len(opts.Cookies) == 0 {
		return nil
	}

	parsed, err := url.Parse(targetURL)
	if err != nil {
		return fmt.Errorf("parse target URL for cookies: %w", err)
	}
	domain := parsed.Hostname()
	if domain == "" {
		domain = "localhost"
	}

	cookies := make([]*proto.NetworkCookieParam, 0, len(opts.Cookies))
	for name, value := range opts.Cookies {
		cookies = append(cookies, &proto.NetworkCookieParam{
			Name:   name,
			Value:  value,
			Domain: domain,
			Path:   "/",
		})
	}
	if err := page.SetCookies(cookies); err != nil {
		return fmt.Errorf("set cookies: %w", err)
	}

	return nil
}

// collectNewTabURLs returns the URLs of popup windows the main page opened
// during the run. It is best-effort: a failure to enumerate targets is not
// worth failing the run — the agent can still work with the final page.
func collectNewTabURLs(page *rod.Page) []string {
	if page == nil || page.Browser() == nil {
		return nil
	}
	res, err := proto.TargetGetTargets{}.Call(page.Browser())
	if err != nil {
		return nil
	}
	return newTabURLsFromTargetInfos(res.TargetInfos, page.TargetID)
}
