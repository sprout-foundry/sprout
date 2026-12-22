//go:build !js

package tools

import (
	"bytes"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
)

// inlineImageMaxEdgePx caps the long edge of attached tool images, matching
// the pasted-image path (visionEmbedMaxEdgePxDefault in pkg/agent). Vision
// encoders downscale larger images anyway, so the extra pixels only cost
// request bytes and, on dynamic-resolution models, image tokens.
const inlineImageMaxEdgePx = 1568

const inlineImageJPEGQuality = 85

// fitInlineImage downscales an image so its long edge is at most maxEdge
// and re-encodes it as JPEG. An image with transparency stays PNG when that
// is small (icons, logos); a large one — a photo with an alpha channel — is
// flattened onto white first, since plain JPEG encoding turns transparent
// areas black.
func fitInlineImage(data []byte, maxEdge int) ([]byte, string, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	b := img.Bounds()
	if long := max(b.Dx(), b.Dy()); long > maxEdge {
		scale := float64(maxEdge) / float64(long)
		w := max(1, int(float64(b.Dx())*scale+0.5))
		h := max(1, int(float64(b.Dy())*scale+0.5))
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.BiLinear.Scale(dst, dst.Rect, img, b, draw.Src, nil)
		img = dst
	}

	if !isOpaque(img) {
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, "", err
		}
		if buf.Len() <= inlineImagePassthroughBytes {
			return buf.Bytes(), "image/png", nil
		}
		img = flattenOntoWhite(img)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: inlineImageJPEGQuality}); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/jpeg", nil
}

func flattenOntoWhite(img image.Image) image.Image {
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Rect, image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Rect, img, b.Min, draw.Over)
	return dst
}

func isOpaque(img image.Image) bool {
	o, ok := img.(interface{ Opaque() bool })
	return ok && o.Opaque()
}
