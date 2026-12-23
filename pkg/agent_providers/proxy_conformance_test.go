package providers

import (
	"encoding/json"
	"io/fs"
	"net/url"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/llmproxy"
)

func knownProxyHost(host string) bool {
	for _, h := range llmproxy.KnownProviderHosts() {
		if h == host {
			return true
		}
	}
	return false
}

// proxyExcludedProviders lists provider configs whose endpoints must NOT go
// through pkg/llmproxy's rewrite: local backends, or providers the platform
// does not host (no /api/proxy/llm/{name} route). Routing those through the
// proxy would break them, so the drift gate skips them. Keep in sync with
// the knownProviders table in pkg/llmproxy/providers.go.
var proxyExcludedProviders = map[string]bool{
	"lmstudio":     true, // local backend
	"sprout-local": true, // local backend
	"ollama-cloud": true, // ollama.com is not a platform-hosted proxy route
}

// TestRemoteProvidersAreLLMProxyRouted is the drift gate between the
// embedded provider configs and pkg/llmproxy's knownProviders table: every
// config with a remote HTTPS endpoint must have a matching entry there,
// otherwise the WASM browser build silently bypasses platform-side key
// injection for that provider. The llmproxy side is checked by a samples
// test in that package; this side reads the real embedded configs, so a
// new provider config with no proxy route fails here.
func TestRemoteProvidersAreLLMProxyRouted(t *testing.T) {
	files, err := fs.Glob(embeddedConfigs, "configs/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no embedded configs: %v", err)
	}

	for _, name := range files {
		data, err := embeddedConfigs.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Name     string `json:"name"`
			Endpoint string `json:"endpoint"`
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		if proxyExcludedProviders[cfg.Name] {
			continue
		}
		u, err := url.Parse(cfg.Endpoint)
		if err != nil {
			t.Fatalf("parse endpoint %q in %s: %v", cfg.Endpoint, name, err)
		}
		if u.Scheme != "https" {
			continue
		}

		// Host-level check mirroring llmproxy.matchProvider: the proxy
		// matches on hostname, so a config whose host is absent there is
		// never rewritten. Path nuances (e.g. zai vs zai-coding sharing
		// api.z.ai) are owned by the llmproxy samples test.
		host := strings.ToLower(u.Hostname())
		if !knownProxyHost(host) {
			t.Errorf("provider %q (%s) is not proxied: no llmproxy knownProviders entry matches host %q — "+
				"add it to pkg/llmproxy/providers.go or the WASM build bypasses platform key injection",
				cfg.Name, name, host)
		}
	}
}
