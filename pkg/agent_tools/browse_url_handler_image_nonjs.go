//go:build !js

package tools

import (
	"context"
	"os"
)

// attachScreenshotIfRequested is the nonjs path: when the user asked for a
// screenshot and the file exists, attach it inline exactly the way read_file
// attaches an image — the same pixels through the same inline-attachment
// path — so a vision-capable primary sees the screenshot without a separate
// read_file call. Best-effort: never fails the tool.
func attachScreenshotIfRequested(ctx context.Context, env ToolEnv, args map[string]any, result *ToolResult) {
	action, ok := args["action"].(string)
	if !ok || action != "screenshot" {
		return
	}
	sp, ok := args["screenshot_path"].(string)
	if !ok || sp == "" {
		return
	}
	if _, statErr := os.Stat(sp); statErr != nil {
		return
	}
	attachment := buildImageAttachment(ctx, sp)
	if len(attachment.Images) == 0 {
		return
	}
	result.Images = append(result.Images, attachment.Images...)
}
