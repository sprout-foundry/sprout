package tools

import (
	"image"
	"image/draw"
	"image/jpeg"
	"io"
)

// EncodeJPEG encodes img as JPEG, first flattening any transparency onto a
// white background. JPEG has no alpha channel: encoded as-is, transparent
// areas come out black, hiding dark strokes on icons and logos.
func EncodeJPEG(w io.Writer, img image.Image, quality int) error {
	if !isOpaque(img) {
		img = flattenOntoWhite(img)
	}
	return jpeg.Encode(w, img, &jpeg.Options{Quality: quality})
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
