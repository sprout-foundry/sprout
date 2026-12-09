//go:build darwin && arm64 && cgo

package commands

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/localmodel"
)

// TestLiveModelSelectionDownload runs the real /model download path
// (ensureLocalModelDownloaded) against an empty models dir: the user
// picks a model in /model, the CLI announces the size, downloads it, and
// the model then loads and answers. SPROUT_LIVE_DOWNLOAD=1 enables it.
func TestLiveModelSelectionDownload(t *testing.T) {
	if testing.Short() {
		t.Skip("live download")
	}
	if os.Getenv("SPROUT_LIVE_DOWNLOAD") != "1" {
		t.Skip("SPROUT_LIVE_DOWNLOAD not set")
	}
	// The test's final step loads the model through the real provider; that
	// is impossible when this machine can't hold the weights (the SP-134
	// RAM gate refuses to load them), so skip rather than fail on the
	// hardware instead of the download path.
	if st, err := localmodel.ResolveModelID("gemma4-e2b"); err == nil && st.DownloadBytes > 0 &&
		st.DownloadBytes*2 > int64(localmodel.TotalSystemRAM()) {
		t.Skipf("machine too small for gemma4-e2b (%.1f GB weights vs %.1f GB RAM)",
			float64(st.DownloadBytes)/(1024*1024*1024), float64(localmodel.TotalSystemRAM())/(1024*1024*1024))
	}
	old := localmodel.DefaultModelsDir
	localmodel.DefaultModelsDir = t.TempDir()
	t.Cleanup(func() { localmodel.DefaultModelsDir = old })

	var out bytes.Buffer
	sink := &outputSink{stdout: &out}
	start := time.Now()
	if err := ensureLocalModelDownloaded(sink, "gemma4-e2b"); err != nil {
		t.Fatalf("ensureLocalModelDownloaded: %v\noutput:\n%s", err, out.String())
	}
	text := out.String()
	t.Logf("download took %s; CLI output:\n%s", time.Since(start).Truncate(time.Second), text)
	if !strings.Contains(text, "on disk") {
		t.Errorf("the CLI must state the download size up front; output:\n%s", text)
	}
	if !strings.Contains(text, "Download complete") {
		t.Errorf("expected a completion line; output:\n%s", text)
	}

	st, err := localmodel.ResolveModelID("gemma4-e2b")
	if err != nil || !st.Installed {
		t.Fatalf("after download: installed=%v err=%v", st != nil && st.Installed, err)
	}
	// The pick must then load and answer through the real provider.
	p := localmodel.GetLocalProvider()
	if err := p.SetModel("gemma4-e2b"); err != nil {
		t.Fatalf("SetModel: %v", err)
	}
	t.Cleanup(func() { _ = p.SetModel("") })
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	resp, err := p.SendChatRequest(ctx, []api.Message{{Role: "user", Content: "Reply with the single word: ready"}}, nil, "", true)
	if err != nil {
		t.Fatalf("SendChatRequest: %v", err)
	}
	t.Logf("reply: %q", strings.TrimSpace(resp.Choices[0].Message.Content))
}
