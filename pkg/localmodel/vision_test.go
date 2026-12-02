//go:build darwin && arm64 && cgo

package localmodel

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// modelDirAcceptsImages needs both a declared tower and an engine path
// for the architecture: a config-key check alone says yes to gemma4, which
// has no vision implementation and would fail hard on the first image.
func TestModelDirAcceptsImagesRequiresEngineSupport(t *testing.T) {
	write := func(cfg string) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	const tower = `"vision_config":{"hidden_size":1024,"depth":27}`
	cases := []struct {
		name string
		cfg  string
		want bool
	}{
		{"lfm3_vl wrapper", `{"model_type":"lfm3_vl","text_config":{"model_type":"lfm3"},` + tower + `}`, true},
		{"qwen3_5 wrapper", `{"model_type":"qwen3_5","text_config":{"model_type":"qwen3_5_text"},` + tower + `}`, true},
		{"gemma4 has config but no engine path", `{"model_type":"gemma4","text_config":{"model_type":"gemma4_text"},` + tower + `}`, false},
		{"qwen3_5 text-only checkpoint", `{"model_type":"qwen3_5","text_config":{"model_type":"qwen3_5_text"}}`, false},
		{"null vision_config", `{"model_type":"lfm3_vl","text_config":{"model_type":"lfm3"},"vision_config":null}`, false},
	}
	for _, tc := range cases {
		if got := modelDirAcceptsImages(write(tc.cfg)); got != tc.want {
			t.Errorf("%s: modelDirAcceptsImages = %v, want %v", tc.name, got, tc.want)
		}
	}
	if modelDirAcceptsImages("") {
		t.Error("empty dir must be false")
	}
}

// A text-only export of a multimodal model keeps the config block and the
// architecture but ships no tower; once its weights are on disk the
// header must settle it. Config alone cannot — the two cases below share
// one.
func TestModelDirAcceptsImagesChecksWeightsForTower(t *testing.T) {
	const cfg = `{"model_type":"qwen3_5","text_config":{"model_type":"qwen3_5_text"},"vision_config":{"hidden_size":1024}}`
	write := func(tensors map[string][2]int) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
		if tensors == nil {
			return dir
		}
		if err := os.WriteFile(filepath.Join(dir, "model.safetensors"), safetensorsFile(t, tensors), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	cases := []struct {
		name    string
		tensors map[string][2]int
		want    bool
	}{
		{"not downloaded yet", nil, true},
		{"text-only weights", map[string][2]int{"model.language_model.layers.0.q_proj.weight": {8, 8}}, false},
		{"hf-prefix tower", map[string][2]int{"vision_tower.patch_embed.proj.weight": {8, 8}}, true},
		{"mlx-prefix tower", map[string][2]int{"model.visual.patch_embed.proj.weight": {8, 8}}, true},
	}
	for _, tc := range cases {
		if got := modelDirAcceptsImages(write(tc.tensors)); got != tc.want {
			t.Errorf("%s: modelDirAcceptsImages = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// safetensorsFile builds a minimal single-file safetensors archive holding
// the named zero-filled F32 tensors.
func safetensorsFile(t *testing.T, tensors map[string][2]int) []byte {
	t.Helper()
	type entry struct {
		Dtype       string `json:"dtype"`
		Shape       [2]int `json:"shape"`
		DataOffsets [2]int `json:"data_offsets"`
	}
	header := map[string]any{"__metadata__": map[string]string{}}
	names := make([]string, 0, len(tensors))
	for name := range tensors {
		names = append(names, name)
	}
	sort.Strings(names)
	var data []byte
	for _, name := range names {
		shape := tensors[name]
		n := shape[0] * shape[1] * 4
		header[name] = entry{Dtype: "F32", Shape: shape, DataOffsets: [2]int{len(data), len(data) + n}}
		data = append(data, make([]byte, n)...)
	}
	raw, err := json.Marshal(header)
	if err != nil {
		t.Fatal(err)
	}
	var out []byte
	var size [8]byte
	binary.LittleEndian.PutUint64(size[:], uint64(len(raw)))
	out = append(out, size[:]...)
	out = append(out, raw...)
	return append(out, data...)
}
