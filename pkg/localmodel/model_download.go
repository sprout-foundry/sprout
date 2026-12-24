// Model download + on-disk config helpers (split from model.go).
// EnsureModel fetches a model when missing (the HTTPS downloader lives in
// hf_download.go), patchTokenizerConfig normalizes a freshly-downloaded
// tokenizer, and the dir-level guards (hasModelWeights, validModelConfig)
// decide whether a model directory is usable. The catalog / RAM-tiering /
// resolution logic stays in model.go.
package localmodel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sprout-foundry/sinter/llm/catalog"
)

// NeedsDownload reports whether EnsureModel has work to do: the weights
// are missing, or the model ships an adapter that isn't in place yet. An
// install that predates the adapter has the base weights only, which are a
// different model from the one the catalog describes.
func (s ModelStatus) NeedsDownload() bool {
	return !s.Installed || (s.Adapter != nil && !s.AdapterInstalled)
}

// EnsureModel downloads a model from Hugging Face if it's not already
// installed. progressFn receives aggregate bytes across all selected repo
// files; total is known once the file listing completes. A model with an
// Adapter also gets that file, including on an install that predates the
// adapter — the base weights without it are a different, worse model.
func EnsureModel(ctx context.Context, status ModelStatus, progressFn ProgressCallback) (string, error) {
	if status.Installed {
		// Weights are here; the adapter is an upgrade to them. Failing to
		// fetch it (offline, repo down) must not stop a model that ran
		// yesterday from running today — say so and carry on with the base
		// weights; the next EnsureModel retries.
		if err := ensureAdapter(ctx, status, progressFn, 0, 0); err != nil {
			log.Printf("local: %s: adapter not fetched (%v); running the untuned base model", status.Name, err)
		}
		return status.Dir, nil
	}

	dest := status.Dir
	// Validate free space before the first byte moves: a 20 GB model on a
	// nearly full disk otherwise fails minutes in, after the user has
	// waited. Best the user hears it up front with the numbers.
	if err := checkDiskSpace(dest, status.Name, status.DownloadBytes); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", fmt.Errorf("create models dir: %w", err)
	}

	// When HFInclude is set, files are downloaded with their repo path
	// prefix preserved. Download to the parent of dest so the include
	// subdir lands correctly under dest.
	localDir := dest
	if status.HFInclude != "" {
		localDir = filepath.Dir(dest)
	}
	baseDone, baseTotal, err := downloadHFRepo(ctx, status.HFRepo, status.HFInclude, localDir, progressFn)
	if err != nil {
		return "", fmt.Errorf("download failed: %w", err)
	}

	patchTokenizerConfig(dest)

	// The adapter continues the base download's progress stream: one
	// monotonic (downloaded, total) pair for the whole install, instead of
	// the adapter's own counter resetting the job to a few MB.
	if err := ensureAdapter(ctx, status, progressFn, baseDone, baseTotal); err != nil {
		return "", err
	}

	return dest, nil
}

// ensureAdapter places status.Adapter.File in status.Dir, downloading it
// when missing or when its digest doesn't match Adapter.SHA256. The hash
// is the whole check: a file that matches is left alone, one that doesn't
// is replaced, so a re-published adapter propagates on the next EnsureModel
// without a version bump anywhere else. A nil progressFn is fine.
// baseDone/baseTotal are the byte counts already downloaded by earlier
// phases of the same EnsureModel call; the adapter's progress continues
// from them so callers see one cumulative stream.
func ensureAdapter(ctx context.Context, status ModelStatus, progressFn ProgressCallback, baseDone, baseTotal int64) error {
	a := status.Adapter
	if a == nil {
		return nil
	}
	if status.AdapterInstalled {
		return nil
	}
	final := filepath.Join(status.Dir, filepath.Base(a.File))
	if ok, _ := fileMatchesSHA256(final, a.SHA256); ok {
		return nil
	}
	// Whatever is at final fails the pin (a stale adapter from an older
	// catalog, or a truncated file). The loader merges any lora_*.safetensors
	// it finds, so remove it now rather than let a failed fetch below leave
	// an unverified adapter in place of none.
	if err := os.Remove(final); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("adapter %s: remove stale: %w", a.File, err)
	}
	// The size comes from the repo so the resumable downloader knows when
	// the file is complete.
	files, err := listHFFiles(ctx, a.HFRepo)
	if err != nil {
		return fmt.Errorf("adapter %s: %w", a.File, err)
	}
	var hf hfFile
	for _, f := range files {
		if f.Path == a.File {
			hf = f
			break
		}
	}
	if hf.Path == "" {
		return fmt.Errorf("adapter %s not found in %s", a.File, a.HFRepo)
	}
	// downloadHFFile uses hf.Path for both the remote URL and the local
	// file, so fetch into a staging dir that mirrors the repo path and
	// then move the file to its bare name in the model dir — the loader
	// looks for lora_*.safetensors at the top level only.
	stage := filepath.Join(status.Dir, ".adapter-download")
	hf.Path = a.File
	tracker := &progressTracker{fn: progressFn, interval: hfProgressInterval, done: baseDone, total: baseTotal + hf.Size}
	err = downloadHFFileWithRetry(ctx, a.HFRepo, hf, stage, tracker)
	if err != nil {
		_ = os.RemoveAll(stage)
		return fmt.Errorf("adapter download: %w", err)
	}
	defer func() { _ = os.RemoveAll(stage) }()
	if err := os.Rename(filepath.Join(stage, filepath.FromSlash(a.File))+partSuffix, final); err != nil {
		return fmt.Errorf("adapter %s: finalize: %w", a.File, err)
	}
	if ok, got := fileMatchesSHA256(final, a.SHA256); !ok {
		_ = os.Remove(final)
		return fmt.Errorf("adapter %s: sha256 mismatch (want %s, got %s)", a.File, a.SHA256, got)
	}
	tracker.flush()
	return nil
}

