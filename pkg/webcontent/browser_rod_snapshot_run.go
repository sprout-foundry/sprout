//go:build !js

// browser_rod_snapshot_run.go wires the snapshot action to a navigated page:
// it runs the same navigation workflow Run does, inventories the page, and
// optionally captures the top-level screenshot.
package webcontent

import (
	"context"
	"fmt"

	"github.com/go-rod/rod"
)

// pageRunner is the renderer capability the snapshot action needs: navigate
// a page for the given options and hand it back still open.
type pageRunner interface {
	navigate(ctx context.Context, url string, opts BrowseOptions) (*rod.Page, string, func(), error)
}

// runBrowsePage navigates a page for the given options and hands it to fn
// before it is closed.
func runBrowsePage(ctx context.Context, browser BrowserRenderer, url string, opts BrowseOptions, fn func(*rodPage) error) error {
	runner, ok := browser.(pageRunner)
	if !ok {
		return ErrBrowserUnavailable
	}
	// This is the only timeout wrapper on the snapshot path: navigate does
	// not wrap its own ctx, and Run() — the other caller of navigate — owns
	// the outer wrapper on its own path. Do not add a third.
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	page, _, cleanup, err := runner.navigate(ctx, url, opts)
	if err != nil {
		return err
	}
	defer cleanup()
	return fn(page)
}

// rodPage is the concrete page type handed to the snapshot callback; the
// untagged browse.go names it without importing rod.
type rodPage = rod.Page

// browseSnapshot runs the navigated-page workflow (steps included) and
// returns the accessibility-style element inventory as JSON. It is
// browser-only; the untagged BrowseURL dispatches here.
func browseSnapshot(ctx context.Context, browser BrowserRenderer, url string, opts BrowseOptions) (string, error) {
	shot := opts.ScreenshotPath
	opts.ScreenshotPath = ""
	opts.Action = "snapshot"
	var encoded string
	err := runBrowsePage(ctx, browser, url, opts, func(page *rodPage) error {
		if shot != "" {
			if err := capturePageScreenshot(page, shot); err != nil {
				return fmt.Errorf("capture screenshot: %w", err)
			}
		}
		snap, err := captureSnapshot(page)
		if err != nil {
			return fmt.Errorf("snapshot page: %w", err)
		}
		encoded, err = marshalSnapshot(snap)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("failed to run browser for snapshot: %w", err)
	}
	if shot != "" {
		encoded += fmt.Sprintf("\n\nScreenshot saved to: %s", shot)
	}
	return encoded, nil
}
