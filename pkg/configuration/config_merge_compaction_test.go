package configuration

import "testing"

// A layer's compaction settings override the ones below it; a layer that
// leaves them unset keeps them.
func TestMergeConfigCompaction(t *testing.T) {
	base := NewConfig()
	base.CompactionCeilingTokens = 300_000
	base.CompactionContinuationShare = 0.3

	project := NewConfig()
	project.CompactionCeilingTokens = 360_000
	project.CompactionContinuationShare = 0.4
	got := MergeConfig(base, project)
	if got.CompactionCeilingTokens != 360_000 || got.CompactionContinuationShare != 0.4 {
		t.Fatalf("project values not taken: ceiling %d, share %v", got.CompactionCeilingTokens, got.CompactionContinuationShare)
	}

	got = MergeConfig(base, NewConfig())
	if got.CompactionCeilingTokens != 300_000 || got.CompactionContinuationShare != 0.3 {
		t.Fatalf("an unset layer dropped the base values: ceiling %d, share %v", got.CompactionCeilingTokens, got.CompactionContinuationShare)
	}
}
