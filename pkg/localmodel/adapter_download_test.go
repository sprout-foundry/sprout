package localmodel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sprout-foundry/sinter/llm/catalog"
)

// adapterHub serves one file at a fixed repo path, the way the HF tree +
// resolve endpoints do, and counts resolve hits so tests can tell "fetched"
// from "already had it".
type adapterHub struct {
	body    []byte
	path    string // repo path, as listed in the tree
	hits    int
	failAll bool
}

func (h *adapterHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.failAll {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	// ensureAdapter fetches under the repo path (that's the URL) into a
	// staging dir, then moves the file to its bare name — the loader wants
	// it flat in the model dir.
	const tree = "/api/models/org/adapters/tree/main"
	switch r.URL.Path {
	case tree:
		_ = json.NewEncoder(w).Encode([]hfTreeEntry{{Type: "file", Path: h.path, Size: int64(len(h.body))}})
	case "/org/adapters/resolve/main/" + h.path:
		h.hits++
		http.Redirect(w, r, "/cdn/"+h.path, http.StatusFound) //nolint:gosec // G710: redirect within the test server
	case "/cdn/" + h.path:
		_, _ = w.Write(h.body)
	default:
		http.NotFound(w, r)
	}
}

func newAdapterHub(t *testing.T, body []byte, path string) *adapterHub {
	t.Helper()
	h := &adapterHub{body: body, path: path}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	old := hfBaseURL
	hfBaseURL = srv.URL
	t.Cleanup(func() { hfBaseURL = old })
	oldBackoff := hfRetryBackoff
	hfRetryBackoff = 0
	t.Cleanup(func() { hfRetryBackoff = oldBackoff })
	return h
}

func shaHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func adapterStatus(t *testing.T, body []byte) ModelStatus {
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfg, []byte(`{"model_type":"lfm3_vl","text_config":{"num_attention_heads":16,"hidden_size":2048}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// One weight file so hasModelWeights sees an install.
	if err := os.WriteFile(filepath.Join(dir, "model.safetensors"), bytes.Repeat([]byte{0}, 64), 0o644); err != nil {
		t.Fatal(err)
	}
	return ModelStatus{
		Name:      "lfm3-vl-2b",
		Dir:       dir,
		Installed: true,
		Adapter: &catalog.AdapterSource{
			HFRepo: "org/adapters",
			File:   "lfm3-vl-2b/lora_sprout.safetensors",
			SHA256: shaHex(body),
		},
	}
}

// An install that predates the adapter gets it on the next EnsureModel,
// and the file lands under its bare name where the loader looks.
func TestEnsureAdapterOnExistingInstall(t *testing.T) {
	body := []byte("adapter-bytes")
	hub := newAdapterHub(t, body, "lfm3-vl-2b/lora_sprout.safetensors")
	st := adapterStatus(t, body)
	if !st.NeedsDownload() {
		t.Fatal("installed weights + missing adapter must report NeedsDownload")
	}

	dir, err := EnsureModel(context.Background(), st, nil)
	if err != nil {
		t.Fatalf("EnsureModel: %v", err)
	}
	if dir != st.Dir {
		t.Fatalf("dir = %q, want %q", dir, st.Dir)
	}
	got, err := os.ReadFile(filepath.Join(st.Dir, "lora_sprout.safetensors"))
	if err != nil {
		t.Fatalf("adapter not placed in model dir: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("adapter contents differ")
	}
	if _, err := os.Stat(filepath.Join(st.Dir, "lfm3-vl-2b")); !os.IsNotExist(err) {
		t.Fatalf("adapter must not keep its repo subpath; stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(st.Dir, ".adapter-download")); !os.IsNotExist(err) {
		t.Fatalf("staging dir must be cleaned up; stat err=%v", err)
	}
	if hub.hits != 1 {
		t.Fatalf("resolve hits = %d, want 1", hub.hits)
	}
}

// The digest is the whole check: matching file is untouched, mismatching
// file is replaced, and a mismatch that persists after download is an error.
func TestEnsureAdapterDigestGoverns(t *testing.T) {
	body := []byte("adapter-bytes")
	hub := newAdapterHub(t, body, "lfm3-vl-2b/lora_sprout.safetensors")

	t.Run("match skips fetch", func(t *testing.T) {
		st := adapterStatus(t, body)
		final := filepath.Join(st.Dir, "lora_sprout.safetensors")
		if err := os.WriteFile(final, body, 0o644); err != nil {
			t.Fatal(err)
		}
		// What ListModels would compute for this dir.
		st.AdapterInstalled, _ = fileMatchesSHA256(final, st.Adapter.SHA256)
		if !st.AdapterInstalled || st.NeedsDownload() {
			t.Fatalf("fixture hashes to the pin: AdapterInstalled=%v NeedsDownload=%v", st.AdapterInstalled, st.NeedsDownload())
		}
		before := hub.hits
		if _, err := EnsureModel(context.Background(), st, nil); err != nil {
			t.Fatalf("EnsureModel: %v", err)
		}
		if hub.hits != before {
			t.Fatalf("resolve hits moved %d -> %d; a matching file must not be re-fetched", before, hub.hits)
		}
	})

	t.Run("corrupt file replaced", func(t *testing.T) {
		st := adapterStatus(t, body)
		if err := os.WriteFile(filepath.Join(st.Dir, "lora_sprout.safetensors"), []byte("garbage"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := hub.hits
		if _, err := EnsureModel(context.Background(), st, nil); err != nil {
			t.Fatalf("EnsureModel: %v", err)
		}
		if hub.hits != before+1 {
			t.Fatalf("resolve hits %d -> %d; a digest mismatch must re-fetch", before, hub.hits)
		}
		got, _ := os.ReadFile(filepath.Join(st.Dir, "lora_sprout.safetensors"))
		if !bytes.Equal(got, body) {
			t.Fatal("file not replaced with the repo copy")
		}
	})

	t.Run("stale file not left behind when fetch fails", func(t *testing.T) {
		st := adapterStatus(t, body)
		final := filepath.Join(st.Dir, "lora_sprout.safetensors")
		if err := os.WriteFile(final, []byte("old-adapter-from-a-previous-pin"), 0o644); err != nil {
			t.Fatal(err)
		}
		hub.failAll = true
		t.Cleanup(func() { hub.failAll = false })
		if _, err := EnsureModel(context.Background(), st, nil); err != nil {
			t.Fatalf("best-effort on installed model; got %v", err)
		}
		if _, err := os.Stat(final); !os.IsNotExist(err) {
			t.Fatalf("an adapter failing the pin must be removed even when the fetch fails; stat err=%v", err)
		}
	})

	t.Run("server copy mismatches pin", func(t *testing.T) {
		st := adapterStatus(t, []byte("what-the-pin-expects"))
		// On an installed model the step is best-effort, so EnsureModel
		// returns nil; the guarantee is that a file failing the pin never
		// lands, so the loader can't merge an unverified adapter.
		if _, err := EnsureModel(context.Background(), st, nil); err != nil {
			t.Fatalf("best-effort on installed model; got %v", err)
		}
		if _, err := os.Stat(filepath.Join(st.Dir, "lora_sprout.safetensors")); !os.IsNotExist(err) {
			t.Fatalf("a file that fails the pin must be removed; stat err=%v", err)
		}
	})
}

// Offline with the weights already installed must not block the model:
// the base weights run and the failure is logged. A fresh download with
// an unreachable adapter repo fails loudly instead.
func TestEnsureAdapterOfflineIsBestEffortOnInstall(t *testing.T) {
	body := []byte("adapter-bytes")
	hub := newAdapterHub(t, body, "lfm3-vl-2b/lora_sprout.safetensors")
	hub.failAll = true

	st := adapterStatus(t, body)
	dir, err := EnsureModel(context.Background(), st, nil)
	if err != nil {
		t.Fatalf("installed model must boot without the adapter: %v", err)
	}
	if dir != st.Dir {
		t.Fatalf("dir = %q", dir)
	}

	hub.failAll = false
	st.AdapterInstalled = false
	// A model with no weights yet goes through the full download path; its
	// adapter step is not best-effort. The repo fetch is what fails here
	// (fakeRepo has no tree on this hub), so only assert it doesn't
	// silently succeed.
	st.Installed = false
	if _, err := EnsureModel(context.Background(), st, nil); err == nil {
		t.Fatal("fresh download with a failing adapter step must error")
	}
}

func TestNeedsDownload(t *testing.T) {
	cases := []struct {
		name string
		st   ModelStatus
		want bool
	}{
		{"uninstalled", ModelStatus{}, true},
		{"installed, no adapter", ModelStatus{Installed: true}, false},
		{"installed, adapter present", ModelStatus{Installed: true, Adapter: &catalog.AdapterSource{}, AdapterInstalled: true}, false},
		{"installed, adapter missing", ModelStatus{Installed: true, Adapter: &catalog.AdapterSource{}}, true},
	}
	for _, c := range cases {
		if got := c.st.NeedsDownload(); got != c.want {
			t.Errorf("%s: NeedsDownload = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestFileMatchesSHA256(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := shaHex([]byte("hello"))
	if ok, got := fileMatchesSHA256(p, want); !ok || got != want {
		t.Fatalf("ok=%v got=%q want %q", ok, got, want)
	}
	if ok, _ := fileMatchesSHA256(p, "deadbeef"); ok {
		t.Fatal("wrong digest must not match")
	}
	if ok, _ := fileMatchesSHA256(filepath.Join(t.TempDir(), "missing"), want); ok {
		t.Fatal("missing file must not match")
	}
	// Uppercase pin is tolerated.
	up := bytes.ToUpper([]byte(want))
	if ok, _ := fileMatchesSHA256(p, string(up)); !ok {
		t.Fatal("uppercase digest should match")
	}
}

// twoRepoHub serves a base-model repo and an adapter repo from one server,
// so a single EnsureModel call can exercise the chained progress stream.
type twoRepoHub struct {
	files map[string]map[string][]byte // repo -> path -> body
}

func (h *twoRepoHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	for repo, files := range h.files {
		tree := "/api/models/" + repo + "/tree/main"
		resolve := "/" + repo + "/resolve/main/"
		switch {
		case r.URL.Path == tree:
			entries := []hfTreeEntry{}
			for p, b := range files {
				entries = append(entries, hfTreeEntry{Type: "file", Path: p, Size: int64(len(b))})
			}
			_ = json.NewEncoder(w).Encode(entries)
			return
		case strings.HasPrefix(r.URL.Path, resolve):
			p := strings.TrimPrefix(r.URL.Path, resolve)
			if _, ok := files[p]; !ok {
				http.NotFound(w, r)
				return
			}
			http.Redirect(w, r, "/cdn/"+p, http.StatusFound) //nolint:gosec // G710: redirect within the test server
			return
		}
	}
	if strings.HasPrefix(r.URL.Path, "/cdn/") {
		p := strings.TrimPrefix(r.URL.Path, "/cdn/")
		for _, files := range h.files {
			if b, ok := files[p]; ok {
				_, _ = w.Write(b)
				return
			}
		}
	}
	http.NotFound(w, r)
}

// A fresh install reports one cumulative progress stream: the base
// download's byte counts are not reset when the adapter phase starts, the
// total only grows, and the final report is the exact sum. This is the
// regression that made a fresh LFM3-VL install finish at 80 KB of 5.4 MB
// in the UI while 1.6 GB had landed.
func TestEnsureModelProgressChainsBaseAndAdapter(t *testing.T) {
	base := map[string][]byte{
		"config.json":       []byte(`{"model_type":"lfm3_vl","text_config":{"num_attention_heads":16,"hidden_size":2048}}`),
		"model.safetensors": bytes.Repeat([]byte("w"), 400_000),
	}
	adapterBody := []byte("adapter-bytes-for-progress")
	hub := &twoRepoHub{files: map[string]map[string][]byte{
		"org/base":     base,
		"org/adapters": {"lfm3-vl-2b/lora_sprout.safetensors": adapterBody},
	}}
	srv := httptest.NewServer(hub)
	t.Cleanup(srv.Close)
	oldBase := hfBaseURL
	hfBaseURL = srv.URL
	t.Cleanup(func() { hfBaseURL = oldBase })
	oldBackoff := hfRetryBackoff
	hfRetryBackoff = 0
	t.Cleanup(func() { hfRetryBackoff = oldBackoff })

	dest := filepath.Join(t.TempDir(), "lfm3-vl-2b-5bit")
	st := ModelStatus{
		Name:   "lfm3-vl-2b",
		Dir:    dest,
		HFRepo: "org/base",
		Adapter: &catalog.AdapterSource{
			HFRepo: "org/adapters",
			File:   "lfm3-vl-2b/lora_sprout.safetensors",
			SHA256: shaHex(adapterBody),
		},
	}

	var mu sync.Mutex
	var calls [][2]int64
	if _, err := EnsureModel(context.Background(), st, func(d, total int64) {
		mu.Lock()
		calls = append(calls, [2]int64{d, total})
		mu.Unlock()
	}); err != nil {
		t.Fatalf("EnsureModel: %v", err)
	}

	var baseTotal int64
	for _, b := range base {
		baseTotal += int64(len(b))
	}
	want := baseTotal + int64(len(adapterBody))
	if len(calls) == 0 {
		t.Fatal("no progress reported")
	}
	last := calls[len(calls)-1]
	if last[0] != want || last[1] != want {
		t.Errorf("final progress = %v, want (%d, %d)", last, want, want)
	}
	for i, c := range calls {
		if i > 0 {
			if c[0] < calls[i-1][0] {
				t.Errorf("downloaded bytes went backwards at call %d: %v", i, calls)
			}
			if c[1] < calls[i-1][1] {
				t.Errorf("total went backwards at call %d: %v", i, calls)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dest, ".adapter-download")); !os.IsNotExist(err) {
		t.Errorf("staging dir left behind; stat err=%v", err)
	}
}

// checkDiskSpace refuses a download the models volume can't hold (plus
// headroom), passes when it fits, and treats an unknown size as "don't
// know, don't block". SPROUT_ALLOW_LOW_DISK overrides the refusal.
func TestCheckDiskSpace(t *testing.T) {
	dir := withIsolatedModelsDir(t)
	free, ok := DiskSpaceFor(dir)
	if !ok || free == 0 {
		t.Skip("free disk space unavailable on this platform")
	}

	if err := checkDiskSpace(dir, "m", free/4); err != nil {
		t.Fatalf("a download well under free space must pass: %v", err)
	}
	err := checkDiskSpace(dir, "m", free) // exceeds free once headroom is added
	if !errors.Is(err, ErrInsufficientDisk) {
		t.Fatalf("want ErrInsufficientDisk, got %v", err)
	}
	var diskErr *insufficientDiskError
	if !errors.As(err, &diskErr) || diskErr.Free != free || diskErr.Download != free {
		t.Fatalf("error must carry the figures for a UI; got %+v", err)
	}
	t.Setenv("SPROUT_ALLOW_LOW_DISK", "1")
	if err := checkDiskSpace(dir, "m", free); err != nil {
		t.Fatalf("SPROUT_ALLOW_LOW_DISK must override: %v", err)
	}
	t.Setenv("SPROUT_ALLOW_LOW_DISK", "")
	if err := checkDiskSpace(dir, "m", 0); err != nil {
		t.Fatalf("unknown size must not block: %v", err)
	}
}

// StartDownload refuses on a full disk synchronously, so the UI gets the
// reason rather than a job that fails on the next poll.
func TestStartDownloadRefusesOnFullDisk(t *testing.T) {
	withIsolatedModelsDir(t)
	clearDownloadRegistry(t)
	free, ok := DiskSpaceFor(DefaultModelsDir)
	if !ok || free == 0 {
		t.Skip("free disk space unavailable on this platform")
	}
	// Size a catalog entry past the volume: + headroom overflows it.
	for i := range catalog.ModelCatalog {
		if catalog.ModelCatalog[i].Name == "gemma4-e2b" {
			old := catalog.ModelCatalog[i].DownloadBytes
			catalog.ModelCatalog[i].DownloadBytes = free
			t.Cleanup(func() { catalog.ModelCatalog[i].DownloadBytes = old })
		}
	}
	if _, err := StartDownload("gemma4-e2b"); err == nil || !errors.Is(err, ErrInsufficientDisk) {
		t.Fatalf("want ErrInsufficientDisk from StartDownload, got %v", err)
	}
	if job := DownloadStatus("gemma4-e2b"); job != nil {
		t.Fatalf("a refused download must not register a job: %+v", job)
	}
}
