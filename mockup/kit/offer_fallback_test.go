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

// The kit a draw leads with follows what the business is and the look the
// person asked for.
func TestKitShortlistLeadsWithTheKitForTheAsk(t *testing.T) {
	cases := []struct {
		brief, look, want string
	}{
		{"a tattoo studio with flash days and booking", "", "gothic"},
		{"a law firm for family law consultations", "", "professional"},
		{"an accountant and bookkeeper for small businesses", "serious and trustworthy", "professional"},
		{"a cocktail bar speakeasy with live jazz nights", "", "deco"},
		{"a roofer and builder covering the county", "", "workshop"},
		{"auto repair garage with mot and servicing", "", "workshop"},
		{"a command line tool for developers with docs", "", "terminal"},
		{"our wedding day with rsvp and schedule", "", "romantic"},
		{"a florist with bouquets for delivery", "soft and romantic", "romantic"},
		{"a smokehouse bbq joint with the menu", "", "western"},
		{"a surf school with lessons and board hire", "", "sunny"},
		{"an ice cream stand with flavors", "bright summer beach", "sunny"},
		{"a community newsletter with local news", "", "newsprint"},
		{"an architecture practice portfolio", "swiss grid typographic", "swiss"},
		{"a comic shop with new releases and events", "", "comic"},
		{"an esports team with match schedule", "", "future"},
		{"a streetwear drop with the new collection", "y2k chrome", "y2k"},
		{"a teacher's class page with homework notes", "hand-drawn notebook", "sketch"},
		{"an artist portfolio", "brutalist raw", "brutalist"},
		{"a retro arcade game maker", "retro pixel 8-bit", "pixel"},
		{"a project management tool for teams", "", "crisp"},
		{"an ai assistant that answers support tickets", "", "midnight"},
		{"a habit tracker app", "", "friendly"},
		{"an invoicing and payments app for freelancers", "", "ledger"},
		{"an analytics dashboard for online stores", "", "metric"},
		{"a whiteboard app for design teams", "", "pastel"},
		{"a cybersecurity platform for enterprise companies", "", "corporate"},
		{"a telehealth app for patients", "", "care"},
		{"a language learning app with daily quizzes", "", "campus"},
		{"a rental platform for holiday homes", "", "bazaar"},
		{"a knowledge base for support teams", "calm and thoughtful", "refined"},
		{"a food bank run by volunteers", "", "charity"},
		{"an animal rescue looking for fosters and donations", "", "charity"},
		{"a tech conference with speakers and tickets", "", "summit"},
		{"our church with sunday service times", "", "chapel"},
		{"a realtor with houses for sale", "", "property"},
		{"an estate agent selling flats in town", "", "property"},
		{"a home bakery with cakes to order", "", "craft"},
		{"a piano teacher's lessons and booking", "", "academic"},
		{"an emergency plumber covering the town", "", "soft"},
		{"a kids' party entertainer", "", "playful"},
		{"a gym with coaches and classes", "", "sport"},
		{"a nail and hair salon", "", "luxe"},
		{"a record shop with vintage vinyl", "", "retro"},
		{"a yoga studio timetable", "", "organic"},
		{"a dj and club night line-up", "", "night"},
	}
	for _, c := range cases {
		for seed := uint64(0); seed < 10; seed++ {
			got := KitShortlist(briefWords(c.brief), briefWords(c.look), nil, rand.New(rand.NewPCG(seed, 7)), 4)
			if got[0] != c.want {
				t.Errorf("%q (look %q): leads with %q, want %q", c.brief, c.look, got[0], c.want)
				break
			}
		}
	}
}

func briefWords(s string) []string { return strings.Fields(strings.ToLower(s)) }
