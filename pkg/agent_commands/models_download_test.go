package commands

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/sprout-foundry/sinter/llm/catalog"

	"github.com/sprout-foundry/sprout/pkg/localmodel"
)

// ensureLocalModelDownloaded refuses a model the disk can't hold before
// any download starts, and the message names the numbers.
func TestEnsureLocalModelDownloadedRefusesOnFullDisk(t *testing.T) {
	old := localmodel.DefaultModelsDir
	localmodel.DefaultModelsDir = t.TempDir()
	t.Cleanup(func() { localmodel.DefaultModelsDir = old })

	free, ok := localmodel.DiskSpaceFor(localmodel.DefaultModelsDir)
	if !ok || free == 0 {
		t.Skip("free disk space unavailable on this platform")
	}
	for i := range catalog.ModelCatalog {
		if catalog.ModelCatalog[i].Name == "gemma4-e2b" {
			prev := catalog.ModelCatalog[i].DownloadBytes
			catalog.ModelCatalog[i].DownloadBytes = free
			t.Cleanup(func() { catalog.ModelCatalog[i].DownloadBytes = prev })
		}
	}

	var out bytes.Buffer
	sink := &outputSink{stdout: &out}
	err := ensureLocalModelDownloaded(sink, "gemma4-e2b")
	if !errors.Is(err, localmodel.ErrInsufficientDisk) {
		t.Fatalf("want ErrInsufficientDisk, got %v", err)
	}
	msg := err.Error()
	for _, want := range []string{"gemma4-e2b", "free disk space"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
	if strings.Contains(out.String(), "Downloading") {
		t.Errorf("must refuse before announcing a download; output:\n%s", out.String())
	}
}
