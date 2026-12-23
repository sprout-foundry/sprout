package agent

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// A pasted image with transparency is resized and re-encoded as JPEG; its
// transparent areas must come out white, not black.
func TestResizeImageForVisionEmbedFlattensTransparency(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2400, 1200)) // fully transparent
	img.SetNRGBA(1200, 600, color.NRGBA{R: 20, G: 140, B: 160, A: 255})

	got, err := resizeImageForVisionEmbed(encodePNG(t, img), 1568)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(bytes.NewReader(got))
	if err != nil {
		t.Fatalf("resized paste should be JPEG: %v", err)
	}
	if r, g, b, _ := dec.At(0, 0).RGBA(); r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Errorf("transparent corner encoded as (%d,%d,%d), want white", r>>8, g>>8, b>>8)
	}
}
