//go:build js

package tools

// registerBrowserProfileTool is a WASM stub. browser_profile drives
// headed, login-persistent Chromium with a managed display, which is not
// available in WASM builds — the tool is not registered there.
func registerBrowserProfileTool() []ToolHandler {
	return nil
}
