//go:build !js

package tools

import (
	"bytes"
	"image"
	_ "image/gif"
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
// is small (icons, logos); a large one — a photo with an alpha channel —
// goes to JPEG, flattened onto white by EncodeJPEG.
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
	}
	var buf bytes.Buffer
	if err := EncodeJPEG(&buf, img, inlineImageJPEGQuality); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/jpeg", nil
}
