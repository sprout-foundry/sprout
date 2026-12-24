package tools

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestReadFile_VideoHandler(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(p, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Video-capable primary: inline base64 clip, video MIME.
	res, err := (&readFileHandler{}).Execute(context.Background(), ToolEnv{PrimaryAcceptsVideo: func() bool { return true }}, map[string]any{"path": p})
	if err != nil {
		t.Fatalf("video-capable read errored: %v (%q)", err, res.Output)
	}
	if len(res.Images) != 1 || res.Images[0].MIMEType != "video/mp4" || res.Images[0].Base64 == "" {
		t.Fatalf("expected 1 inline video/mp4 image, got %+v", res.Images)
	}
	// Image-only primary without ffmpeg: frame fallback reports missing ffmpeg.
	res, err = (&readFileHandler{}).Execute(context.Background(), ToolEnv{PrimaryAcceptsImages: func() bool { return true }}, map[string]any{"path": p})
	if err == nil || !res.IsError {
		t.Fatalf("expected ffmpeg-unavailable error, got err=%v res=%+v", err, res)
	}
	// No image/video capability: refused, not silently dropped.
	if _, err = (&readFileHandler{}).Execute(context.Background(), ToolEnv{PrimaryAcceptsImages: func() bool { return false }}, map[string]any{"path": p}); err == nil {
		t.Fatal("expected refusal for non-vision model")
	}
}
