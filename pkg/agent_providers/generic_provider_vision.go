package providers

import (
	"context"
	"fmt"
	"strings"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

// reconcileVisionCapability is the SP-140 Phase 2 verify-and-remember hook
// wrapping both GenericProvider chat paths. Image-bearing requests record
// what the provider actually did: capability-shaped 4xx rejections write a
// short-TTL known-false entry and trigger one text-only retry (with images
// stripped and annotated) so the turn completes instead of erroring;
// successes write a long-TTL known-true entry. The resolver reads these as
// its top-precedence layer, so misconfigured providers self-correct on
// first contact. Recording is best-effort and never alters the response
// contract beyond the rejection retry.
func (p *GenericProvider) reconcileVisionCapability(messages []api.Message, resp *api.ChatResponse, err error, retry func([]api.Message) (*api.ChatResponse, error)) (*api.ChatResponse, error) {
	if !api.MessagesHaveImages(messages) {
		return resp, err
	}

	if err != nil {
		if !api.IsVisionCapabilityRejection(err) {
			return resp, err // transient/auth/other — never learn from these
		}
		api.RecordVisionAcceptance(p.GetProvider(), p.GetModel(), false)

		// Reroute, don't fail: strip the images, tell the model why, retry
		// once. If the retry also fails, surface the ORIGINAL capability
		// error — it is the more accurate diagnosis.
		stripped := api.StripImagesWithNote(messages)
		if resp2, err2 := retry(stripped); err2 == nil {
			return resp2, nil
		}
		return resp, err
	}

	api.RecordVisionAcceptance(p.GetProvider(), p.GetModel(), true)
	return resp, nil
}

// RecoversFromVisionRejection reports that this provider strips images and
// retries once after a capability rejection (see reconcileVisionCapability),
// which is what makes the resolver's optimistic attach safe.
func (p *GenericProvider) RecoversFromVisionRejection() bool { return true }

// SupportsVision returns whether the current model can accept image input.
//
// Almost every current model is multimodal, so vision is the default and a
// provider must opt out. Resolution:
//  1. An explicit supports_vision: false turns vision off for the entire
//     provider. This is for a transport that cannot carry image parts at
//     all, not for a model that merely hasn't been catalogued yet.
//  2. If the current model is listed in model_info AND that entry names a
//     modality, the tag list is authoritative: a "text-only" tag withholds
//     vision, a "vision" tag grants it. A model_info entry that says nothing
//     about modality is not a veto — it just has no opinion.
//  3. Otherwise vision is assumed. An unlisted model, or a listed one with
//     no modality tags, gets images optimistically; the send path verifies
//     on first contact and remembers the real answer (SP-140 Phase 2), so a
//     wrong guess costs one stripped retry rather than a silently dropped
//     image.
func (p *GenericProvider) SupportsVision() bool {
	if !p.config.Models.SeesImages() {
		return false
	}

	p.mu.RLock()
	currentModel := strings.TrimSpace(p.model)
	p.mu.RUnlock()
	if currentModel == "" {
		currentModel = strings.TrimSpace(p.config.Defaults.Model)
	}
	if currentModel == "" {
		return true
	}

	// Per-model entry: authoritative only when it states a modality.
	if mi := p.config.GetModelInfo(currentModel); mi != nil {
		if verdict, known := ModelInfoVisionVerdict(*mi); known {
			return verdict
		}
	}

	return true
}

// ModelInfoVisionVerdict reads one model_info entry's modality tags.
// known is false when the entry names no modality at all, which is not a
// veto — an entry that only lists "coding" and "tools" has no opinion on
// images, and treating that silence as "no vision" is what made the old
// opt-in default drop images for uncatalogued models.
func ModelInfoVisionVerdict(modelInfo ModelInfo) (verdict, known bool) {
	// Text-only wins over a stray vision tag: an explicit modality
	// restriction is the more specific statement.
	for _, tag := range modelInfo.Tags {
		switch strings.ToLower(strings.TrimSpace(tag)) {
		case "text-only", "text_only", "textonly", "no-vision", "no_vision":
			return false, true
		}
	}
	for _, tag := range modelInfo.Tags {
		if strings.EqualFold(strings.TrimSpace(tag), "vision") {
			return true, true
		}
	}
	return false, false
}

// GetVisionModel returns the vision model
func (p *GenericProvider) GetVisionModel() string {
	if p.config.Models.VisionModel != "" {
		return p.config.Models.VisionModel
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.model // Fallback to current model
}

// SendVisionRequest sends a vision request (for providers that support it)
func (p *GenericProvider) SendVisionRequest(ctx context.Context, messages []api.Message, tools []api.Tool, reasoning string, disableThinking bool) (*api.ChatResponse, error) {
	if !p.SupportsVision() {
		return nil, agenterrors.NewValidation(fmt.Sprintf("provider %s does not support vision", p.config.Name), nil)
	}

	// Use vision model if specified
	visionModel := p.GetVisionModel()
	p.mu.RLock()
	currentModel := p.model
	p.mu.RUnlock()
	if visionModel != currentModel {
		p.mu.Lock()
		originalModel := p.model
		p.model = visionModel
		p.mu.Unlock()
		defer func() {
			p.mu.Lock()
			p.model = originalModel
			p.mu.Unlock()
		}()
	}

	return p.SendChatRequest(ctx, messages, tools, reasoning, disableThinking)
}

// buildMultiModalContent creates a multi-part content array for messages with images.
//
// When VISION_CACHE_IMAGES is enabled (default true for models that
// support prompt caching, like Anthropic Claude 3.5 Sonnet/GPT-4o/etc.),
// each image URL block carries `cache_control: {type: "ephemeral"}`. This
// marks the image for prompt caching — the provider will cache the
// image tokens across consecutive requests with the same image, which
// dramatically reduces cost on multi-turn image-heavy conversations
// (e.g. vision OCR of multi-page PDFs where the user asks several
// follow-up questions about the images).
//
// The cache_control key is placed inside the image_url object so
// providers that don't use the new top-level array form (e.g. OpenAI
// image_url blocks) still get the right wire format.
// ModelInfoVideoVerdict reads one model_info entry's video tags. known is
// false when the entry names no video modality (a "video" grant, or a
// text-only/no-video restriction).
func ModelInfoVideoVerdict(modelInfo ModelInfo) (verdict, known bool) {
	for _, tag := range modelInfo.Tags {
		switch strings.ToLower(strings.TrimSpace(tag)) {
		case "text-only", "text_only", "textonly", "no-video", "no_video", "novideo":
			return false, true
		}
	}
	for _, tag := range modelInfo.Tags {
		if strings.EqualFold(strings.TrimSpace(tag), "video") {
			return true, true
		}
	}
	return false, false
}

// SupportsVideo reports whether the current model can accept video input.
// Video is opt-in (unlike vision's optimistic default): only an explicit
// "video" tag grants it, and a "video" tag implies vision. Uncatalogued
// models are treated as video-incapable so clips fall back to frame
// extraction rather than failing on the wire.
func (p *GenericProvider) SupportsVideo() bool {
	if !p.config.Models.SeesImages() {
		return false
	}
	p.mu.RLock()
	currentModel := strings.TrimSpace(p.model)
	p.mu.RUnlock()
	if currentModel == "" {
		currentModel = strings.TrimSpace(p.config.Defaults.Model)
	}
	if currentModel == "" {
		return false
	}
	if mi := p.config.GetModelInfo(currentModel); mi != nil {
		if verdict, known := ModelInfoVideoVerdict(*mi); known {
			return verdict
		}
	}
	return false
}

func (p *GenericProvider) buildMultiModalContent(text string, images []api.ImageData) interface{} {
	parts := make([]map[string]interface{}, 0, len(images)+1)
	cacheImages := visionCacheImagesEnabled()

	// Anthropic recommends placing all image blocks BEFORE any text blocks
	// for best cost/quality. We preserve relative order within each type.
	// (https://docs.anthropic.com/en/docs/build-with-claude/vision)

	// Add media parts first
	for _, img := range images {
		if api.IsVideoMIME(img.Type) {
			videoURL := p.buildImageURL(img)
			if videoURL == "" {
				continue
			}
			parts = append(parts, map[string]interface{}{
				"type":      "video_url",
				"video_url": map[string]interface{}{"url": videoURL},
			})
			continue
		}
		imageURL := p.buildImageURL(img)
		if imageURL == "" {
			// Skip invalid images - caller should ensure valid image data
			continue
		}
		imageBlock := map[string]interface{}{
			"type": "image_url",
			"image_url": map[string]interface{}{
				"url": imageURL,
			},
		}
		if cacheImages {
			imageBlock["cache_control"] = map[string]string{"type": "ephemeral"}
		}
		parts = append(parts, imageBlock)
	}

	// Add text part after images
	if strings.TrimSpace(text) != "" {
		parts = append(parts, map[string]interface{}{
			"type": "text",
			"text": text,
		})
	}

	if len(parts) == 0 {
		return text // Fall back to text if no valid parts
	}
	return parts
}

// buildImageURL constructs the image URL from either a URL or base64 data
func (p *GenericProvider) buildImageURL(img api.ImageData) string {
	imageURL := strings.TrimSpace(img.URL)
	if imageURL == "" && strings.TrimSpace(img.Base64) != "" {
		mimeType := strings.TrimSpace(img.Type)
		if mimeType == "" {
			mimeType = "image/png"
		}
		imageURL = "data:" + mimeType + ";base64," + img.Base64
	}
	return imageURL
}
