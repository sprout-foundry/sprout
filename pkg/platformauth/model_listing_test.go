package platformauth

import (
	"context"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// seedModelListingSignIn points the config dir at an isolated temp dir and
// saves a sign-in for the mock platform, so Load()/LoadPlatformClient() see
// it — the same setup the factory's platform tests use.
func seedModelListingSignIn(t *testing.T, platformURL string) {
	t.Helper()
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	if _, err := Save(&Login{PlatformURL: platformURL, Email: "me@example.com"}, "spt_tok"); err != nil {
		t.Fatalf("seeding sign-in: %v", err)
	}
}

// TestPlatformModelsProviderListsEndpointModels pins that the signed-in CLI
// lists the platform's own /internal/llm/v1/models — the same listing every
// other provider does — in the endpoint's order, with the empty id dropped.
func TestPlatformModelsProviderListsEndpointModels(t *testing.T) {
	srv := fakePlatform(t, "spt_tok")
	seedModelListingSignIn(t, srv.URL+"/")

	if api.PlatformModelsProvider == nil {
		t.Fatal("api.PlatformModelsProvider not registered — pkg/platformauth init() did not run")
	}
	models, err := api.PlatformModelsProvider(context.Background())
	if err != nil {
		t.Fatalf("PlatformModelsProvider: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("models = %d, want 2", len(models))
	}
	for i, want := range []string{"managed", "managed-large"} {
		if models[i].ID != want {
			t.Errorf("model %d ID = %q, want %q (endpoint order preserved)", i, models[i].ID, want)
		}
		if models[i].Name != want {
			t.Errorf("model %d Name = %q, want %q", i, models[i].Name, want)
		}
		if models[i].Provider != "platform" {
			t.Errorf("model %d Provider = %q, want platform", i, models[i].Provider)
		}
	}
}

// TestGetModelsForProviderCtxListsPlatformModels pins the full dispatch (the
// path the /model picker and the WebUI model modal take) for the platform
// provider: registry miss → canonical-adapter miss → the registered listing.
func TestGetModelsForProviderCtxListsPlatformModels(t *testing.T) {
	srv := fakePlatform(t, "spt_tok")
	seedModelListingSignIn(t, srv.URL)

	models, err := api.GetModelsForProviderCtx(context.Background(), api.PlatformClientType)
	if err != nil {
		t.Fatalf("GetModelsForProviderCtx: %v", err)
	}
	if len(models) != 2 {
		t.Fatalf("models = %d, want 2", len(models))
	}
	if models[0].ID != "managed" {
		t.Errorf("model 0 ID = %q, want managed", models[0].ID)
	}
}

// TestPlatformModelsProviderSignedOut pins that a CLI with no sign-in gets an
// error, not an empty list — the signed-out path must keep failing loudly
// rather than presenting an empty picker as if the platform served nothing.
func TestPlatformModelsProviderSignedOut(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")

	if api.PlatformModelsProvider == nil {
		t.Fatal("api.PlatformModelsProvider not registered — pkg/platformauth init() did not run")
	}
	if _, err := api.PlatformModelsProvider(context.Background()); err == nil {
		t.Error("PlatformModelsProvider should error for a signed-out CLI")
	}
	if _, err := api.GetModelsForProviderCtx(context.Background(), api.PlatformClientType); err == nil {
		t.Error("GetModelsForProviderCtx should error for a signed-out CLI")
	}
}

// TestPlatformModelsProviderEndpointRejects pins that a sign-in the platform
// refuses (401) surfaces as an error, not a silently "valid" list.
func TestPlatformModelsProviderEndpointRejects(t *testing.T) {
	srv := fakePlatform(t, "spt_tok")
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	if _, err := Save(&Login{PlatformURL: srv.URL, Email: "me@example.com"}, "wrong_tok"); err != nil {
		t.Fatalf("seeding sign-in: %v", err)
	}

	if _, err := api.PlatformModelsProvider(context.Background()); err == nil {
		t.Error("PlatformModelsProvider should error when the platform refuses the sign-in")
	}
}
