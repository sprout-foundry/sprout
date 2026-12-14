package tools

import (
	"context"
	"fmt"
	"strings"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

// browserAdapter adapts the webcontent.BrowseURL function to the WebBrowser interface.
type browserAdapter struct {
	lastResult *webcontent.BrowseResult
}

// structuredBrowseResult is implemented by a WebBrowser that keeps the
// structured result of its most recent BrowseURL call, so the handler can
// attach the screenshot files the run wrote without parsing output text.
type structuredBrowseResult interface {
	LastBrowseResult() *webcontent.BrowseResult
}

// LastBrowseResult returns the structured result of the most recent
// BrowseURL call, or nil when the action produced none.
func (a *browserAdapter) LastBrowseResult() *webcontent.BrowseResult {
	return a.lastResult
}

// buildBrowseOptions converts a flexible map[string]any options map into
// webcontent.BrowseOptions. Field extraction mirrors the legacy handler in
// pkg/agent/tool_handlers_browse.go for conformance.
func buildBrowseOptions(opts map[string]any) (webcontent.BrowseOptions, error) {
	if opts == nil {
		opts = make(map[string]any)
	}
	// Extract action (optional, default "text")
	action := "text"
	if v, ok := opts["action"].(string); ok && v != "" {
		action = strings.ToLower(v)
	}

	browseOpts := webcontent.BrowseOptions{
		Action: action,
	}

	// Extract viewport dimensions (int and float64, matching viewportDim)
	if v, ok := numericArg(opts, "viewport_width"); ok {
		browseOpts.ViewportWidth = int(v)
	}
	if v, ok := numericArg(opts, "viewport_height"); ok {
		browseOpts.ViewportHeight = int(v)
	}

	// Extract user agent
	if v, ok := opts["user_agent"].(string); ok {
		browseOpts.UserAgent = v
	}

	// Extract screenshot path
	if v, ok := opts["screenshot_path"].(string); ok {
		browseOpts.ScreenshotPath = v
	}
	if v, ok := opts["session_id"].(string); ok {
		browseOpts.SessionID = v
	}
	if v, ok := opts["persist_session"].(bool); ok {
		browseOpts.PersistSession = v
	}
	if v, ok := opts["close_session"].(bool); ok {
		browseOpts.CloseSession = v
	}
	if v, ok := opts["wait_for_selector"].(string); ok {
		browseOpts.WaitForSelector = v
	}
	if v, ok := numericArg(opts, "wait_timeout_ms"); ok {
		browseOpts.WaitTimeoutMs = int(v)
	}
	if v, ok := opts["capture_dom"].(bool); ok {
		browseOpts.CaptureDOM = v
	}
	if v, ok := opts["capture_text"].(bool); ok {
		browseOpts.CaptureText = v
	}
	if v, ok := opts["include_console"].(bool); ok {
		browseOpts.IncludeConsole = v
	}
	if v, ok := opts["capture_network"].(bool); ok {
		browseOpts.CaptureNetwork = v
	}
	if v, ok := opts["capture_storage"].(bool); ok {
		browseOpts.CaptureStorage = v
	}
	if v, ok := opts["capture_cookies"].(bool); ok {
		browseOpts.CaptureCookies = v
	}
	if v, ok := numericArg(opts, "response_max_chars"); ok {
		browseOpts.ResponseMaxChars = int(v)
	}

	// Extract capture_selectors ([]interface{} → []string)
	if rawSelectors, ok := opts["capture_selectors"].([]interface{}); ok {
		browseOpts.CaptureSelectors = make([]string, 0, len(rawSelectors))
		for _, raw := range rawSelectors {
			if selector, ok := raw.(string); ok && strings.TrimSpace(selector) != "" {
				browseOpts.CaptureSelectors = append(browseOpts.CaptureSelectors, selector)
			}
		}
	}

	// Extract steps ([]interface{} → []webcontent.BrowseStep via JSON marshal/unmarshal)
	if rawSteps, ok := opts["steps"].([]interface{}); ok {
		steps, err := parseBrowseSteps(rawSteps)
		if err != nil {
			return browseOpts, fmt.Errorf("failed to parse browse steps: %w", err)
		}
		browseOpts.Steps = steps
	}

	// Extract cookies (map[string]interface{} → map[string]string)
	if rawCookies, ok := opts["cookies"].(map[string]interface{}); ok && len(rawCookies) > 0 {
		browseOpts.Cookies = make(map[string]string, len(rawCookies))
		for k, v := range rawCookies {
			if sv, ok := v.(string); ok {
				browseOpts.Cookies[k] = sv
			}
		}
	}

	// Extract headers (map[string]interface{} → map[string]string)
	if rawHeaders, ok := opts["headers"].(map[string]interface{}); ok && len(rawHeaders) > 0 {
		browseOpts.Headers = make(map[string]string, len(rawHeaders))
		for k, v := range rawHeaders {
			if sv, ok := v.(string); ok {
				browseOpts.Headers[k] = sv
			}
		}
	}

	// Extract allow_file_url
	if v, ok := opts["allow_file_url"].(bool); ok {
		browseOpts.AllowFileURL = v
	}
	if v, ok := opts["profile"].(string); ok {
		browseOpts.Profile = strings.TrimSpace(v)
	}

	return browseOpts, nil
}

// numericArg reads a numeric argument from the flexible map, accepting the
// int/int64 forms a direct caller can supply in addition to the float64 the
// JSON wire produces. A non-numeric value is ignored rather than failing.
func numericArg(args map[string]any, key string) (float64, bool) {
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

// BrowseURL converts a flexible map[string]any options map into webcontent.BrowseOptions
// then delegates to webcontent.BrowseURL. Field extraction mirrors the legacy handler
// in pkg/agent/tool_handlers_browse.go for conformance.
func (a *browserAdapter) BrowseURL(ctx context.Context, url string, opts map[string]any) (string, error) {
	browseOpts, err := buildBrowseOptions(opts)
	if err != nil {
		return "", err
	}
	browseOpts.Ctx = ctx
	a.lastResult = nil
	// The record is keyed by ctx, so a concurrent browse_url call in the
	// same process cannot hand this one another run's screenshots.
	webcontent.ClearLastBrowseResult(ctx)
	out, err := webcontent.BrowseURL(url, browseOpts)
	if result, ok := webcontent.TakeLastBrowseResult(ctx); ok {
		a.lastResult = result
	}
	return out, err
}

// parseBrowseSteps converts []interface{} to []webcontent.BrowseStep.
//
// The step language has exactly one parser (webcontent.ParseBrowseSteps);
// this is the tools-layer wrapper that maps its plain errors onto the agent
// error taxonomy (invalid input, not retryable). It mirrors the wrapper in
// pkg/agent/tool_handlers_browse.go so both entry points reject the same
// steps with the same classification.
func parseBrowseSteps(rawSteps []interface{}) ([]webcontent.BrowseStep, error) {
	steps, err := webcontent.ParseBrowseSteps(rawSteps)
	if err != nil {
		return nil, agenterrors.NewInvalidInputError(err.Error(), err)
	}
	return steps, nil
}

// NewBrowserAdapter creates a browser adapter instance.
func NewBrowserAdapter() WebBrowser {
	return &browserAdapter{}
}
