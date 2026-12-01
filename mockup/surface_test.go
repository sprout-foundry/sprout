package mockup

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/mockup/kit"
)

// Over many new designs no texture dominates: a plain page is the most
// likely, each texture comes from the kit's own list, and none is picked more
// than about a third of the time.
func TestPickSurface_VariesWithinTheKit(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, info := range kit.Kits() {
		allowed := kit.SurfacesOf(info.ID)
		counts := map[string]int{}
		const draws = 600
		for range draws {
			counts[pickSurface(info.ID, nil, r)]++
		}
		for s, n := range counts {
			if s == "" {
				continue
			}
			if !slices.Contains(allowed, s) {
				t.Errorf("kit %s: %q is not one of its textures %v", info.ID, s, allowed)
			}
			if share := float64(n) / draws; share >= 0.35 {
				t.Errorf("kit %s: %q picked %.0f%% of the time", info.ID, s, share*100)
			}
		}
		for _, s := range allowed {
			if counts[""] <= counts[s] {
				t.Errorf("kit %s: a plain page (%d) is not more likely than %q (%d)", info.ID, counts[""], s, counts[s])
			}
		}
	}
}

// A texture the person's recent designs used is left out.
func TestPickSurface_SkipsRecentTextures(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 200 {
		if s := pickSurface("craft", []string{"paper", "grain"}, r); s == "paper" || s == "grain" {
			t.Fatalf("picked a recent texture %q", s)
		}
	}
}

// A new design drawn whole keeps the texture it chose when its kit has it
// (the person may have asked for it), gets one from its kit's list when the
// kit does not, and a kept design keeps its own.
func TestDraw_NewDesignTextureFromItsKit(t *testing.T) {
	chosen := `<!doctype html><html data-kit="craft" data-palette="sage" data-surface="paper"><body><section data-screen="home"><h1>Shop</h1></section></body></html>`
	stream, _ := replies(t, chosen)
	res, err := Draw(context.Background(), stream, Request{Plan: []byte(`{"name":"Shop"}`), Seed: 7}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := kit.ChoiceOf(res.HTML).Surface; got != "paper" {
		t.Fatalf("a texture the kit has was replaced with %q", got)
	}

	drawn := `<!doctype html><html data-kit="minimal" data-palette="sage" data-surface="paper"><body><section data-screen="home"><h1>Shop</h1></section></body></html>`
	allowed := append(kit.SurfacesOf("minimal"), "")
	for seed := int64(1); seed <= 20; seed++ {
		stream, _ := replies(t, drawn)
		res, err := Draw(context.Background(), stream, Request{Plan: []byte(`{"name":"Shop"}`), Seed: seed}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := kit.ChoiceOf(res.HTML).Surface; !slices.Contains(allowed, got) {
			t.Fatalf("seed %d: %q is not one of minimal's textures", seed, got)
		}
	}

	saved := `<!doctype html><html data-kit="craft" data-palette="sage" data-surface="linen"><body><section data-screen="home"><h1>Shop</h1></section></body></html>`
	stream, _ = replies(t, "no edits here", drawn)
	res, err = Draw(context.Background(), stream, Request{Plan: []byte(`{"name":"Shop"}`), Saved: saved, Change: "Make the heading bigger"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := kit.ChoiceOf(res.HTML).Surface; got != "linen" {
		t.Fatalf("a kept design changed its texture to %q", got)
	}
}

// The suggestion steers away from recent textures and never forbids one.
func TestSurfaceSteer(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	got := surfaceSteer([]string{"paper", "paper"}, r)
	if !strings.Contains(got, "used the paper texture") || !strings.Contains(got, "unless the person asked for one") {
		t.Fatalf("steer = %q", got)
	}
	if strings.Contains(surfaceSteer(nil, rand.New(rand.NewPCG(1, 1))), "Recent designs") {
		t.Fatal("no recent designs, yet the steer names some")
	}
}
