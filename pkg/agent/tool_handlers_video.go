package agent

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	tools "github.com/sprout-foundry/sprout/pkg/agent_tools"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/filesystem"
)

// handleReadVideoFile routes a video clip by model capability (#368):
// video-capable models get the clip as a video_url part; vision-only
// models get evenly spaced frames (ffmpeg required); otherwise the
// read is refused with guidance instead of silently dropping the clip.
func handleReadVideoFile(ctx context.Context, a *Agent, filePath string) ([]api.ImageData, string, error) {
	cleanPath, err := filesystem.SafeResolvePathWithBypass(ctx, filePath)
	if err != nil {
		return nil, "", agenterrors.NewTool("read_file", "failed to resolve path", err)
	}
	info, err := os.Stat(cleanPath)
	if err != nil {
		return nil, "", agenterrors.NewTool("read_file", "failed to access file", err).WithDetail("path", cleanPath)
	}
	if info.IsDir() {
		return nil, "", agenterrors.NewInvalidInputError(fmt.Sprintf("path is a directory, not a file: %s", cleanPath), nil)
	}
	if _, err := tools.CheckVideo(cleanPath, info.Size()); err != nil {
		return nil, "", agenterrors.NewInvalidInputError(err.Error(), nil)
	}
	mime := api.VideoMIMEForPath(cleanPath)
	if mime == "" {
		return nil, "", agenterrors.NewInvalidInputError(fmt.Sprintf("unsupported video format: %s", cleanPath), nil)
	}
	client := a.getClient()
	if client == nil {
		return nil, "", agenterrors.NewInvalidInputError(fmt.Sprintf("no model available to read video file: %s", cleanPath), nil)
	}
	if api.SupportsVideo(client) {
		data, err := os.ReadFile(cleanPath)
		if err != nil {
			return nil, "", agenterrors.NewTool("read_file", "failed to read video file", err).WithDetail("path", cleanPath)
		}
		text := fmt.Sprintf("[Video file: %s (%s, %d bytes)]", cleanPath, mime, len(data))
		if dur, derr := tools.NewFrameExtractor().Duration(ctx, cleanPath); derr == nil {
			if w := tools.WarningForDuration(dur); w != "" {
				text = w + "\n" + text
			}
		}
		return []api.ImageData{{Base64: base64.StdEncoding.EncodeToString(data), Type: mime}}, text, nil
	}
	if !api.ResolveVisionCapability(client).AcceptsImages {
		return nil, "", agenterrors.NewInvalidInputError(fmt.Sprintf("model %s does not support video or image input; cannot read video file: %s", client.GetModel(), cleanPath), nil)
	}
	frames, err := tools.NewFrameExtractor().ExtractFrames(ctx, cleanPath, tools.VideoFrameCount)
	if err != nil {
		if err == tools.ErrFFmpegUnavailable {
			return nil, "", agenterrors.NewInvalidInputError(fmt.Sprintf("cannot extract frames from %s: ffmpeg is required for video input on image-only models (install ffmpeg and retry)", cleanPath), nil)
		}
		return nil, "", agenterrors.NewTool("read_file", "failed to extract video frames", err).WithDetail("path", cleanPath)
	}
	images := make([]api.ImageData, 0, len(frames))
	for _, f := range frames {
		images = append(images, api.ImageData{Base64: base64.StdEncoding.EncodeToString(f), Type: "image/jpeg"})
	}
	return images, fmt.Sprintf("[Video file: %s (%s, %d bytes) — model is image-only, showing %d evenly spaced frames extracted with ffmpeg]", cleanPath, mime, info.Size(), len(frames)), nil
}
