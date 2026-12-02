//go:build darwin && arm64 && cgo

package localmodel

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// TestLiveLFM3AdapterDownloadE2E exercises the fine-tuned LFM3-VL download
// end to end against an isolated models dir: a fresh install fetches the
// base weights plus the sha-pinned sprout adapter through the real
// download job; an install that predates the adapter gets just the 5 MB
// file; a corrupt adapter file is replaced, never merged. The freshly
// downloaded model is then loaded through the real provider and must both
// call tools and see an image.
func TestLiveLFM3AdapterDownloadE2E(t *testing.T) {
	if os.Getenv("SPROUT_LIVE_DOWNLOAD") != "1" {
		t.Skip("SPROUT_LIVE_DOWNLOAD not set")
	}
	root := withIsolatedModelsDir(t)
	clearDownloadRegistry(t)
	ctx := context.Background()

	status, err := ResolveModelID("lfm3-vl-2b")
	if err != nil {
		t.Fatalf("resolve catalog entry: %v", err)
	}
	if status.Adapter == nil {
		t.Fatal("catalog entry lfm3-vl-2b has no adapter source")
	}
	adapterSHA := status.Adapter.SHA256
	adapterPath := filepath.Join(root, "lfm3-vl-2b-5bit", "lora_sprout.safetensors")

	// --- 1. Fresh install: base + adapter through the real download job.
	started := time.Now()
	job, err := StartDownload("lfm3-vl-2b")
	if err != nil {
		t.Fatalf("StartDownload: %v", err)
	}
	if job.Status != "downloading" {
		t.Fatalf("initial status = %q, want downloading", job.Status)
	}
	deadline := time.Now().Add(25 * time.Minute)
	var last *DownloadStatusPayload
	var samples [][2]int64
	for time.Now().Before(deadline) {
		last = DownloadStatus("lfm3-vl-2b")
		if last == nil {
			t.Fatal("download job vanished from the registry")
		}
		samples = append(samples, [2]int64{last.Bytes, last.Total})
		if last.Status != "downloading" {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if last == nil || last.Status != "completed" {
		t.Fatalf("download did not complete: %+v", last)
	}
	t.Logf("fresh install: %d bytes in %s", last.Bytes, time.Since(started).Truncate(time.Second))
	// One cumulative stream: the base download's bytes must not be reset
	// when the adapter phase starts, and the job must end at its total —
	// the regression that made a fresh install report 80 KB of 5.4 MB
	// while 1.6 GB had landed.
	for i, s := range samples {
		if i > 0 && (s[0] < samples[i-1][0] || s[1] < samples[i-1][1]) {
			t.Errorf("progress went backwards at sample %d: %v", i, samples)
		}
	}
	if last.Total == 0 || last.Bytes != last.Total {
		t.Errorf("final progress = (%d, %d), want Bytes == Total > 0", last.Bytes, last.Total)
	}
	if last.Bytes < 1<<30 {
		t.Errorf("final progress %d bytes: the 1.5 GB base weights were not counted", last.Bytes)
	}

	status, err = ResolveModelID("lfm3-vl-2b")
	if err != nil {
		t.Fatalf("resolve after download: %v", err)
	}
	if !status.Installed || !status.AdapterInstalled || status.NeedsDownload() {
		t.Fatalf("fresh install status: installed=%v adapterInstalled=%v needsDownload=%v",
			status.Installed, status.AdapterInstalled, status.NeedsDownload())
	}
	if ok, got := fileMatchesSHA256(adapterPath, adapterSHA); !ok {
		t.Fatalf("downloaded adapter sha mismatch (got %s)", got)
	}
	if leftovers := stagingLeftovers(root); len(leftovers) > 0 {
		t.Errorf("download left staging artifacts: %v", leftovers)
	}

	// --- 2. An install that predates the adapter: removing the file makes
	// the base install not-yet-tuned; EnsureModel fetches only the adapter.
	if err := os.Remove(adapterPath); err != nil {
		t.Fatalf("remove adapter: %v", err)
	}
	status, err = ResolveModelID("lfm3-vl-2b")
	if err != nil {
		t.Fatalf("resolve after adapter removal: %v", err)
	}
	if status.AdapterInstalled || !status.NeedsDownload() {
		t.Fatalf("post-removal status: adapterInstalled=%v needsDownload=%v, want false/true",
			status.AdapterInstalled, status.NeedsDownload())
	}
	adapterStart := time.Now()
	if _, err := EnsureModel(ctx, *status, nil); err != nil {
		t.Fatalf("EnsureModel (adapter-only fetch): %v", err)
	}
	t.Logf("adapter-only fetch took %s", time.Since(adapterStart).Truncate(time.Millisecond))
	status, err = ResolveModelID("lfm3-vl-2b")
	if err != nil {
		t.Fatalf("resolve after adapter fetch: %v", err)
	}
	if !status.Installed || !status.AdapterInstalled || status.NeedsDownload() {
		t.Fatalf("post-fetch status: installed=%v adapterInstalled=%v needsDownload=%v",
			status.Installed, status.AdapterInstalled, status.NeedsDownload())
	}
	if ok, got := fileMatchesSHA256(adapterPath, adapterSHA); !ok {
		t.Fatalf("re-fetched adapter sha mismatch (got %s)", got)
	}

	// --- 3. A corrupt adapter file fails the pin and is replaced.
	if err := os.WriteFile(adapterPath, []byte("not a safetensors file"), 0o644); err != nil {
		t.Fatalf("corrupt adapter: %v", err)
	}
	status, _ = ResolveModelID("lfm3-vl-2b")
	if _, err := EnsureModel(ctx, *status, nil); err != nil {
		t.Fatalf("EnsureModel (corrupt adapter): %v", err)
	}
	if ok, got := fileMatchesSHA256(adapterPath, adapterSHA); !ok {
		t.Fatalf("adapter not replaced after corruption (sha %s)", got)
	}

	// --- 4. Load the freshly downloaded model and use it: a tool turn and
	// a vision turn through the real provider. This is the proof the
	// download produced a working tuned model, not just files.
	p := GetLocalProvider()
	if err := p.SetModel("lfm3-vl-2b"); err != nil {
		t.Fatalf("SetModel: %v", err)
	}
	t.Cleanup(func() { _ = p.SetModel("") })

	sc := findScenario(t, "error_recovery")
	res := runAgenticScenario(ctx, p, *sc)
	if !res.OK {
		t.Fatalf("freshly downloaded model failed %s: calls=%v answer=%q",
			sc.name, res.Calls, res.Answer)
	}
	t.Logf("tool turn: %s passed in %d turns", sc.name, res.Turns)

	red := pngDataURL(colorRGBA(220, 30, 30, 255))
	vctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	resp, err := p.SendChatRequest(vctx, []api.Message{
		{Role: "user", Content: "What color is this image? Answer with one word.", Images: []api.ImageData{{URL: red}}},
	}, nil, "", true)
	if err != nil {
		t.Fatalf("vision turn: %v", err)
	}
	out := strings.ToLower(resp.Choices[0].Message.Content)
	t.Logf("vision reply: %q", out)
	if !strings.Contains(out, "red") {
		t.Errorf("freshly downloaded model did not see red, got %q", out)
	}
}

// findScenario returns the agentic battery scenario with the given name.
func findScenario(t *testing.T, name string) *agenticScenario {
	t.Helper()
	for i := range agenticScenarios() {
		if agenticScenarios()[i].name == name {
			return &agenticScenarios()[i]
		}
	}
	t.Fatalf("scenario %q not found in the agentic battery", name)
	return nil
}

// colorRGBA keeps the pngDataURL call sites short.
func colorRGBA(r, g, b, a uint8) color.RGBA { return color.RGBA{R: r, G: g, B: b, A: a} }

// stagingLeftovers lists download staging artifacts (partial files, the
// adapter staging dir) under a models root — a completed download must
// leave none behind.
func stagingLeftovers(root string) []string {
	var out []string
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		base := info.Name()
		if info.IsDir() {
			if base == ".adapter-download" {
				out = append(out, path)
			}
			return nil
		}
		if strings.HasSuffix(base, partSuffix) {
			out = append(out, path)
		}
		return nil
	})
	return out
}
