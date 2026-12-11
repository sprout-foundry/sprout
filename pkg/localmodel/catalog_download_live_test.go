//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sprout-foundry/sinter/llm"
)

// TestLiveCatalogDownloadFromHF pulls a catalog model from HuggingFace into
// a fresh models root the way a new user's first download does: ResolveModelID
// → EnsureModel → load. It is the only test that exercises the published
// artifact rather than a directory already on disk, so a repo that is
// missing a file, wrongly named, or unreadable by the engine fails here and
// nowhere else. SPROUT_LIVE_DOWNLOAD=<model id> enables it.
func TestLiveCatalogDownloadFromHF(t *testing.T) {
	id := os.Getenv("SPROUT_LIVE_DOWNLOAD")
	if id == "" {
		t.Skip("set SPROUT_LIVE_DOWNLOAD to a catalog model id")
	}
	root := t.TempDir()
	t.Setenv("SPROUT_LLM_MODELS_DIR", root)
	DefaultModelsDir = root
	t.Cleanup(func() { DefaultModelsDir = resolveDefaultModelsDir() })

	st, err := ResolveModelID(id)
	if err != nil {
		t.Fatalf("resolve %s: %v", id, err)
	}
	if st.Installed {
		t.Fatalf("%s reported installed in an empty root", id)
	}
	if st.HFRepo == "" {
		t.Fatalf("%s has no HFRepo", id)
	}

	var lastPct int
	start := time.Now()
	dir, err := EnsureModel(context.Background(), *st, func(done, total int64) {
		if total > 0 {
			if p := int(100 * done / total); p != lastPct && p%25 == 0 {
				lastPct = p
				t.Logf("progress %d%% (%d/%d)", p, done, total)
			}
		}
	})
	if err != nil {
		t.Fatalf("EnsureModel: %v", err)
	}
	t.Logf("downloaded to %s in %s", dir, time.Since(start).Round(time.Second))

	for _, f := range []string{"config.json", "model.safetensors", "tokenizer.json", "chat_template.jinja"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("%s missing after download: %v", f, err)
		}
	}

	m, err := llm.NewModel(dir)
	if err != nil {
		t.Fatalf("load downloaded model: %v", err)
	}
	defer m.Close()
	t.Logf("loaded arch=%s supportsImages=%v", m.Config().Arch, m.SupportsImages())
	if !m.SupportsImages() {
		t.Errorf("downloaded %s does not accept images", id)
	}

	// The resolver must now prefer this directory for the same id.
	again, err := ResolveModelID(id)
	if err != nil || !again.Installed || again.Dir != dir {
		t.Errorf("after download: ResolveModelID = %+v, %v; want installed at %s", again, err, dir)
	}
}
