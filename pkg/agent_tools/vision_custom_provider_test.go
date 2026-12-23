//go:build !js

package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/factory"
)

// writeCustomProviderConfig seeds an isolated config dir with one custom
// provider file and config.json (provider_models, when non-empty).
func writeCustomProviderConfig(t *testing.T, name string, providerJSON string, providerModels map[string]string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("SPROUT_CONFIG_DIR", dir)
	if err := os.MkdirAll(filepath.Join(dir, "providers"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "providers", name+".json"), []byte(providerJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	models := ""
	if len(providerModels) > 0 {
		for p, m := range providerModels {
			if models != "" {
				models += ","
			}
			models += `"` + p + `":"` + m + `"`
		}
	}
	cfg := `{"version":"2.1","provider_models":{` + models + `}}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
}

const customVisionProviderJSON = `{
  "name": "vision-custom-test",
  "endpoint": "http://127.0.0.1:1/v1/chat/completions",
  "model_name": "",
  "supports_vision": true
}`

// A custom provider's active model is the user's provider_models selection,
// not its (often empty) model_name. The vision tier must resolve that model
// instead of reporting the provider as not supporting vision.
func TestGetVisionModelForProvider_CustomProviderUsesSelectedModel(t *testing.T) {
	writeCustomProviderConfig(t, "vision-custom-test", customVisionProviderJSON,
		map[string]string{"vision-custom-test": "selected-vision-model"})

	ct := api.ClientType("vision-custom-test")
	if got := GetVisionModelForProvider(ct); got != "selected-vision-model" {
		t.Fatalf("GetVisionModelForProvider = %q, want %q", got, "selected-vision-model")
	}

	ResetVisionModelListCacheForTest()
	t.Cleanup(ResetVisionModelListCacheForTest)
	client, err := CreateVisionClientWithProvider(context.Background(), ct)
	if err != nil {
		t.Fatalf("CreateVisionClientWithProvider: %v", err)
	}
	if client.GetModel() != "selected-vision-model" {
		t.Fatalf("client model = %q, want %q", client.GetModel(), "selected-vision-model")
	}
	if !client.SupportsVision() {
		t.Fatal("client must support vision")
	}
}

func TestCreateVisionClientWithProvider_NoModelConfiguredMessage(t *testing.T) {
	writeCustomProviderConfig(t, "vision-custom-test", customVisionProviderJSON, nil)

	ct := api.ClientType("vision-custom-test")
	_, err := CreateVisionClientWithProvider(context.Background(), ct)
	if err == nil {
		t.Fatal("expected an error when no vision model is configured")
	}
	if !strings.Contains(err.Error(), "no vision model configured") {
		t.Fatalf("error should name the missing model, got: %v", err)
	}
	if strings.Contains(err.Error(), "does not support vision models") {
		t.Fatalf("error must not claim the provider lacks vision support, got: %v", err)
	}
}

func TestCreateVisionClientWithProvider_OptOutMessage(t *testing.T) {
	optOut := `{
  "name": "vision-optout-test",
  "endpoint": "http://127.0.0.1:1/v1/chat/completions",
  "model_name": "some-model",
  "supports_vision": false
}`
	writeCustomProviderConfig(t, "vision-optout-test", optOut,
		map[string]string{"vision-optout-test": "some-model"})

	_, err := CreateVisionClientWithProvider(context.Background(), api.ClientType("vision-optout-test"))
	if err == nil {
		t.Fatal("expected an error for a supports_vision:false provider")
	}
	if !strings.Contains(err.Error(), "does not support vision models") {
		t.Fatalf("error should name the opt-out, got: %v", err)
	}
}

// The user's provider_models selection is the active model even when the
// registry config declares a different default.
func TestGetVisionModelForProvider_SelectedModelBeatsRegistryDefault(t *testing.T) {
	cfgJSON := `{
		"name": "vision-order-selected-test",
		"endpoint": "http://127.0.0.1:1/v1/chat/completions",
		"auth": {"type": "none"},
		"defaults": {"model": "text-only-model"},
		"models": {
			"default_context_limit": 128000,
			"vision_model": "pinned-vision-model",
			"model_info": [
				{"id": "text-only-model", "tags": ["text-only"]},
				{"id": "pinned-vision-model", "tags": ["vision"]},
				{"id": "chosen-vision-model", "tags": ["vision"]}
			]
		}
	}`
	if err := factory.GlobalFactory().LoadConfigFromBytes([]byte(cfgJSON)); err != nil {
		t.Fatalf("seed test provider config: %v", err)
	}
	writeCustomProviderConfig(t, "unused-provider", customVisionProviderJSON,
		map[string]string{"vision-order-selected-test": "chosen-vision-model"})

	if got := GetVisionModelForProvider("vision-order-selected-test"); got != "chosen-vision-model" {
		t.Fatalf("selected vision-capable model must win: got %q, want %q", got, "chosen-vision-model")
	}
}
