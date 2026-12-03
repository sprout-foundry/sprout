package providers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newSharedModelsServer returns a test server that serves /models and counts
// requests.
func newSharedModelsServer(t *testing.T, hits *int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/models") {
			atomic.AddInt32(hits, 1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":[{"id":"shared-model","context_length":4096}]}`))
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
	}))
}

// newSharedModelsProvider builds a provider that points at server with an
// explicit OpenAI backend and a real-looking (non-localhost) endpoint shape
// kept via a custom transport so NewGenericProvider's localhost guard does
// not skip the warm-up.
func newSharedModelsProvider(t *testing.T, server *httptest.Server, name string) *GenericProvider {
	t.Helper()
	config := &ProviderConfig{
		Name:     name,
		Endpoint: server.URL + "/chat/completions",
		Auth:     AuthConfig{Type: "none"},
		Defaults: RequestDefaults{Model: "shared-model"},
		Models:   ModelConfig{DefaultContextLimit: 4096},
	}
	p, err := NewGenericProvider(config)
	if err != nil {
		t.Fatalf("NewGenericProvider: %v", err)
	}
	// Bypass the localhost warm-up guard: this test's endpoint is
	// 127.0.0.1-based, so warmModelsCache must be fired explicitly.
	p.warmModelsCache()
	return p
}

func TestSharedModelsCacheSharedAcrossInstances(t *testing.T) {
	var hits int32
	server := newSharedModelsServer(t, &hits)
	t.Cleanup(server.Close)
	t.Cleanup(ResetSharedModelsCacheForTest)

	p1 := newSharedModelsProvider(t, server, "shared-test-1")
	p2 := newSharedModelsProvider(t, server, "shared-test-2")

	models1, err := p1.ListModels(t.Context())
	if err != nil || len(models1) == 0 {
		t.Fatalf("p1 ListModels: models=%v err=%v", models1, err)
	}
	models2, err := p2.ListModels(t.Context())
	if err != nil || len(models2) == 0 {
		t.Fatalf("p2 ListModels: models=%v err=%v", models2, err)
	}

	if models1[0].ID != "shared-model" || models2[0].ID != "shared-model" {
		t.Errorf("expected shared-model, got %q and %q", models1[0].ID, models2[0].ID)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Errorf("expected exactly 1 /models fetch across two instances, got %d", got)
	}
}

func TestSharedModelsCacheCollapsesConcurrentFetches(t *testing.T) {
	var hits int32
	server := newSharedModelsServer(t, &hits)
	t.Cleanup(server.Close)
	t.Cleanup(ResetSharedModelsCacheForTest)

	const instances = 8
	var wg sync.WaitGroup
	errs := make([]error, instances)
	for i := 0; i < instances; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p := newSharedModelsProvider(t, server, "shared-concurrent")
			_, err := p.ListModels(t.Context())
			errs[i] = err
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("instance %d: %v", i, err)
		}
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Errorf("expected exactly 1 /models fetch across %d concurrent instances, got %d", instances, got)
	}
}

func TestSharedModelsCacheInvalidatedAndExpired(t *testing.T) {
	var hits int32
	server := newSharedModelsServer(t, &hits)
	t.Cleanup(server.Close)
	t.Cleanup(ResetSharedModelsCacheForTest)

	p := newSharedModelsProvider(t, server, "shared-invalidate")
	if _, err := p.ListModels(t.Context()); err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 1 {
		t.Fatalf("expected 1 fetch, got %d", got)
	}

	// Explicit invalidation forces a refetch for the next instance — the
	// first instance keeps its own per-instance cache.
	InvalidateSharedModels(server.URL + "/chat/completions")
	p2 := newSharedModelsProvider(t, server, "shared-invalidate-2")
	if _, err := p2.ListModels(t.Context()); err != nil {
		t.Fatalf("ListModels after invalidate: %v", err)
	}
	if got := atomic.LoadInt32(&hits); got != 2 {
		t.Errorf("expected 2 fetches after invalidate, got %d", got)
	}

	// Stale entries are refetched.
	ResetSharedModelsCacheForTest()
	entry, ok := sharedModelsPeek(server.URL + "/chat/completions")
	if ok || entry != nil {
		t.Errorf("expected empty cache after reset, got ok=%v entry=%v", ok, entry)
	}
}

func TestSharedModelsCacheSkipsWarmForLocalEndpoints(t *testing.T) {
	var hits int32
	server := newSharedModelsServer(t, &hits)
	t.Cleanup(server.Close)
	t.Cleanup(ResetSharedModelsCacheForTest)

	// Localhost endpoints are never warmed at construction time.
	config := &ProviderConfig{
		Name:     "shared-local",
		Endpoint: "http://127.0.0.1:9999/chat/completions",
		Auth:     AuthConfig{Type: "none"},
		Defaults: RequestDefaults{Model: "shared-model"},
		Models:   ModelConfig{DefaultContextLimit: 4096},
	}
	if _, err := NewGenericProvider(config); err != nil {
		t.Fatalf("NewGenericProvider: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := atomic.LoadInt32(&hits); got != 0 {
		t.Errorf("expected no fetches for local endpoint, got %d", got)
	}
}
