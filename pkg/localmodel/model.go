package localmodel

import (
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprout-foundry/sinter/llm/catalog"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// ModelStatus describes a model from the user's perspective — either a
// downloadable catalog entry or an installed model discovered on disk.
// Thresholds here are RAM-agnostic (the raw catalog values); classifying a
// model as suggested/stretch/blocked for a specific machine is done
// separately via catalog.TieredCatalogForRAM, which needs actual RAM in hand.
type ModelStatus struct {
	Name      string `json:"name"`
	Dir       string `json:"dir"`
	HFRepo    string `json:"hf_repo"`
	HFInclude string `json:"hf_include,omitempty"`
	// MinRAM is the minimum RAM to select this model at all (with a warning
	// if below MinRAMSuggested). 0 for the entry-level model.
	MinRAM uint64 `json:"min_ram_gb"`
	// MinRAMSuggested is the RAM at which this model becomes the unwarned
	// default. Capped display-side for the top-of-line model, whose real
	// threshold is intentionally unbounded (it never becomes an unwarned
	// default — see catalog.go) rather than showing a nonsensical value.
	MinRAMSuggested uint64 `json:"min_ram_suggested_gb,omitempty"`
	Installed       bool   `json:"installed"`
	Size            int64  `json:"size_bytes"`
	IsTuned         bool   `json:"is_tuned"`
	ParamSize       string `json:"param_size"`
	QuantBits       string `json:"quant_bits"`
	ServerBackend   string `json:"server_backend,omitempty"`
	// Adapter names the sprout-tuned LoRA merged into this model at load
	// (nil for an untuned model). AdapterInstalled reports whether the
	// file is in Dir with the pinned digest, so a base install that
	// predates the adapter shows up as not yet the tuned model.
	Adapter          *catalog.AdapterSource `json:"adapter,omitempty"`
	AdapterInstalled bool                   `json:"adapter_installed,omitempty"`
	// DownloadBytes is the approximate download size from the catalog (0
	// when unknown); Blurb is the catalog's one-line positioning. Both feed
	// the pickers and the free-space check before a download starts.
	DownloadBytes uint64 `json:"download_bytes,omitempty"`
	Blurb         string `json:"blurb,omitempty"`
}

// ProgressCallback is called during model download with bytes downloaded
// and total bytes (0 if unknown).
type ProgressCallback func(downloaded, total int64)

// TotalSystemRAM returns this machine's physical RAM in bytes, for callers
// outside this package that need it for RAM-tier gate checks (e.g. the
// /model CLI command, deciding whether to download a selection before
// LocalProvider.SetModel's own gate would reject it).
func TotalSystemRAM() uint64 {
	return tensorTotalSystemRAM()
}

// ListModels returns all models: installed variants discovered on disk
// (including sprout-tuned, different quant levels) plus downloadable
// catalog entries that aren't installed. Installed models are listed first,
// sorted by param size (largest first).
func ListModels() []ModelStatus {
	installed := catalog.ListInstalledModels(DefaultModelsDir)
	var statuses []ModelStatus

	// dirBasenameToCatalogEntry maps a catalog entry's default install
	// directory (e.g. "qwen3.5-9b-4bit") to the entry, so a model found by
	// directory scan resolves to its stable, user-facing catalog Name
	// ("qwen3.5-9b" — the ID /model and ResolveModelID expect) and keeps the
	// fields an installed model still needs (HFRepo for a re-download,
	// Adapter for the tuned-model upgrade). Without this an installed
	// plain download carries only its raw basename, which silently orphans
	// the catalog Name: nothing in the list has it, so ResolveModelID and
	// the installed-status check fail on a fully downloaded model.
	dirBasenameToCatalogEntry := make(map[string]*catalog.CatalogModel, len(catalog.ModelCatalog))
	for i := range catalog.ModelCatalog {
		m := &catalog.ModelCatalog[i]
		dirBasenameToCatalogEntry[m.Dir] = m
	}

	seen := make(map[string]bool)

	for _, im := range installed {
		// Skip corrupt installs: a directory with weights but a truncated
		// config.json would panic the engine at load time. Listing it as
		// installed turns every auto-selection into a crash; skipping it
		// lets selection fall through to the next candidate and the
		// download UI offer a clean reinstall.
		if !validModelConfig(im.Dir) {
			log.Printf("local: skipping %s — config.json is missing, empty, or invalid (re-download the model)", im.Dir)
			continue
		}
		name := im.Name
		if !im.IsTuned {
			if cm, ok := dirBasenameToCatalogEntry[im.Name]; ok {
				// The dir is a plain catalog download: it carries the
				// catalog's fields (re-download source, RAM tiers, adapter
				// upgrade) on top of what the scan learned from disk.
				st := catalogStatus(cm, im.Dir, true)
				st.Size, st.ParamSize, st.QuantBits = im.SizeBytes, im.ParamSize, im.QuantBits
				statuses = append(statuses, st)
				seen[cm.Name] = true
				continue
			}
		}
		statuses = append(statuses, ModelStatus{
			Name:      name,
			Dir:       im.Dir,
			Installed: true,
			Size:      im.SizeBytes,
			IsTuned:   im.IsTuned,
			ParamSize: im.ParamSize,
			QuantBits: im.QuantBits,
		})
		seen[name] = true
	}

	// Add downloadable catalog entries that aren't installed.
	for i := range catalog.ModelCatalog {
		m := &catalog.ModelCatalog[i]
		dir := filepath.Join(DefaultModelsDir, m.Dir)
		if seen[m.Name] {
			continue
		}
		installedOnDisk := false
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			// Same corrupt-install guard as the directory-scan path above:
			// weights without a usable config.json must not count as
			// installed, or auto-selection resolves straight back into the
			// panicking directory.
			installedOnDisk = hasModelWeights(dir) && validModelConfig(dir)
		}
		statuses = append(statuses, catalogStatus(m, dir, installedOnDisk))
		seen[m.Name] = true
	}

	return statuses
}

