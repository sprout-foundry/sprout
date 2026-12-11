package mockup

import (
	"math/rand/v2"
	"slices"

	"github.com/sprout-foundry/sprout/mockup/kit"
)

// pickSurface picks a page texture from a kit's list for a design whose
// texture the kit does not have. A plain page counts as two of the kit's
// options, so it is the most likely; a texture the person's recent designs
// used is left out while another remains.
func pickSurface(kitID string, recent []string, r *rand.Rand) string {
	options := []string{"", ""}
	for _, s := range kit.SurfacesOf(kitID) {
		if !slices.Contains(recent, s) {
			options = append(options, s)
		}
	}
	return options[r.IntN(len(options))]
}

// withKitSurface keeps the texture the design chose when its kit has it, and
// otherwise stamps one the kit does have: the person's words reach the model,
// so its choice stands unless it would not render as a kit texture.
func withKitSurface(source string, recent []string, r *rand.Rand) string {
	c := kit.ChoiceOf(source)
	if !c.Uses || c.Surface == "" || slices.Contains(kit.SurfacesOf(c.Kit), c.Surface) {
		return source
	}
	return kit.WithSurface(source, pickSurface(c.Kit, recent, r))
}

// recentSurfaces are the textures of the person's recent designs, and of the
// current design when a different look is asked for.
func recentSurfaces(avoid []kit.Choice, fresh bool, current string) []string {
	var out []string
	for _, c := range avoid {
		if c.Surface != "" {
			out = append(out, c.Surface)
		}
	}
	if fresh && current != "" {
		if s := kit.ChoiceOf(current).Surface; s != "" {
			out = append(out, s)
		}
	}
	return out
}
