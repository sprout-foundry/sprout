//go:build !js

package tools

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func encodeTestPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// opaqueImage is a flat teal image, or deterministic xorshift noise
// (incompressible, so it lands over the passthrough size as PNG) when noisy
// is set.
func opaqueImage(t *testing.T, w, h int, noisy bool) *image.NRGBA {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	x := uint32(2463534242)
	for i := 0; i < len(img.Pix); i += 4 {
		if noisy {
			x ^= x << 13
			x ^= x >> 17
			x ^= x << 5
			binary.LittleEndian.PutUint32(img.Pix[i:], x)
		} else {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2] = 20, 140, 160
		}
		img.Pix[i+3] = 255
	}
	return img
}

func decodedBounds(t *testing.T, data []byte) image.Rectangle {
	t.Helper()
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return image.Rect(0, 0, cfg.Width, cfg.Height)
}

func TestPrepareInlineAttachmentSmallImagePassesThrough(t *testing.T) {
	data := encodeTestPNG(t, opaqueImage(t, 400, 300, false))
	got, mime, err := prepareInlineAttachmentPayload("s.png", data, "image/png")
	if err != nil || mime != "image/png" || !bytes.Equal(got, data) {
		t.Fatalf("small image should attach unchanged: err=%v mime=%s same=%v", err, mime, bytes.Equal(got, data))
	}
}

// A file can be tiny and still huge in pixels; the dimension cap applies
// regardless of file size.
func TestPrepareInlineAttachmentDownscalesLargeDimensions(t *testing.T) {
	data := encodeTestPNG(t, opaqueImage(t, 3000, 2000, false))
	if len(data) > inlineImagePassthroughBytes {
		t.Fatalf("fixture should be under the passthrough size, got %d", len(data))
	}
	got, mime, err := prepareInlineAttachmentPayload("big.png", data, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if b := decodedBounds(t, got); b.Dx() != inlineImageMaxEdgePx || b.Dy() != 1045 {
		t.Errorf("got %dx%d, want %dx1045", b.Dx(), b.Dy(), inlineImageMaxEdgePx)
	}
	if mime != "image/jpeg" {
		t.Errorf("opaque image mime = %s, want image/jpeg", mime)
	}
}

func TestPrepareInlineAttachmentKeepsTransparencyAsPNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2000, 1000)) // fully transparent
	img.SetNRGBA(1000, 500, color.NRGBA{R: 20, G: 140, B: 160, A: 255})
	got, mime, err := prepareInlineAttachmentPayload("icon.png", encodeTestPNG(t, img), "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if mime != "image/png" {
		t.Fatalf("transparent image mime = %s, want image/png", mime)
	}
	dec, err := png.Decode(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, a := dec.At(0, 0).RGBA(); a != 0 {
		t.Errorf("transparent corner became opaque (alpha %d)", a)
	}
}

// The bug this replaces: a PNG just under the old 1MB passthrough went out
// raw, several times the size of a re-encoded multi-MB photo.
func TestPrepareInlineAttachmentReencodesMidSizeImages(t *testing.T) {
	data := encodeTestPNG(t, opaqueImage(t, 800, 400, true))
	if len(data) <= inlineImagePassthroughBytes {
		t.Fatalf("fixture should exceed the passthrough size, got %d", len(data))
	}
	got, mime, err := prepareInlineAttachmentPayload("mid.png", data, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) >= len(data) || mime != "image/jpeg" {
		t.Errorf("mid-size image not re-encoded smaller: %d -> %d bytes, mime %s", len(data), len(got), mime)
	}
}

// A large image with an alpha channel (a photo, not an icon) would stay a
// multi-MB PNG; it is flattened onto white and sent as JPEG instead.
func TestPrepareInlineAttachmentFlattensLargeTransparentImage(t *testing.T) {
	img := opaqueImage(t, 1200, 800, true)
	// A whole transparent corner, checked in its interior, so JPEG blocks
	// cannot bleed the neighbouring noise into the sampled pixel.
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetNRGBA(x, y, color.NRGBA{})
		}
	}
	got, mime, err := prepareInlineAttachmentPayload("photo.png", encodeTestPNG(t, img), "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if mime != "image/jpeg" {
		t.Fatalf("large transparent image mime = %s, want image/jpeg", mime)
	}
	dec, _, err := image.Decode(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := dec.At(8, 8).RGBA(); r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Errorf("transparent pixel flattened to (%d,%d,%d), want near white", r>>8, g>>8, b>>8)
	}
}