// catalogStatus builds the ModelStatus for a catalog entry installed at
// dir (installed reports whether usable weights are there). AdapterInstalled
// is only meaningful for an installed dir — an absent one has no adapter.
func catalogStatus(m *catalog.CatalogModel, dir string, installed bool) ModelStatus {
	adapterInstalled := false
	if installed && m.Adapter != nil {
		adapterInstalled = adapterFileMatches(filepath.Join(dir, filepath.Base(m.Adapter.File)), m.Adapter.SHA256)
	}
	// MinRAM reflects the "can select at all" threshold (MinRAMSelect) —
	// this field answers "how much RAM do I need to use this model", which
	// is what a download-decision UI needs. MinRAMSuggested is capped at
	// MinRAM for the top-of-line model instead of dividing its real
	// (intentionally unbounded — see catalog.go) threshold, which would
	// otherwise display a nonsensical GB figure.
	minRAMSuggestedGB := m.MinRAMSelect / (1024 * 1024 * 1024)
	if m.MinRAMSuggested != math.MaxUint64 {
		minRAMSuggestedGB = m.MinRAMSuggested / (1024 * 1024 * 1024)
	}
	return ModelStatus{
		Name:             m.Name,
		Dir:              dir,
		HFRepo:           m.HFRepo,
		HFInclude:        m.HFInclude,
		MinRAM:           m.MinRAMSelect / (1024 * 1024 * 1024),
		MinRAMSuggested:  minRAMSuggestedGB,
		Installed:        installed,
		ParamSize:        catalog.ExtractParamSize(m.Name),
		ServerBackend:    m.ServerBackend,
		Adapter:          m.Adapter,
		AdapterInstalled: adapterInstalled,
		DownloadBytes:    m.DownloadBytes,
		Blurb:            m.Blurb,
	}
}

// RecommendedModel returns the best model for the machine's RAM that is
// already installed, preferring sprout-tuned variants. Delegates to
// catalog.SelectModelForRAM so this shares the same RAM-gate and quant
// preference (mlx-q5 > q5 > q8 > unquantized) logic as onboarding and
// the standalone server — see preferTunedQuant.
func RecommendedModel(ramBytes uint64) *ModelStatus {
	picked, err := catalog.SelectModelForRAM(DefaultModelsDir, ramBytes)
	if err != nil || picked == nil {
		return nil
	}
	st := catalogStatus(picked, picked.Dir, true)
	return &st
}

