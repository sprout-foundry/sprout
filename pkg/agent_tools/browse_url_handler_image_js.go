//go:build js

package tools

import "context"

// attachScreenshotIfRequested is a WASM stub. Image attachment runs through
// the inline path (prepareInlineAttachmentPayload), which is not available
// under GOOS=js/wasm, so screenshot attachment is a no-op here. The model
// still receives the screenshot path and can fall back to read_file if needed.
func attachScreenshotIfRequested(_ context.Context, _ ToolEnv, _ map[string]any, _ *ToolResult) {
}
