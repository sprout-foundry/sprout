//go:build !js

package tools

import (
	"context"
	"os"

	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

// maxBrowseAttachments bounds how many screenshots one browse_url call
// attaches, so a long step list cannot flood the model's context.
const maxBrowseAttachments = 3

// attachScreenshotIfRequested is the nonjs path: every screenshot the run
// produced — the top-level screenshot_path (whatever the action) and each
// screenshot_selector step's file — is attached inline exactly the way
// read_file attaches an image, so a vision-capable primary sees them without
// a separate read_file call. Best-effort: never fails the tool, and a file
// that cannot be stat-ed is skipped.
func attachScreenshotIfRequested(ctx context.Context, env ToolEnv, args map[string]any, result *ToolResult) {
	for _, path := range browseScreenshotPaths(args, result.StructuredOut) {
		if len(result.Images) >= maxBrowseAttachments {
			return
		}
		if _, statErr := os.Stat(path); statErr != nil {
			continue
		}
		attachment := buildImageAttachment(ctx, path)
		result.Images = append(result.Images, attachment.Images...)
	}
}

// browseScreenshotPaths lists the screenshot files a run reported, in
// execution order: the top-level screenshot first, then the element
// screenshots. It reads the structured browse result when the caller
// supplied one, and otherwise falls back to the screenshot_path argument.
func browseScreenshotPaths(args map[string]any, structured any) []string {
	var paths []string
	add := func(p string) {
		if p == "" {
			return
		}
		for _, seen := range paths {
			if seen == p {
				return
			}
		}
		paths = append(paths, p)
	}

	if browse, ok := structured.(*webcontent.BrowseResult); ok && browse != nil {
		add(browse.ScreenshotPath)
		for _, p := range browse.ElementScreenshots {
			add(p)
		}
	}
	if len(paths) == 0 {
		if sp, ok := args["screenshot_path"].(string); ok {
			add(sp)
		}
	}
	return paths
}