// quantScore ranks quantization preference for tuned-variant selection:
// mlx-q5 (balanced speed/quality) > q5 > q8 > unquantized/other. Mirrors
// llm's unexported preferTunedQuant scoring (kept local — it's a 4-line
// switch, not worth plumbing across the package boundary).
func quantScore(q string) int {
	switch q {
	case "mlx-q5":
		return 3
	case "q5", "-q5":
		return 2
	case "q8", "-q8":
		return 1
	default:
		return 0
	}
}

// ResolveModelID finds the ModelStatus for a stable model ID — either a
// catalog tier Name (e.g. "qwen3.5-9b", preferring an installed sprout-tuned
// variant of the same size, matching SelectModelForRAM's own preference) or
// an installed directory's exact basename. Returns an error if unknown.
func ResolveModelID(id string) (*ModelStatus, error) {
	return resolveModelIDIn(ListModels(), id)
}

func resolveModelIDIn(statuses []ModelStatus, id string) (*ModelStatus, error) {
	for _, cm := range catalog.ModelCatalog {
		if !strings.EqualFold(cm.Name, id) {
			continue
		}
		targetSize := catalog.ExtractParamSize(cm.Name)
		var best *ModelStatus
		for i := range statuses {
			s := &statuses[i]
			if s.Installed && s.IsTuned && targetSize != "" && s.ParamSize == targetSize {
				if best == nil || quantScore(s.QuantBits) > quantScore(best.QuantBits) {
					best = s
				}
			}
		}
		if best != nil {
			return best, nil
		}
		break // no tuned variant — fall through to the plain catalog entry below
	}

	for i := range statuses {
		if strings.EqualFold(statuses[i].Name, id) || strings.EqualFold(filepath.Base(statuses[i].Dir), id) {
			return &statuses[i], nil
		}
	}
	return nil, fmt.Errorf("unknown local model %q", id)
}

