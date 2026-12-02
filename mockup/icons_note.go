package mockup

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sprout-foundry/sprout/mockup/kit"
)

// UnknownIconsNote is a one-sentence note naming the icons the document
// references that the kit does not have (they draw nothing), each with the
// kit icons closest to it by name. Empty when every referenced icon exists.
// The kit's own block (stylesheet, sprite, runtime) is stripped first: it
// contains the text "#i-name" and every known icon's symbol, neither of
// which is a reference by the document.
func UnknownIconsNote(doc string) string {
	unknown := kit.UnknownIcons(kit.Strip(doc))
	if len(unknown) == 0 {
		return ""
	}
	names := make([]string, 0, len(unknown))
	for n := range unknown {
		names = append(names, n)
	}
	sort.Strings(names)
	var parts []string
	for _, n := range names {
		closest := unknown[n]
		if len(closest) == 0 {
			parts = append(parts, fmt.Sprintf("%q (no close match)", n))
			continue
		}
		parts = append(parts, fmt.Sprintf("%q (closest: %s)", n, strings.Join(closest, ", ")))
	}
	return fmt.Sprintf(" Icons that draw nothing (the kit has no such icon): %s. Use an icon the kit has.", strings.Join(parts, "; "))
}
