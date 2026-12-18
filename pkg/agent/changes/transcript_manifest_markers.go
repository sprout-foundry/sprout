package changes

import "strings"

// compactionSummaryHeaders are the content prefixes a compaction summary can
// open with: the canonical header, the graduated "(brief)/(summary)/(detailed)"
// and "(layered summary)" headers, and the legacy layered marker.
var compactionSummaryHeaders = []string{
	checkpointMarker,
	"Compacted earlier conversation state (",
	"[Context compaction — layered summary]",
}

// isCompactionSummaryContent reports whether content is a compaction summary
// written by seed or sprout.
func isCompactionSummaryContent(content string) bool {
	trimmed := strings.TrimLeft(content, " \t\r\n")
	for _, header := range compactionSummaryHeaders {
		if strings.HasPrefix(trimmed, header) {
			return true
		}
	}
	return false
}
