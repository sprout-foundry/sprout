//go:build !js

package tools

import (
	"bytes"
	"fmt"
	"image"
)

const (
	// inlineImagePassthroughBytes: payloads at or under this size whose
	// dimensions are within inlineImageMaxEdgePx attach raw — no
	// decode/re-encode, so small screenshots keep their exact pixels.
	inlineImagePassthroughBytes = 256 << 10
	// inlineImageMaxReadBytes: files larger than this are never read — no
	// optimization can make a 100MB file fit the per-image cap, and reading
	// it would only spike memory.
	inlineImageMaxReadBytes = 100 << 20
	// inlineImagePayloadCapBytes: hard post-optimization cap for one inline
	// image (raw bytes; ~1.33x in base64). A safety net: at
	// inlineImageMaxEdgePx a re-encoded image is typically 100-300KB.
	inlineImagePayloadCapBytes = 2 << 20
)

// prepareInlineAttachmentPayload prepares raw image bytes for inline
// multimodal attachment. Small images within the dimension cap pass through
// untouched; anything larger or wider is downscaled to inlineImageMaxEdgePx
// and re-encoded (fitInlineImage), and only an image still over the
// per-image cap runs the OptimizeImageData quality cascade. This keeps bulk
// image turns (a turn that reads a dozen images) small enough to stay under
// a provider's body limit (413) and its image-token cost down.
//
// A non-nil err means the image cannot be represented within the cap —
// an oversized format the stdlib cannot decode (webp/avif), or still over
// after the optimization cascade. Callers degrade to their text-only
// result (analysis output, summary, or an error note), never to a raw
// oversized payload.
func prepareInlineAttachmentPayload(path string, data []byte, mimeType string) ([]byte, string, error) {
	if len(data) > inlineImageMaxReadBytes {
		return nil, "", fmt.Errorf("image %d bytes exceeds the %d MB read cap for inline attachment", len(data), inlineImageMaxReadBytes>>20)
	}
	oversized := false
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		oversized = max(cfg.Width, cfg.Height) > inlineImageMaxEdgePx
	}
	if !oversized && len(data) <= inlineImagePassthroughBytes {
		return data, mimeType, nil
	}
	if fitted, fittedMime, err := fitInlineImage(data, inlineImageMaxEdgePx); err == nil && (oversized || len(fitted) < len(data)) {
		data, mimeType = fitted, fittedMime
	}
	if len(data) <= inlineImagePayloadCapBytes {
		return data, mimeType, nil
	}

	optimized, optMime, optErr := OptimizeImageData(path, data)
	if optErr != nil || len(optimized) == 0 {
		optimized, optMime = data, mimeType
	}
	if len(optimized) > inlineImagePayloadCapBytes {
		return nil, "", fmt.Errorf("image %d bytes exceeds the %d MB inline attachment cap after optimization", len(optimized), inlineImagePayloadCapBytes>>20)
	}
	return optimized, optMime, nil
}