// TieredModelInfos builds the RAM-tier catalog matrix as api.ModelInfo
// entries for a given RAM budget — see catalog.TieredCatalogForRAM. Every tier
// is included (so /model shows the full roadmap, not just what's pickable
// today), but only the suggested and stretch tiers carry EligibleRoles;
// blocked tiers get an explanatory Description and no eligible/recommended
// roles, matching existing picker conventions for "not really pickable".
// Actual selection is enforced separately in LocalProvider.SetModel — this
// only informs the picker.
func TieredModelInfos(ram uint64) []api.ModelInfo {
	tiered := catalog.TieredCatalogForRAM(ram)
	infos := make([]api.ModelInfo, 0, len(tiered))
	ramGB := float64(ram) / (1024 * 1024 * 1024)

	statuses := ListModels()
	for _, tm := range tiered {
		status, _ := resolveModelIDIn(statuses, tm.Model.Name)
		installed := status != nil && status.Installed

		info := api.ModelInfo{ID: tm.Model.Name, Name: tm.Model.Name}
		// A tier whose ResolveModelID pick is an installed sprout-tuned
		// variant will load those weights, not the plain catalog download —
		// without this annotation the tuned build hides behind the bare
		// catalog name with no visible trace in the picker.
		if installed && status.IsTuned {
			info.Name = tunedLabel(tm.Model.Name, status.QuantBits)
			info.Tags = append(info.Tags, "sprout-tuned")
		}
		selectGB := float64(tm.Model.MinRAMSelect) / (1024 * 1024 * 1024)

		switch tm.Status {
		case catalog.TierSuggested:
			info.Description = fmt.Sprintf("Suggested for this machine (%.0f GB RAM)", ramGB)
			info.EligibleRoles = []string{"primary", "subagent"}
			info.RecommendedRoles = []string{"primary", "subagent"}
		case catalog.TierEligible:
			info.Description = "Smaller than the suggested model for this machine — a safe, lighter-weight choice"
			info.EligibleRoles = []string{"primary", "subagent"}
		case catalog.TierStretch:
			if tm.Model.MinRAMSuggested == math.MaxUint64 {
				info.Description = fmt.Sprintf("Fits, but risks running out of memory — top-of-line model, always a manual choice (this machine has %.0f GB)", ramGB)
			} else {
				suggestGB := float64(tm.Model.MinRAMSuggested) / (1024 * 1024 * 1024)
				info.Description = fmt.Sprintf("Fits, but risks running out of memory — %.0f GB+ recommended, this machine has %.0f GB", suggestGB, ramGB)
			}
			info.EligibleRoles = []string{"primary", "subagent"}
			info.Warnings = []string{"Risk of running out of memory on this machine"}
		default:
			info.Description = fmt.Sprintf("Requires %.0f GB+ RAM — this machine has %.0f GB", selectGB, ramGB)
		}
		if !installed {
			info.Tags = append(info.Tags, "not downloaded")
		}
		// The catalog's positioning line and the download size answer the
		// two questions a picker row gets: "which one" and "what does it
		// cost me". Size only matters before the download.
		if tm.Model.Blurb != "" {
			info.Description += " — " + tm.Model.Blurb
		}
		if !installed && tm.Model.DownloadBytes > 0 {
			info.Description += fmt.Sprintf(" (%.0f GB download)", float64(tm.Model.DownloadBytes)/(1024*1024*1024))
		}
		info.DownloadBytes = tm.Model.DownloadBytes
		infos = append(infos, info)
	}

	// Installed sprout-tuned builds beyond the catalog tiers (a tuned 9B/12B
	// with no matching catalog entry would otherwise be invisible to every
	// model picker — resolvable only by exact directory basename). Append
	// them as explicit rows so /model and the WebUI picker can select them
	// directly; a tier whose catalog entry already resolves to this same
	// directory (ResolveModelID's tuned preference) is skipped to avoid
	// duplicate rows for one set of weights.
	resolved := make(map[string]bool, len(infos))
	for i := range infos {
		if status, err := resolveModelIDIn(statuses, infos[i].ID); err == nil {
			resolved[status.Dir] = true
		}
	}
	for _, s := range statuses {
		if !s.Installed || !s.IsTuned || resolved[s.Dir] {
			continue
		}
		warn := ""
		if s.Size*2 > int64(ram) {
			warn = fmt.Sprintf("Weights %.1f GB exceed half this machine's RAM (%.0f GB) — needs SPROUT_ALLOW_OVERWEIGHT=1 and risks swapping",
				float64(s.Size)/1073741824, ramGB)
		}
		infos = append(infos, api.ModelInfo{
			ID:   filepath.Base(s.Dir),
			Name: tunedLabel(s.Name, s.QuantBits),
			Description: fmt.Sprintf("Sprout-tuned build installed on this machine — %s, %.1f GB%s",
				s.ParamSize, float64(s.Size)/1073741824, ternaryStr(warn != "", " — overweight", "")),
			EligibleRoles: []string{"primary", "subagent"},
			Warnings:      ternaryWarn(warn),
			Tags:          []string{"local", "sprout-tuned"},
		})
	}
	return infos
}

func ternaryStr(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

// tunedLabel renders a picker label for a model backed by an installed
// sprout-tuned variant, e.g. "qwen3.5-9b (sprout-tuned mlx-q5)". Shared by
// tier rows whose ResolveModelID pick resolves to a tuned variant and the
// explicit beyond-tier rows in TieredModelInfos. Quant is the variant's
// extractQuantBits hint ("" → no quant suffix, dropping the stray trailing
// space the old direct Sprintf produced: "(sprout-tuned )").
func tunedLabel(catalogName, quant string) string {
	if quant == "" {
		return fmt.Sprintf("%s (sprout-tuned)", catalogName)
	}
	return fmt.Sprintf("%s (sprout-tuned %s)", catalogName, quant)
}

func ternaryWarn(w string) []string {
	if w == "" {
		return nil
	}
	return []string{w}
}
