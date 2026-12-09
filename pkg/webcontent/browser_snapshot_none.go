//go:build js

package webcontent

// browser_snapshot_none.go is the WASM stub: the snapshot action needs a
// headless browser.

import "context"

func browseSnapshot(_ context.Context, _ BrowserRenderer, _ string, _ BrowseOptions) (string, error) {
	return "", ErrBrowserUnavailable
}
