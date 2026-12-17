package webcontent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// effectiveCtx returns opts.Ctx if non-nil, otherwise context.Background().
func effectiveCtx(opts BrowseOptions) context.Context {
	if opts.Ctx != nil {
		return opts.Ctx
	}
	return context.Background()
}

// resolveLocalFileURL repairs a malformed file:// URL. Models write
// "file://design/mockup.html" meaning the relative path "design/mockup.html";
// the "host" that URL parses is in fact the path's first segment, and Chromium
// cannot navigate it (net::ERR_INVALID_URL). A proper file:// URL is kept
// as written ("file:///abs/path", "file://localhost/path"); a
// loopback-hosted file:// URL is kept too; anything else is resolved against
// the working directory and turned into a well-formed absolute file URL.
func resolveLocalFileURL(raw string) string {
	rest := raw
	if len(raw) >= 7 && strings.ToLower(raw[:7]) == "file://" {
		rest = raw[7:]
	}
	if strings.HasPrefix(rest, "/") {
		return raw
	}
	if i := strings.Index(rest, "/"); i > 0 {
		host := strings.ToLower(rest[:i])
		if host == "localhost" || host == "127.0.0.1" || host == "[::1]" || host == "::1" {
			return raw
		}
	}
	abs, err := filepath.Abs(rest)
	if err != nil {
		return raw
	}
	return (&url.URL{Scheme: "file", Path: filepath.ToSlash(abs)}).String()
}

// BrowseURL performs browser-based actions on a URL (screenshots, DOM capture, text extraction).
// It requires the browser build tag and a headless browser (Chromium).
func BrowseURL(url string, opts BrowseOptions) (string, error) {
	if url == "" {
		return "", fmt.Errorf("URL cannot be empty")
	}
	lower := strings.ToLower(url)
	if strings.HasPrefix(lower, "file://") {
		url = resolveLocalFileURL(url)
		lower = strings.ToLower(url)
	}
	isFile := strings.HasPrefix(lower, "file://")
	if !isFile && !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return "", fmt.Errorf("URL must start with http://, https://, or file:// (with allow_file_url=true), got: %s", url)
	}
	if isFile && !opts.AllowFileURL {
		return "", fmt.Errorf("file:// URLs require allow_file_url=true")
	}

	ctx := effectiveCtx(opts)
	browser := GetGlobalBrowser()

	switch opts.Action {
	case "screenshot":
		if opts.ScreenshotPath == "" {
			return "", fmt.Errorf("screenshot_path is required for action=screenshot")
		}
		if hasAdvancedBrowseOptions(opts) {
			_, err := browser.Run(ctx, url, opts)
			if err != nil {
				return "", fmt.Errorf("failed to run browser for screenshot: %w", err)
			}
			return fmt.Sprintf("Screenshot saved to: %s", opts.ScreenshotPath), nil
		}
		err := browser.Screenshot(ctx, url, opts.ScreenshotPath, opts.ViewportWidth, opts.ViewportHeight, opts.UserAgent)
		if err != nil {
			return "", fmt.Errorf("failed to screenshot URL %s: %w", url, err)
		}
		return fmt.Sprintf("Screenshot saved to: %s", opts.ScreenshotPath), nil

	case "dom":
		if hasAdvancedBrowseOptions(opts) {
			result, err := browser.Run(ctx, url, mergeInspectDefaults(opts, false, true))
			if err != nil {
				return "", fmt.Errorf("failed to run browser for DOM capture: %w", err)
			}
			return result.DOM, nil
		}
		return browser.CaptureDOM(ctx, url, opts.ViewportWidth, opts.ViewportHeight, opts.UserAgent)

	case "text", "":
		if hasAdvancedBrowseOptions(opts) {
			result, err := browser.Run(ctx, url, mergeInspectDefaults(opts, true, false))
			if err != nil {
				return "", fmt.Errorf("failed to run browser for text capture: %w", err)
			}
			return result.VisibleText, nil
		}
		html, err := browser.CaptureDOM(ctx, url, opts.ViewportWidth, opts.ViewportHeight, opts.UserAgent)
		if err != nil {
			return "", fmt.Errorf("failed to capture DOM for URL %s: %w", url, err)
		}
		return HTMLToText(html), nil

	case "inspect", "interact":
		result, err := browser.Run(ctx, url, mergeInspectDefaults(opts, true, false))
		if err != nil {
			return "", fmt.Errorf("failed to run browser for inspect: %w", err)
		}
		encoded, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return "", fmt.Errorf("marshal browse result: %w", err)
		}
		return string(encoded), nil

	case "snapshot":
		return browseSnapshot(ctx, browser, url, opts)

	default:
		return "", fmt.Errorf("unknown action: %s (valid: %s)", opts.Action, strings.Join(BrowseActions(), ", "))
	}
}

func hasAdvancedBrowseOptions(opts BrowseOptions) bool {
	return strings.TrimSpace(opts.WaitForSelector) != "" ||
		strings.TrimSpace(opts.SessionID) != "" ||
		strings.TrimSpace(opts.Profile) != "" ||
		opts.PersistSession ||
		opts.CloseSession ||
		len(opts.Steps) > 0 ||
		len(opts.CaptureSelectors) > 0 ||
		len(opts.Cookies) > 0 ||
		len(opts.Headers) > 0 ||
		opts.AllowFileURL ||
		opts.CaptureDOM ||
		opts.CaptureText ||
		opts.IncludeConsole ||
		opts.CaptureNetwork ||
		opts.CaptureStorage ||
		opts.CaptureCookies ||
		opts.ResponseMaxChars > 0
}

func mergeInspectDefaults(opts BrowseOptions, captureText bool, captureDOM bool) BrowseOptions {
	out := opts
	if captureText {
		out.CaptureText = true
	}
	if captureDOM {
		out.CaptureDOM = true
	}
	if !out.CaptureText && !out.CaptureDOM && len(out.CaptureSelectors) == 0 {
		out.CaptureText = true
	}
	if opts.Action == "inspect" || opts.Action == "interact" {
		out.IncludeConsole = true
		out.CaptureNetwork = true
	}
	if opts.Action == "inspect" {
		out.CaptureStorage = true
		out.CaptureCookies = true
	}
	return out
}
