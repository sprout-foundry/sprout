package agent

import (
	"testing"

	"github.com/sprout-foundry/sprout/pkg/configuration"
)

// The continuation share is settable through its settings key, which is the
// only guard on its range.
func TestSettingCompactionContinuationShare(t *testing.T) {
	cfg := configuration.NewConfig()

	found := false
	for _, k := range SupportedSettingKeys() {
		if k == "compaction_continuation_share" {
			found = true
		}
	}
	if !found {
		t.Fatal("compaction_continuation_share not in SupportedSettingKeys")
	}

	if err := SetSettingValue(cfg, "compaction_continuation_share", "0.4"); err != nil {
		t.Fatalf("set 0.4: %v", err)
	}
	if cfg.CompactionContinuationShare != 0.4 {
		t.Fatalf("got %v, want 0.4", cfg.CompactionContinuationShare)
	}
	if got, _ := GetSettingValue(cfg, "compaction_continuation_share"); got != "0.4" {
		t.Fatalf("reads back %q, want 0.4", got)
	}
	if err := SetSettingValue(cfg, "compaction_continuation_share", "0"); err != nil || cfg.CompactionContinuationShare != 0 {
		t.Fatalf("0 resets to the built-in target: err %v, value %v", err, cfg.CompactionContinuationShare)
	}
	for _, bad := range []string{"0.7", "0.01", "-0.2", "most", "NaN", "Inf", "-Inf"} {
		if err := SetSettingValue(cfg, "compaction_continuation_share", bad); err == nil {
			t.Fatalf("expected rejection for %q", bad)
		}
	}
}
