//go:build !js

package tools

// registerBrowserProfileTool registers the browser_profile tool, which
// requires a host-side headed browser (Rod/Chromium) — it is not available
// in WASM builds.
func registerBrowserProfileTool() []ToolHandler {
	return []ToolHandler{
		&browserProfileHandler{},
	}
}
