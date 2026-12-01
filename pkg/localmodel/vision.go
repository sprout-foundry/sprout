//go:build darwin && arm64 && cgo

package localmodel

// vision.go — image input for models with a vision tower. The engine takes
// images as preprocessed pixels plus a prompt whose chat template carries
// one marker per image; it expands each marker to the image's real token
// count and runs the tower. This file bridges api.Message.Images to that
// path: capability reporting (load-free, from the model's config.json),
// image decoding, and the marker the prompt builder writes.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprout-foundry/sinter/llm"
	"github.com/sprout-foundry/sinter/llm/vision"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

const (
	// localMaxImagesPerRequest bounds the images in one request: each costs
	// up to localImageMaxTokens prompt tokens and a tower pass.
	localMaxImagesPerRequest = 8
	// localMaxImageBytes bounds one image before decoding, as sinter's
	// OpenAI-compatible server does.
	localMaxImageBytes = 4 << 20
	// localImageMaxTokens caps the image's token budget after preprocessing;
	// the preprocessor resizes to fit.
	localImageMaxTokens = 1024
)

// modelDirAcceptsImages reports whether the model in dir has a vision tower,
// from config.json alone so callers need not load the weights.
func modelDirAcceptsImages(dir string) bool {
	if dir == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		return false
	}
	var cfg struct {
		VisionConfig json.RawMessage `json:"vision_config"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return false
	}
	return len(cfg.VisionConfig) > 0 && string(cfg.VisionConfig) != "null"
}

// visionDir is the directory whose capabilities the provider currently
// reports: an explicit target, else the resolved model, else the resident
// one. Empty when nothing is known yet.
func (p *LocalProvider) visionDir() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.targetDir != "" {
		return p.targetDir
	}
	if p.modelDir != "" {
		return p.modelDir
	}
	return ""
}

func (p *LocalProvider) SupportsVision() bool { return modelDirAcceptsImages(p.visionDir()) }

// CannotAcceptImages is the structural veto (api.StructuralVisionCapability):
// true only while the transport really cannot carry images — a text-only
// model. With a vision-tower model loaded the prompt builder emits the
// template's image markers and the engine runs the tower.
func (p *LocalProvider) CannotAcceptImages() bool { return !p.SupportsVision() }

func (p *LocalProvider) VisionCapabilities() api.VisionCapabilities {
	if !p.SupportsVision() {
		return api.VisionCapabilities{}
	}
	caps := api.VisionCapabilitiesDefault()
	caps.MaxImageBytes = localMaxImageBytes
	caps.MaxImageCount = localMaxImagesPerRequest
	return caps
}

func (p *LocalProvider) GetVisionModel() string {
	if !p.SupportsVision() {
		return ""
	}
	return p.GetModel()
}

// localImageParts decodes every image attached to the messages, in message
// order, into the engine's ImagePart form. Assistant-turn images are
// skipped (they are withheld upstream with a note, as the remote providers
// do). Returns nil when there are none.
func localImageParts(model *llm.Model, messages []api.Message) ([]llm.ImagePart, error) {
	var imgs []api.ImageData
	for _, m := range messages {
		if m.Role == "assistant" {
			continue
		}
		imgs = append(imgs, m.Images...)
	}
	if len(imgs) == 0 {
		return nil, nil
	}
	if model.Config().VisionConfig == nil {
		return nil, fmt.Errorf("local provider: %s has no vision tower", model.Config().Arch)
	}
	if len(imgs) > localMaxImagesPerRequest {
		return nil, fmt.Errorf("local provider: %d images in request, the limit is %d", len(imgs), localMaxImagesPerRequest)
	}
	parts := make([]llm.ImagePart, 0, len(imgs))
	for i, img := range imgs {
		raw, err := localImageBytes(img)
		if err != nil {
			return nil, fmt.Errorf("local provider: image %d: %w", i, err)
		}
		decoded, err := vision.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("local provider: image %d: %w", i, err)
		}
		px, err := model.PreprocessImage(decoded, localImageMaxTokens)
		if err != nil {
			return nil, fmt.Errorf("local provider: image %d: %w", i, err)
		}
		parts = append(parts, llm.ImagePart{Pixels: px})
	}
	return parts, nil
}

// localImageBytes resolves an ImageData to raw image bytes: inline base64
// or a data: URL. Remote URLs are refused — the local provider does no
// network fetches (sinter's server takes the same stance).
func localImageBytes(img api.ImageData) ([]byte, error) {
	if b := strings.TrimSpace(img.Base64); b != "" {
		return base64.StdEncoding.DecodeString(b)
	}
	url := strings.TrimSpace(img.URL)
	if url == "" {
		return nil, fmt.Errorf("image has no data")
	}
	if !strings.HasPrefix(url, "data:") {
		return nil, fmt.Errorf("only inline images are supported, got a URL")
	}
	comma := strings.IndexByte(url, ',')
	if comma < 0 || !strings.Contains(url[:comma], ";base64") {
		return nil, fmt.Errorf("malformed image data URL")
	}
	payload := url[comma+1:]
	if len(payload) > localMaxImageBytes*4/3+4 {
		return nil, fmt.Errorf("image exceeds the %d byte limit", localMaxImageBytes)
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return nil, fmt.Errorf("decode base64 image: %w", err)
	}
	if len(raw) > localMaxImageBytes {
		return nil, fmt.Errorf("image exceeds the %d byte limit", localMaxImageBytes)
	}
	return raw, nil
}

// generate runs a generation through the image path when parts is non-empty
// and the plain text path otherwise, so text-only prompts keep the engine's
// bit-identical text path.
func generate(ctx context.Context, model *llm.Model, prompt string, parts []llm.ImagePart, cfg llm.GenerateConfig, onToken func(int)) error {
	if len(parts) == 0 {
		return model.Generate(ctx, prompt, cfg, onToken)
	}
	return model.GenerateMultimodal(ctx, prompt, parts, cfg, onToken)
}

// generateText is generate for callers that want the decoded string.
func generateText(ctx context.Context, model *llm.Model, prompt string, parts []llm.ImagePart, cfg llm.GenerateConfig) (string, error) {
	var ids []int
	if err := generate(ctx, model, prompt, parts, cfg, func(id int) { ids = append(ids, id) }); err != nil {
		return "", err
	}
	return model.DecodeTokenIDs(ids), nil
}

// SendVisionRequest is the vision entry point; images ride on the messages,
// so it is the same request as SendChatRequest.
func (p *LocalProvider) SendVisionRequest(ctx context.Context, messages []api.Message, tools []api.Tool, reasoning string, disableThinking bool) (*api.ChatResponse, error) {
	if !p.SupportsVision() {
		return nil, fmt.Errorf("local provider: the loaded model has no vision tower")
	}
	return p.SendChatRequest(ctx, messages, tools, reasoning, disableThinking)
}

// markImages writes the model's image marker into each message that carries
// images, once per image, before the text — the order the remote providers
// use. The chat template then renders the marker where the engine expects
// to find it. Messages without images are returned as-is.
func markImages(model *llm.Model, messages []api.Message) []api.Message {
	has := false
	for _, m := range messages {
		if m.Role != "assistant" && len(m.Images) > 0 {
			has = true
			break
		}
	}
	if !has {
		return messages
	}
	marker := model.ImageMarker()
	out := make([]api.Message, len(messages))
	copy(out, messages)
	for i := range out {
		if out[i].Role == "assistant" || len(out[i].Images) == 0 {
			continue
		}
		var sb strings.Builder
		for range out[i].Images {
			sb.WriteString(marker)
		}
		sb.WriteString(out[i].Content)
		out[i].Content = sb.String()
	}
	return out
}
