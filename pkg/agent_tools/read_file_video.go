package tools

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/filesystem"
)

func (h *readFileHandler) handleVideo(ctx context.Context, env ToolEnv, path string) (ToolResult, error) {
	cleanPath, err := filesystem.SafeResolvePathWithBypass(ctx, path)
	if err != nil {
		return ToolResult{Output: "", IsError: true}, fmt.Errorf("resolve video path: %w", err)
	}
	info, err := os.Stat(cleanPath)
	if err != nil {
		return ToolResult{Output: "", IsError: true}, fmt.Errorf("access video file: %w", err)
	}
	if info.IsDir() {
		return ToolResult{Output: "", IsError: true}, fmt.Errorf("path is a directory, not a file: %s", cleanPath)
	}
	if _, err := CheckVideo(cleanPath, info.Size()); err != nil {
		return ToolResult{Output: "", IsError: true}, err
	}
	mime := api.VideoMIMEForPath(cleanPath)
	if mime == "" {
		return ToolResult{Output: "", IsError: true}, fmt.Errorf("unsupported video format: %s", cleanPath)
	}
	if env.PrimaryAcceptsVideo != nil && env.PrimaryAcceptsVideo() {
		data, err := os.ReadFile(cleanPath)
		if err != nil {
			return ToolResult{Output: "", IsError: true}, fmt.Errorf("read video file: %w", err)
		}
		text := fmt.Sprintf("[Video file: %s (%s, %d bytes)]", cleanPath, mime, len(data))
		if dur, derr := NewFrameExtractor().Duration(ctx, cleanPath); derr == nil {
			if w := WarningForDuration(dur); w != "" {
				text = w + "\n" + text
			}
		}
		return ToolResult{
			Output:     text,
			Images:     []ImageData{{Base64: base64.StdEncoding.EncodeToString(data), MIMEType: mime}},
			TokenUsage: int64(estimateTokenUsage(text)),
		}, nil
	}
	if env.PrimaryAcceptsImages == nil || env.PrimaryAcceptsImages() {
		frames, err := NewFrameExtractor().ExtractFrames(ctx, cleanPath, VideoFrameCount)
		if err != nil {
			if err == ErrFFmpegUnavailable {
				return ToolResult{
					Output:  fmt.Sprintf("[video %s — ffmpeg is required for video input on image-only models (install ffmpeg and retry)]", cleanPath),
					IsError: true,
				}, err
			}
			return ToolResult{Output: "", IsError: true}, fmt.Errorf("extract video frames: %w", err)
		}
		images := make([]ImageData, 0, len(frames))
		for _, f := range frames {
			images = append(images, ImageData{Base64: base64.StdEncoding.EncodeToString(f), MIMEType: "image/jpeg"})
		}
		text := fmt.Sprintf("[Video file: %s (%s, %d bytes) — model is image-only, showing %d evenly spaced frames extracted with ffmpeg]", cleanPath, mime, info.Size(), len(frames))
		return ToolResult{Output: text, Images: images, TokenUsage: int64(estimateTokenUsage(text))}, nil
	}
	return ToolResult{
		Output:  fmt.Sprintf("[video %s — model does not support video or image input; cannot read video file]", cleanPath),
		IsError: true,
	}, fmt.Errorf("model does not support video or image input: %s", cleanPath)
}
