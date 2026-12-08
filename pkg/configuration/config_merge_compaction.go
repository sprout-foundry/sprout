package configuration

// mergeCompaction takes the compaction settings a layer sets: a non-zero
// value overrides the one below it, as with the other single-value settings.
func (c *Config) mergeCompaction(from *Config) {
	if from.CompactionCeilingTokens > 0 {
		c.CompactionCeilingTokens = from.CompactionCeilingTokens
	}
	if from.CompactionContinuationShare > 0 {
		c.CompactionContinuationShare = from.CompactionContinuationShare
	}
}