// fileMatchesSHA256 reports whether path exists and hashes to want (hex).
// The computed digest is returned either way for diagnostics.
func fileMatchesSHA256(path, want string) (bool, string) {
	f, err := os.Open(path)
	if err != nil {
		return false, ""
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return false, ""
	}
	got := hex.EncodeToString(h.Sum(nil))
	return got == strings.ToLower(want), got
}

// adapterHashes caches adapterFileMatches by path, size and mtime: model
// listing runs on every chat request (the vision probe), and re-hashing
// each installed adapter there costs more than the listing itself.
var adapterHashes sync.Map

func adapterFileMatches(path, want string) bool {
	st, err := os.Stat(path)
	if err != nil {
		return false
	}
	key := fmt.Sprintf("%s|%d|%d|%s", path, st.Size(), st.ModTime().UnixNano(), want)
	if ok, cached := adapterHashes.Load(key); cached {
		return ok.(bool)
	}
	ok, _ := fileMatchesSHA256(path, want)
	adapterHashes.Store(key, ok)
	return ok
}

// patchTokenizerConfig patches tokenizer_config.json for models whose chat
// template tool-call format isn't auto-detected by mlx_lm's inference logic.
// Currently handles LFM2 models (need tool_parser_type=pythonic).
func patchTokenizerConfig(modelDir string) {
	configPath := filepath.Join(modelDir, "config.json")
	configData, err := os.ReadFile(configPath)
	if err != nil {
		return
	}

	var cfg struct {
		ModelType string `json:"model_type"`
	}
	if json.Unmarshal(configData, &cfg) != nil {
		return
	}

	var toolParser string
	switch cfg.ModelType {
	case "lfm2":
		toolParser = "pythonic"
	default:
		return
	}

	tokPath := filepath.Join(modelDir, "tokenizer_config.json")
	tokData, err := os.ReadFile(tokPath)
	if err != nil {
		return
	}
	var tokConfig map[string]interface{}
	if json.Unmarshal(tokData, &tokConfig) != nil {
		return
	}
	if existing, ok := tokConfig["tool_parser_type"].(string); ok && existing == toolParser {
		return
	}
	tokConfig["tool_parser_type"] = toolParser
	patched, err := json.MarshalIndent(tokConfig, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(tokPath, patched, 0o644)
}

func hasModelWeights(dir string) bool {
	return catalog.HasWeights(dir)
}

// validModelConfig reports whether the model directory carries a parseable
// config.json with the fields the engine requires. A truncated or empty
// config (seen after interrupted downloads) otherwise survives weight-based
// install checks and only surfaces as a divide-by-zero panic deep in
// sinter's LoadConfig at load time (HiddenSize / NumHeads with NumHeads==0).
// A missing config.json is fine — sprout-tuned variants and GGUF models
// don't ship one.
func validModelConfig(dir string) bool {
	cfgPath := filepath.Join(dir, "config.json")
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		return os.IsNotExist(err) // unreadable file is suspicious; missing is fine
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return false
	}

	var raw struct {
		NumAttentionHeads int `json:"num_attention_heads"`
		HiddenSize        int `json:"hidden_size"`
		TextConfig        *struct {
			NumAttentionHeads int `json:"num_attention_heads"`
			HiddenSize        int `json:"hidden_size"`
		} `json:"text_config"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return false
	}
	numHeads := raw.NumAttentionHeads
	hidden := raw.HiddenSize
	if raw.TextConfig != nil {
		if numHeads == 0 {
			numHeads = raw.TextConfig.NumAttentionHeads
		}
		if hidden == 0 {
			hidden = raw.TextConfig.HiddenSize
		}
	}
	return numHeads > 0 && hidden > 0
}
