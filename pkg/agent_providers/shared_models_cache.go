package providers

import (
	"strings"
	"sync"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"golang.org/x/sync/singleflight"
)

// Shared per-process model-list cache, keyed by provider endpoint.
//
// Every agent session and its subagents build their own GenericProvider, and
// each constructor used to fire its own /models request — dozens per session
// against a shared per-client rate limit. This cache lets all providers for a
// given endpoint share one fetch, with concurrent requests collapsed into a
// single in-flight call. It is deliberately process-local: the list is a
// discovery hint, not a contract, and a stale entry only costs one refresh
// after the TTL.

const sharedModelsTTL = 10 * time.Minute

type sharedModelsEntry struct {
	models  []api.ModelInfo
	fetched time.Time
}

var sharedModelsCache = struct {
	mu      sync.RWMutex
	entries map[string]sharedModelsEntry
	sf      singleflight.Group
}{entries: map[string]sharedModelsEntry{}}

func sharedModelsKey(endpoint string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(endpoint), "/"))
}

// sharedModels returns the cached endpoint list, or fetches it via fetch and
// caches the result. Only successful, non-empty fetches are cached.
func sharedModels(endpoint string, fetch func() ([]api.ModelInfo, error)) ([]api.ModelInfo, bool) {
	key := sharedModelsKey(endpoint)
	if key == "" {
		models, err := fetch()
		if err != nil || len(models) == 0 {
			return nil, false
		}
		return models, true
	}

	sharedModelsCache.mu.RLock()
	entry, ok := sharedModelsCache.entries[key]
	sharedModelsCache.mu.RUnlock()
	if ok && time.Since(entry.fetched) < sharedModelsTTL {
		return entry.models, true
	}

	value, err, _ := sharedModelsCache.sf.Do(key, func() (any, error) {
		// Re-check inside the flight: a concurrent waiter may have populated it.
		sharedModelsCache.mu.RLock()
		entry, ok = sharedModelsCache.entries[key]
		sharedModelsCache.mu.RUnlock()
		if ok && time.Since(entry.fetched) < sharedModelsTTL {
			return entry.models, nil
		}
		models, err := fetch()
		if err != nil || len(models) == 0 {
			return nil, nil
		}
		entry = sharedModelsEntry{models: models, fetched: time.Now()}
		sharedModelsCache.mu.Lock()
		sharedModelsCache.entries[key] = entry
		sharedModelsCache.mu.Unlock()
		return models, nil
	})
	if err != nil {
		return nil, false
	}
	models, _ := value.([]api.ModelInfo)
	if len(models) == 0 {
		return nil, false
	}
	return models, true
}

// InvalidateSharedModels drops the cached list for endpoint so the next
// ListModels refetches. Called after a request fails with an unknown-model
// error, and on explicit reload.
func InvalidateSharedModels(endpoint string) {
	key := sharedModelsKey(endpoint)
	if key == "" {
		return
	}
	sharedModelsCache.mu.Lock()
	delete(sharedModelsCache.entries, key)
	sharedModelsCache.mu.Unlock()
}

// ResetSharedModelsCacheForTest clears the whole cache; tests use it to
// regain isolation.
func ResetSharedModelsCacheForTest() {
	sharedModelsCache.mu.Lock()
	sharedModelsCache.entries = map[string]sharedModelsEntry{}
	sharedModelsCache.mu.Unlock()
}

// sharedModelsPeek returns the cached list without fetching. ok is false when
// the entry is missing or stale.
func sharedModelsPeek(endpoint string) ([]api.ModelInfo, bool) {
	key := sharedModelsKey(endpoint)
	if key == "" {
		return nil, false
	}
	sharedModelsCache.mu.RLock()
	entry, ok := sharedModelsCache.entries[key]
	sharedModelsCache.mu.RUnlock()
	if !ok || len(entry.models) == 0 || time.Since(entry.fetched) >= sharedModelsTTL {
		return nil, false
	}
	return entry.models, true
}

// isUnknownModelError reports whether err indicates the endpoint rejected the
// configured model as unknown — the signal that the cached list is stale.
func isUnknownModelError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "model not found") ||
		strings.Contains(msg, "model not exist") ||
		strings.Contains(msg, "invalid model") ||
		strings.Contains(msg, "model not supported") ||
		strings.Contains(msg, "unsupported model")
}
