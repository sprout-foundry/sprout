package agent

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	tools "github.com/sprout-foundry/sprout/pkg/agent_tools"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

func handleBrowseURL(ctx context.Context, a *Agent, args map[string]interface{}) (string, error) {
	// Extract url (required)
	url, err := convertToString(args["url"], "url")
	if err != nil {
		return "", agenterrors.NewTool("browse", "failed to convert url parameter", err)
	}

	// Extract action (optional, default "text")
	action := "text"
	if v, ok := args["action"].(string); ok && v != "" {
		action = strings.ToLower(v)
	}

	opts := webcontent.BrowseOptions{
		Ctx:    ctx,
		Action: action,
	}

	// Extract viewport dimensions
	if v, ok := numericArg(args, "viewport_width"); ok {
		opts.ViewportWidth = int(v)
	}
	if v, ok := numericArg(args, "viewport_height"); ok {
		opts.ViewportHeight = int(v)
	}

	// Extract user agent
	if v, ok := args["user_agent"].(string); ok {
		opts.UserAgent = v
	}

	// Extract screenshot path
	if v, ok := args["screenshot_path"].(string); ok {
		opts.ScreenshotPath = v
	}
	if v, ok := args["session_id"].(string); ok {
		opts.SessionID = v
	}
	if v, ok := args["persist_session"].(bool); ok {
		opts.PersistSession = v
	}
	if v, ok := args["close_session"].(bool); ok {
		opts.CloseSession = v
	}
	if v, ok := args["wait_for_selector"].(string); ok {
		opts.WaitForSelector = v
	}
	if v, ok := numericArg(args, "wait_timeout_ms"); ok {
		opts.WaitTimeoutMs = int(v)
	}
	if v, ok := args["capture_dom"].(bool); ok {
		opts.CaptureDOM = v
	}
	if v, ok := args["capture_text"].(bool); ok {
		opts.CaptureText = v
	}
	if v, ok := args["include_console"].(bool); ok {
		opts.IncludeConsole = v
	}
	if v, ok := args["capture_network"].(bool); ok {
		opts.CaptureNetwork = v
	}
	if v, ok := args["capture_storage"].(bool); ok {
		opts.CaptureStorage = v
	}
	if v, ok := args["capture_cookies"].(bool); ok {
		opts.CaptureCookies = v
	}
	if v, ok := numericArg(args, "response_max_chars"); ok {
		opts.ResponseMaxChars = int(v)
	}
	if rawSelectors, ok := args["capture_selectors"].([]interface{}); ok {
		opts.CaptureSelectors = make([]string, 0, len(rawSelectors))
		for _, raw := range rawSelectors {
			if selector, ok := raw.(string); ok && strings.TrimSpace(selector) != "" {
				opts.CaptureSelectors = append(opts.CaptureSelectors, selector)
			}
		}
	}
	if v, ok := args["profile"].(string); ok {
		opts.Profile = strings.TrimSpace(v)
	}
	if rawSteps, ok := args["steps"].([]interface{}); ok {
		steps, err := parseBrowseSteps(rawSteps)
		if err != nil {
			return "", agenterrors.NewTool("browse", "failed to parse browse steps", err)
		}
		opts.Steps = steps
	}

	// A persistent profile drives its own page and stored sign-in state: the
	// certificate/session/cookie/header knobs would fight it.
	if strings.TrimSpace(opts.Profile) != "" {
		if err := legacyProfileArgsError(args); err != nil {
			return "", agenterrors.NewInvalidInputError(err.Error(), err)
		}
	}
	// Validate screenshot_path for screenshot action
	if action == "screenshot" && opts.ScreenshotPath == "" {
		return "", agenterrors.NewInvalidInputError("screenshot_path is required for action=screenshot", nil)
	}
	if opts.ScreenshotPath != "" {
		if _, err := filepath.Abs(opts.ScreenshotPath); err != nil {
			return "", agenterrors.NewTool("browse", "invalid screenshot_path", err)
		}
	}

	a.Logger().Debug("Browsing URL: %s action=%s viewport=%dx%d\n", url, action, opts.ViewportWidth, opts.ViewportHeight)

	result, err := webcontent.BrowseURL(url, opts)
	if err != nil {
		return "", classifyBrowseError(err, url, action)
	}

	return result, nil
}

// legacyProfileArgsError mirrors the browse_url handler's profile-conflict
// validation so the legacy execution path admits the same calls.
func legacyProfileArgsError(args map[string]interface{}) error {
	return tools.ValidateProfileArgs(args)
}

// numericArg reads a numeric argument from the flexible map, accepting the
// int/int64 forms a direct caller can supply in addition to the float64 the
// JSON wire produces. A non-numeric value is ignored rather than failing.
func numericArg(args map[string]interface{}, key string) (float64, bool) {
	switch v := args[key].(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint64:
		return float64(v), true
	}
	return 0, false
}

// classifyBrowseError maps a browse failure onto the agent's error taxonomy.
//
// A transient network fault (connection reset, timeout, empty response) is
// worth another attempt — the same URL usually loads moments later, and a
// hard failure makes the agent give up on a page that is perfectly reachable.
// A deterministic failure (bad scheme, refused connection, no such host, a
// missing element) is not: retrying only delays the answer, so it stays a
// plain error the agent reports rather than retries.
func classifyBrowseError(err error, url, action string) error {
	msg := fmt.Sprintf("failed to browse URL %s (action=%s)", url, action)
	if webcontent.IsTransientNavigationError(err) {
		return agenterrors.NewNetwork(msg, err)
	}
	return agenterrors.Wrapf(err, "%s", msg)
}

// parseBrowseSteps converts []interface{} to []webcontent.BrowseStep.
//
// The step language has exactly one parser (webcontent.ParseBrowseSteps);
// this is the agent-layer wrapper that maps its plain errors onto the agent
// error taxonomy (invalid input, not retryable) so a bad verb fails before
// any browser work rather than being retried.
func parseBrowseSteps(rawSteps []interface{}) ([]webcontent.BrowseStep, error) {
	steps, err := webcontent.ParseBrowseSteps(rawSteps)
	if err != nil {
		return nil, agenterrors.NewInvalidInputError(err.Error(), err)
	}
	return steps, nil
}
