//go:build darwin && arm64 && cgo

package localmodel

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// lfm3Provider returns the process-local provider pinned to LFM3-VL-2B,
// skipped unless the model is installed. SPROUT_LFM3_MODEL selects a specific
// installed variant (e.g. a tuned directory) instead of the catalog default.
func lfm3Provider(t *testing.T) *LocalProvider {
	t.Helper()
	id := "lfm3-vl-2b"
	if v := os.Getenv("SPROUT_LFM3_MODEL"); v != "" {
		id = v
	}
	status, err := ResolveModelID(id)
	if err != nil {
		t.Skipf("resolve %s: %v", id, err)
	}
	if !status.Installed {
		t.Skipf("%s not installed at %s", id, status.Dir)
	}
	p := GetLocalProvider()
	if err := p.SetModel(id); err != nil {
		t.Fatalf("SetModel: %v", err)
	}
	t.Cleanup(func() { _ = p.SetModel("") })
	return p
}

// pngDataURL builds a 64x64 PNG of a solid color as a data URL.
func pngDataURL(c color.Color) string {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

// TestLiveLFM3VisionCapability checks the capability gate reports vision
// for the vision-tower model and refuses it for a text-only one.
func TestLiveLFM3VisionCapability(t *testing.T) {
	p := lfm3Provider(t)
	if !p.SupportsVision() {
		t.Fatal("SupportsVision = false for LFM3-VL, want true")
	}
	if p.CannotAcceptImages() {
		t.Fatal("CannotAcceptImages = true for LFM3-VL, want false")
	}
	caps := p.VisionCapabilities()
	if caps.MaxImageCount != localMaxImagesPerRequest || caps.MaxImageBytes != localMaxImageBytes {
		t.Fatalf("caps = %+v", caps)
	}
}

// TestLiveLFM3VisionChat drives the real provider with an image attached to
// a user message: the marker must reach the prompt, the vision tower must
// run, and the model must describe the image.
func TestLiveLFM3VisionChat(t *testing.T) {
	p := lfm3Provider(t)
	red := pngDataURL(color.RGBA{R: 220, G: 30, B: 30, A: 255})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	resp, err := p.SendChatRequest(ctx, []api.Message{
		{Role: "user", Content: "What color is this image? Answer with one word.", Images: []api.ImageData{{URL: red}}},
	}, nil, "", true)
	if err != nil {
		t.Fatalf("SendChatRequest: %v", err)
	}
	out := strings.ToLower(resp.Choices[0].Message.Content)
	t.Logf("vision reply: %q", out)
	if !strings.Contains(out, "red") {
		t.Errorf("expected the model to see red, got %q", out)
	}
}

// TestLiveLFM3TextOnlyUnaffected checks the text path still works with the
// vision-capable model loaded: no images, no marker, plain answer.
func TestLiveLFM3TextOnlyUnaffected(t *testing.T) {
	p := lfm3Provider(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	resp, err := p.SendChatRequest(ctx, []api.Message{
		{Role: "user", Content: "What is the capital of France? Answer in one word."},
	}, nil, "", true)
	if err != nil {
		t.Fatalf("SendChatRequest: %v", err)
	}
	out := strings.ToLower(resp.Choices[0].Message.Content)
	if !strings.Contains(out, "paris") {
		t.Errorf("expected Paris, got %q", out)
	}
}

// TestLiveLFM3VisionRefusedOnTextModel checks images are refused up front
// for a model without a vision tower, with a clear error rather than a
// silent drop.
func TestLiveLFM3VisionRefusedOnTextModel(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_LFM3_TEXTREFUSE") != "1" {
		t.Skip("SPROUT_LIVE_LFM3_TEXTREFUSE not set")
	}
	p := GetLocalProvider()
	if err := p.SetModel("minicpm5-2b"); err != nil {
		t.Skipf("minicpm5-2b: %v", err)
	}
	t.Cleanup(func() { _ = p.SetModel("") })
	if p.SupportsVision() {
		t.Fatal("SupportsVision = true for minicpm5-2b, want false")
	}
	red := pngDataURL(color.RGBA{R: 220, G: 30, B: 30, A: 255})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, err := p.SendChatRequest(ctx, []api.Message{
		{Role: "user", Content: "hi", Images: []api.ImageData{{URL: red}}},
	}, nil, "", true)
	if err == nil {
		t.Fatal("expected an error sending an image to a text-only model")
	}
	t.Logf("refused: %v", err)
}
