package tools

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestEncodeJPEGFlattensTransparencyOntoWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64)) // fully transparent
	img.SetNRGBA(32, 32, color.NRGBA{R: 20, G: 140, B: 160, A: 255})

	var buf bytes.Buffer
	if err := EncodeJPEG(&buf, img, 85); err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := dec.At(0, 0).RGBA(); r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
		t.Errorf("transparent pixel encoded as (%d,%d,%d), want white", r>>8, g>>8, b>>8)
	}
}

func TestEncodeJPEGLeavesOpaqueImagesAlone(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 0, 0, 0, 255
	}
	var buf bytes.Buffer
	if err := EncodeJPEG(&buf, img, 85); err != nil {
		t.Fatal(err)
	}
	dec, err := jpeg.Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := dec.At(10, 10).RGBA(); r>>8 > 15 || g>>8 > 15 || b>>8 > 15 {
		t.Errorf("opaque black pixel encoded as (%d,%d,%d), want black", r>>8, g>>8, b>>8)
	}
}
