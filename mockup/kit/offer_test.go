package kit

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestKitShortlist_LeadsWithTheBestMatchAndAvoidsRecentKits(t *testing.T) {
	for seed := uint64(1); seed <= 20; seed++ {
		rng := rand.New(rand.NewPCG(seed, seed))
		got := KitShortlist([]string{"florists", "flower", "farms"}, nil, map[string]bool{"luxe": true}, rng, 4)
		if len(got) != 4 {
			t.Fatalf("seed %d: %d kits, want 4: %v", seed, len(got), got)
		}
		if got[0] != "organic" {
			t.Errorf("seed %d: first kit %q, want the one made for florists", seed, got[0])
		}
		seen := map[string]bool{}
		for _, k := range got {
			if seen[k] || k == "luxe" {
				t.Errorf("seed %d: repeated or avoided kit in %v", seed, got)
			}
			seen[k] = true
		}
	}
}

func TestKitShortlist_SpreadsAcrossTheKits(t *testing.T) {
	used := map[string]bool{}
	for seed := uint64(1); seed <= 100; seed++ {
		for _, k := range KitShortlist(nil, nil, nil, rand.New(rand.NewPCG(seed, seed)), 4) {
			used[k] = true
		}
	}
	if len(used) != len(kitNames) {
		t.Errorf("100 shortlists offered %d of %d kits", len(used), len(kitNames))
	}
}

func TestKitShortlist_EverythingAvoidedStillOffersKits(t *testing.T) {
	avoid := map[string]bool{}
	for _, k := range kitNames {
		avoid[k] = true
	}
	if got := KitShortlist(nil, nil, avoid, rand.New(rand.NewPCG(1, 1)), 4); len(got) != 4 {
		t.Errorf("got %v, want 4 kits", got)
	}
}

func TestLookOptions_DressEachKitFromItsOwnLists(t *testing.T) {
	kitIDs := []string{"editorial", "playful", "sport", "craft"}
	recent := map[string]bool{"type": true, "fraunces": true}
	for seed := uint64(1); seed <= 30; seed++ {
		looks := LookOptions(kitIDs, recent, rand.New(rand.NewPCG(seed, seed)))
		if len(looks) != len(kitIDs) {
			t.Fatalf("seed %d: %d looks for %d kits", seed, len(looks), len(kitIDs))
		}
		for _, l := range looks {
			k := kits[l.Kit]
			if !slices.Contains(k.Compositions, l.Composition) || !slices.Contains(k.Fonts, l.Font) || (l.Surface != "" && !slices.Contains(k.Surfaces, l.Surface)) {
				t.Errorf("seed %d: %+v is not from its kit's lists", seed, l)
			}
			if l.Composition == "art" || recent[l.Composition] || recent[l.Font] {
				t.Errorf("seed %d: %+v uses the art panel or a recent pick", seed, l)
			}
		}
	}
}

// A composition or font many kits share comes up less often than one that
// only a few have, so the offered looks spread across the kit.
func TestLookOptions_SharedItemsDoNotDominate(t *testing.T) {
	content := 0
	for seed := uint64(1); seed <= 400; seed++ {
		for _, l := range LookOptions([]string{"soft"}, nil, rand.New(rand.NewPCG(seed, seed))) {
			if l.Composition == "content" {
				content++
			}
		}
	}
	// soft lists nine compositions; content is shared by eight kits, so a
	// plain one-in-nine pick would land on it about 44 times in 400.
	if content >= 40 {
		t.Errorf("content offered %d times in 400, want it picked less than its share", content)
	}
}

// Each offered kit is listed with its own look's parts only, so the model
// takes a look whole rather than mixing one kit with another's font.
func TestCatalogOf_ListsEachKitWithItsOwnLook(t *testing.T) {
	cat := CatalogOf(Offer{Looks: []LookOption{
		{Kit: "craft", Composition: "poster", Font: "young-serif", Surface: "linen"},
		{Kit: "night", Composition: "invite", Font: "syne"},
	}})
	for _, want := range []string{"\n- craft:", "\n- night:", "\n- poster:", "\n- invite:", "\n- young-serif:", "\n- syne:", "\n- linen:"} {
		if !strings.Contains(cat, want) {
			t.Errorf("catalogue lacks %q", want)
		}
	}
	for _, not := range []string{"\n- luxe:", "\n- gallery:", "\n- fraunces:", "\n- paper:"} {
		if strings.Contains(cat, not) {
			t.Errorf("catalogue offers %q", not)
		}
	}
	if !strings.Contains(cat, "Compositions: poster. Surfaces: linen. Fonts: young-serif.") || !strings.Contains(cat, "Compositions: invite. Surfaces: none. Fonts: syne.") {
		t.Errorf("a kit is not listed with exactly its own look:\n%s", cat[:900])
	}
}

func TestStem(t *testing.T) {
	for in, want := range map[string]string{"families": "family", "classes": "class", "cakes": "cake", "services": "service", "churches": "church", "studio's": "studio", "glass": "glass", "yoga": "yoga"} {
		if got := stem(in); got != want {
			t.Errorf("stem(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCatalogOf_PlainPageLooksOfferAPlainPage(t *testing.T) {
	cat := CatalogOf(Offer{Looks: []LookOption{{Kit: "craft", Composition: "poster", Font: "fraunces"}}})
	surfaces := cat[strings.Index(cat, "\nSurfaces: a texture"):strings.Index(cat, "\nPage options")]
	if strings.Count(surfaces, "\n- ") != 1 || !strings.Contains(surfaces, "\n- none: a plain page") {
		t.Errorf("plain-page looks should offer only a plain page:\n%s", surfaces)
	}
	if !strings.Contains(cat, "Surfaces: none.") {
		t.Error("the kit's line does not say a plain page is the choice")
	}
}

// A brief for an app is offered kits that can draw the app itself, each
// look opening as the app; a brief for a website is never offered it.
func TestLookOptionsForAnApp(t *testing.T) {
	app := briefWords("Streaks: a habit tracker app where people tick off daily habits")
	site := briefWords("Rosa's Cakes: a home bakery where people see the cakes and order one")
	for seed := uint64(1); seed <= 20; seed++ {
		rng := rand.New(rand.NewPCG(seed, seed))
		ks := KitShortlist(app, nil, nil, rng, 4)
		for _, l := range LookOptionsFor(ks, app, nil, rng) {
			if l.Composition != "app" {
				t.Fatalf("seed %d: an app brief got %+v", seed, l)
			}
		}
		for _, l := range LookOptionsFor(KitShortlist(site, nil, nil, rng, 4), site, nil, rng) {
			if l.Composition == "app" {
				t.Fatalf("seed %d: a website brief got %+v", seed, l)
			}
		}
	}
}
