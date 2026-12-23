package kit

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// A kit whose recent compositions equal its full set still yields a
// composition (the art panel is not reintroduced), never an empty one.
func TestLookOptions_EmptyCompositionFallback(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	for _, kit := range []string{"bold", "studio"} {
		comps := kits[kit].Compositions
		recent := map[string]bool{}
		for _, c := range comps {
			recent[c] = true
		}
		for _, l := range LookOptions([]string{kit}, recent, rng) {
			if l.Composition == "" {
				t.Fatalf("%s: empty composition in %+v", kit, l)
			}
			if l.Composition == "art" {
				t.Errorf("%s: art panel offered in %+v", kit, l)
			}
			if l.Font == "" {
				t.Errorf("%s: empty font in %+v", kit, l)
			}
		}
	}
}

// Every offered look is shown with a kit, composition, font and the
// surfaces that come with it — the catalogue's compositions section is
// never empty when looks are offered.
func TestCatalogOf_CompositionsSectionNeverEmpty(t *testing.T) {
	looks := []LookOption{{Kit: "bold", Composition: "band", Font: "archivo-black"}}
	cat := CatalogOf(Offer{Looks: looks})
	start := strings.Index(cat, "First-screen compositions")
	end := strings.Index(cat, "\nSurfaces:")
	if start < 0 || end < 0 || end < start {
		t.Fatal("no compositions section")
	}
	section := cat[start:end]
	if strings.Count(section, "\n- ") == 0 {
		t.Errorf("compositions section is empty:\n%s", section)
	}
}

func TestKitKindsForOffer(t *testing.T) {
	cases := map[string]string{
		"editorial": "writers",
		"luxe":      "salons",
		"retro":     "record shops",
		"craft":     "bakeries",
		"playful":   "kids",
		"night":     "bars",
		"sport":     "gyms",
		"organic":   "wellness",
		"academic":  "tutors",
		"pixel":     "arcades",
	}
	for kitName, want := range cases {
		got := KitKinds(kitName)
		if !strings.Contains(got, want) {
			t.Errorf("KitKinds(%q) = %q, want it to name %q", kitName, got, want)
		}
		if strings.HasSuffix(got, ".") {
			t.Errorf("KitKinds(%q) = %q should not end with a period", kitName, got)
		}
	}
}

// Every offered look names a composition and a font, even when the kit's
// compositions are all recent.
func TestLookOptions_AllCompositionsRecent(t *testing.T) {
	for _, k := range []string{"bold", "studio"} {
		comps := kits[k].Compositions
		rng := rand.New(rand.NewPCG(2, 2))
		for _, l := range LookOptions([]string{k}, map[string]bool{
			comps[0]: true,
			comps[1]: true,
			comps[2]: true,
		}, rng) {
			if l.Composition == "" {
				t.Errorf("kit %q: composition is empty when every composition is recent", k)
			}
			if l.Composition == "art" {
				t.Errorf("kit %q: composition is the art panel", k)
			}
			if l.Font == "" {
				t.Errorf("kit %q: font is empty", k)
			}
		}
	}
}

func TestKitShortlistOffersPixelForAnEightBitArcade(t *testing.T) {
	for seed := uint64(0); seed < 20; seed++ {
		got := KitShortlist([]string{"arcade", "games"}, []string{"retro", "pixel", "vibe", "8-bit", "feel"}, nil, rand.New(rand.NewPCG(seed, 1)), 3)
		if got[0] != "pixel" {
			t.Fatalf("seed %d: shortlist %v, want the pixel kit first", seed, got)
		}
	}
}

func TestPixelKitSquaresEveryCorner(t *testing.T) {
	block := Block(Choice{Kit: "pixel", Palette: DefaultPalette, Font: "pixelify-sans", Uses: true}, nil)
	if !strings.Contains(block, "*,*::before,*::after{border-radius:0!important}") {
		t.Fatal("the pixel kit leaves rounded corners on components that set their own")
	}
}
