//go:build !js

package webui

import (
	"strings"
	"testing"

	"github.com/sprout-foundry/sinter/llm/catalog"

	"github.com/sprout-foundry/sprout/pkg/localmodel"
)

// catalogModelsForRAM carries the figures the picker needs to tell a user
// what a model costs before they click: the download size, the catalog's
// positioning line, and whether the models volume can hold it. A disk
// figure of zero means unknown, which must never refuse a download.
func TestCatalogModelsForRAMCarriesSizeAndDiskVerdict(t *testing.T) {
	var wantBytes uint64
	for _, m := range catalog.ModelCatalog {
		if m.Name == "qwen3.6-35b-a3b" {
			wantBytes = m.DownloadBytes
		}
	}
	if wantBytes == 0 {
		t.Fatal("catalog entry qwen3.6-35b-a3b must declare DownloadBytes")
	}

	tight := uint64(wantBytes) // fits only without headroom
	models := catalogModelsForRAM(64<<30, tight)
	var found *localLLMModel
	for i := range models {
		if models[i].ID == "qwen3.6-35b-a3b" {
			found = &models[i]
		}
	}
	if found == nil {
		t.Fatal("qwen3.6-35b-a3b missing from the model list")
	}
	if found.DownloadBytes != wantBytes {
		t.Errorf("DownloadBytes = %d, want %d", found.DownloadBytes, wantBytes)
	}
	if found.Blurb == "" {
		t.Error("the catalog blurb must reach the picker")
	}
	if found.FitsDisk {
		t.Errorf("free=%d need=%d+headroom: must not fit", tight, wantBytes)
	}

	roomy := tight + localmodel.DiskHeadroom()
	models = catalogModelsForRAM(64<<30, roomy)
	for i := range models {
		if models[i].ID == "qwen3.6-35b-a3b" && !models[i].FitsDisk {
			t.Errorf("free=%d need=%d: must fit", roomy, wantBytes)
		}
	}

	// Unknown free space never refuses.
	for _, m := range catalogModelsForRAM(64<<30, 0) {
		if !m.FitsDisk {
			t.Errorf("%s: an unknown disk figure must not refuse a download", m.ID)
		}
	}
}

// Every catalog entry has a blurb and a declared download size: the
// picker's "what does it cost me" line is only honest if it is complete.
func TestCatalogEntriesDeclareSizeAndBlurb(t *testing.T) {
	for _, m := range catalog.ModelCatalog {
		switch {
		case m.Blurb == "":
			t.Errorf("%s: empty Blurb", m.Name)
		case m.DownloadBytes == 0:
			t.Errorf("%s: DownloadBytes not declared", m.Name)
		case !strings.Contains(m.Blurb, " "):
			t.Errorf("%s: Blurb %q is not a sentence", m.Name, m.Blurb)
		}
	}
}
