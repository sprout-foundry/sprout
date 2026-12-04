package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func writeCustomProvider(t *testing.T, name, body string) {
	t.Helper()
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := filepath.Join(xdg, "sprout", "providers")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCustomProviderModels_DisableDiscoveryAsksNothing(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.NotFound(w, nil)
	}))
	t.Cleanup(srv.Close)
	writeCustomProvider(t, "hostmodel", `{"name": "hostmodel", "endpoint": "`+srv.URL+`/proxy/chat",
		"model_name": "managed", "context_size": 150000, "disable_model_discovery": true}`)

	w := &genericConfigListModelsWrapper{providerName: "hostmodel"}
	models, err := w.loadCustomProviderModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "managed" || models[0].ContextLength != 150000 {
		t.Errorf("models = %+v, want the configured model", models)
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("asked the endpoint %d times, want none", n)
	}
}

func TestCustomProviderModels_DiscoveryAsksTheEndpoint(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data": [{"id": "listed"}]}`))
	}))
	t.Cleanup(srv.Close)
	writeCustomProvider(t, "hostmodel", `{"name": "hostmodel", "endpoint": "`+srv.URL+`/proxy/chat", "model_name": "managed"}`)

	w := &genericConfigListModelsWrapper{providerName: "hostmodel"}
	models, err := w.loadCustomProviderModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if hits.Load() == 0 || len(models) != 1 || models[0].ID != "listed" {
		t.Fatalf("models = %+v after %d requests, want the listed model", models, hits.Load())
	}
}

// A relocated config home (SPROUT_CONFIG_DIR) holds the provider files;
// SPROUT_CONFIG (an isolated project folder) does not.
func TestCustomProviderFilePathFollowsTheConfigHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("SPROUT_CONFIG", filepath.Join(home, "repo", ".sprout"))
	t.Setenv("SPROUT_CONFIG_DIR", "")
	path, err := customProviderFilePath("gw")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "xdg", "sprout", "providers", "gw.json"); path != want {
		t.Fatalf("path = %s, want %s", path, want)
	}
	t.Setenv("SPROUT_CONFIG_DIR", filepath.Join(home, "dev-space"))
	path, err = customProviderFilePath("gw")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "dev-space", "providers", "gw.json"); path != want {
		t.Fatalf("path = %s, want %s", path, want)
	}
}
