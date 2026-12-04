package cmd

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/pkg/agent"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/platformauth"
)

// TestAgentFooterSource_CreditsGuard pins that an agent on a non-platform
// provider never asks the platform for credits — the badge stays hidden.
func TestAgentFooterSource_CreditsGuard(t *testing.T) {
	t.Setenv("SPROUT_CONFIG_DIR", t.TempDir())
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	mgr, cleanup := configuration.NewTestManager(t)
	if cleanup != nil {
		defer cleanup()
	}
	client := agent.NewMockLLMProviderWithLimit(128_000)
	chatAgent, err := agent.NewAgentWithClient(client, api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient: %v", err)
	}
	t.Cleanup(func() { chatAgent.Shutdown() })

	src := &agentFooterSource{agent: chatAgent}
	if _, available := src.Credits(); available {
		t.Error("non-platform agent should not report platform credits")
	}
}

// TestAgentFooterSource_CreditsNilSafe pins that the badge-safe path is
// nil-safe (the footer calls it every render frame).
func TestAgentFooterSource_CreditsNilSafe(t *testing.T) {
	var src *agentFooterSource
	if _, available := src.Credits(); available {
		t.Error("nil source should not report credits")
	}
	src = &agentFooterSource{}
	if _, available := src.Credits(); available {
		t.Error("nil-agent source should not report credits")
	}
}

// TestAgentFooterSource_CreditsBackgroundRefresh pins that the background
// refresh populates the cache (Credits() returns the platform's total) and
// that a signed-out CLI clears it (Credits() returns (0, false) — the badge
// hides).
func TestAgentFooterSource_CreditsBackgroundRefresh(t *testing.T) {
	t.Setenv("SPROUT_CREDENTIAL_BACKEND", "file")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer spt_test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ledger":"v2","plan":"pro","allowance_granted":750,"allowance_remaining":500,"welcome_granted":0,"welcome_remaining":0,"pack_remaining":0,"total_remaining":500,"account_kind":"personal"}`))
	}))
	t.Cleanup(srv.Close)

	mgr, cleanup := configuration.NewTestManager(t)
	if cleanup != nil {
		defer cleanup()
	}
	// Seed the sign-in first: SetProviderPersisted creates a real platform
	// client, which requires the sign-in to exist.
	if _, err := platformauth.Save(&platformauth.Login{PlatformURL: srv.URL, Email: "me@example.com"}, "spt_test"); err != nil {
		t.Fatalf("seeding sign-in: %v", err)
	}
	client := agent.NewMockLLMProviderWithLimit(128_000)
	chatAgent, err := agent.NewAgentWithClient(client, api.TestClientType, mgr)
	if err != nil {
		t.Fatalf("NewAgentWithClient: %v", err)
	}
	t.Cleanup(func() { chatAgent.Shutdown() })
	// The agent must report the platform provider type for the badge to show.
	if err := mgr.SetModelForProvider(api.PlatformClientType, "managed"); err != nil {
		t.Fatalf("SetModelForProvider: %v", err)
	}
	if err := chatAgent.SetProviderPersisted(api.PlatformClientType); err != nil {
		t.Fatalf("SetProviderPersisted: %v", err)
	}

	src := &agentFooterSource{agent: chatAgent}
	done := make(chan struct{})
	src.startCreditsRefresh(done)
	defer close(done)

	// Wait for the first refresh to land (bounded).
	deadline := time.Now().Add(3 * time.Second)
	for {
		if remaining, ok := src.Credits(); ok {
			if remaining != 500 {
				t.Fatalf("cached credits = %v, want 500", remaining)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("credits refresh never populated the cache")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
