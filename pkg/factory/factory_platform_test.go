package factory

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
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

// TestCreatePlatformProviderIncludesToolCallID pins the wire format the
// platform's managed path serves: a tool-result message in a tool-heavy
// history must carry its tool_call_id on the wire. Without the conversion the
// CLI drops it, and the platform mis-parses the history — the same turns the
// browser's managed-platform path serves cleanly with this conversion.
func TestCreatePlatformProviderIncludesToolCallID(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/llm/v1/chat/completions" {
			gotBody, _ = io.ReadAll(r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
			fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			return
		}
		if r.URL.Path == "/internal/llm/v1/models" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "managed"}}})
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	seedPlatformSignIn(t, srv.URL+"/")

	client, err := CreatePlatformProvider("managed")
	if err != nil {
		t.Fatalf("CreatePlatformProvider: %v", err)
	}
	messages := []api.Message{
		{Role: "system", Content: "You are a coding assistant."},
		{Role: "user", Content: "Please read the file."},
		{Role: "assistant", ToolCalls: []api.ToolCall{{
			ID:       "call-1",
			Type:     "function",
			Function: api.ToolCallFunction{Name: "read_file", Arguments: `{"path":"pkg/main.go"}`},
		}}},
		{Role: "tool", Content: "package main", ToolCallID: "call-1"},
	}
	if _, err := client.SendChatRequestStream(context.Background(), messages, nil, "", false, nil); err != nil {
		t.Fatalf("SendChatRequestStream: %v", err)
	}
	if gotBody == nil {
		t.Fatal("mock platform never received the chat request")
	}
	if !strings.Contains(string(gotBody), `"tool_call_id":"call-1"`) {
		t.Errorf("wire body missing tool_call_id on the tool-result message:\n%s", gotBody)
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
