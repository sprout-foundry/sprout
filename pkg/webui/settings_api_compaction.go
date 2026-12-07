package webui

import (
	"fmt"

	"github.com/sprout-foundry/sprout/pkg/configuration"
)

// applyCompactionSettings applies the compaction keys of a partial settings
// patch: the live-context ceiling and where a summary compaction settles. A
// null or 0 value restores the built-in default.
func applyCompactionSettings(cfg *configuration.Config, patch map[string]interface{}, knownKeys map[string]bool) error {
	if v, ok := patch["compaction_ceiling_tokens"]; ok {
		knownKeys["compaction_ceiling_tokens"] = true
		if v == nil {
			cfg.CompactionCeilingTokens = 0
		} else {
			n, ok2 := asInt(v)
			if !ok2 || n < 0 {
				return fmt.Errorf("compaction_ceiling_tokens must be a non-negative integer (0 = built-in default)")
			}
			if n > 0 && n < compactionCeilingMinimum {
				return fmt.Errorf("compaction_ceiling_tokens must be at least %d when set (got %d)", compactionCeilingMinimum, n)
			}
			cfg.CompactionCeilingTokens = n
		}
	}
	if v, ok := patch["compaction_continuation_share"]; ok {
		knownKeys["compaction_continuation_share"] = true
		if v == nil {
			cfg.CompactionContinuationShare = 0
		} else {
			f, ok2 := v.(float64)
			if !ok2 || !(f == 0 || (f >= 0.05 && f <= 0.6)) {
				return fmt.Errorf("compaction_continuation_share must be 0 or a number from 0.05 to 0.6")
			}
			cfg.CompactionContinuationShare = f
		}
	}
	return nil
}
