package factory

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/platformauth"
)

// seedPlatformSignIn points the config dir at an isolated temp dir and saves
// a sign-in for the mock platform, so Load()/LoadPlatformClient() see it.
func seedPlatformSignIn(t *testing.T, platformURL string) {
	t.Helper()
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	if _, err := platformauth.Save(&platformauth.Login{PlatformURL: platformURL, Email: "me@example.com"}, "spt_test_token"); err != nil {
		t.Fatalf("seeding sign-in: %v", err)
	}
}

func platformMock(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authed := r.Header.Get("Authorization") == "Bearer spt_test_token"
		if !authed {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/internal/llm/v1/models":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{{"id": "managed"}, {"id": "managed-large"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestCreatePlatformProviderUnsigned pins the friendly error for a signed-out
// CLI instead of a half-built provider.
func TestCreatePlatformProviderUnsigned(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	_, err := CreatePlatformProvider("")
	if err == nil {
		t.Fatal("expected an error for a signed-out CLI")
	}
	if !strings.Contains(err.Error(), "sprout login") {
		t.Errorf("error = %q, want it to name `sprout login`", err.Error())
	}
}

// TestCreatePlatformProviderDefaultsToManagedModel pins the default model and
// the endpoint derivation from the sign-in's platform URL.
func TestCreatePlatformProviderDefaultsToManagedModel(t *testing.T) {
	srv := platformMock(t)
	seedPlatformSignIn(t, srv.URL+"/")
	client, err := CreatePlatformProvider("")
	if err != nil {
		t.Fatalf("CreatePlatformProvider: %v", err)
	}
	if got := client.GetModel(); got != "managed" {
		t.Errorf("model = %q, want managed", got)
	}
}

// TestCreatePlatformProviderExplicitModel pins that an explicit model is
// propagated (the platform serves whichever model the account may use).
func TestCreatePlatformProviderExplicitModel(t *testing.T) {
	srv := platformMock(t)
	seedPlatformSignIn(t, srv.URL)
	client, err := CreatePlatformProvider("managed-large")
	if err != nil {
		t.Fatalf("CreatePlatformProvider: %v", err)
	}
	if got := client.GetModel(); got != "managed-large" {
		t.Errorf("model = %q, want managed-large", got)
	}
}

// Signed out, a custom provider named "platform" (the browser agent's
// providers/platform.json, pointing at the platform's chat proxy) is the
// provider, not the CLI sign-in path.
func TestPlatformClientTypeUsesCustomProviderWhenSignedOut(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	if err := configuration.SaveCustomProvider(configuration.CustomProviderConfig{
		Name:      "platform",
		Endpoint:  "https://app.example.com/proxy/chat",
		ModelName: "managed",
	}); err != nil {
		t.Fatalf("saving the custom provider: %v", err)
	}
	client, err := CreateProviderClient(api.PlatformClientType, "managed")
	if err != nil {
		t.Fatalf("CreateProviderClient: %v", err)
	}
	if got := client.GetModel(); got != "managed" {
		t.Errorf("model = %q, want managed", got)
	}
}
