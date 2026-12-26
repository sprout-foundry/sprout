package mockup

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/mockup/kit"
)

// The offered charter's "Kits by kind of idea" line names exactly the kits
// on offer, each with what it is for, and nothing else.
func TestDraw_OfferedCharterNamesOnlyOfferedKitsByKind(t *testing.T) {
	var system string
	stream := func(_ context.Context, s, _ string, _ func(string)) (string, error) {
		system = s
		return page, nil
	}
	plan := []byte(`{"goal":"a yoga studio with a timetable"}`)
	if _, err := Draw(context.Background(), stream, Request{Plan: plan, Seed: 11}, nil); err != nil {
		t.Fatal(err)
	}
	i := strings.Index(system, "Kits by kind of idea")
	if i < 0 {
		t.Fatal("no offered kits line")
	}
	j := strings.Index(system[i:], ". The composition and font")
	if j < 0 {
		t.Fatal("no end of the offered kits line")
	}
	line := system[i : i+j+1]

	kits := system[strings.Index(system, "Kits (data-kit)"):strings.Index(system, "First-screen compositions")]
	offered := map[string]bool{}
	for _, l := range strings.Split(kits, "\n") {
		if strings.HasPrefix(l, "- ") {
			offered[strings.Split(l[2:], ":")[0]] = true
		}
	}
	if len(offered) < 1 {
		t.Fatal("no kits offered")
	}
	for id := range offered {
		word := regexp.MustCompile(`\b` + id + `\b`)
		if !word.MatchString(line) {
			t.Errorf("offered line does not name offered kit %q:\n%s", id, line)
		}
	}
	for _, kit := range []string{"clean", "soft", "editorial", "bold", "minimal", "studio", "craft", "playful", "luxe", "organic", "retro", "sport", "night", "academic"} {
		if !offered[kit] {
			if regexp.MustCompile(`\b` + kit + `\b`).MatchString(line) {
				t.Errorf("offered line names kit %q which is not on offer:\n%s", kit, line)
			}
		}
	}
}

// A draw offered no looks (in a product's or brand's own look) has the whole
// catalogue, so the charter names no kits of its own.
func TestCharterWithoutOfferedLooksNamesNoKitsOfItsOwn(t *testing.T) {
	if !strings.Contains(charterFile, staticKitsByKind) {
		t.Fatal("the charter's kits-by-kind list changed: update staticKitsByKind")
	}
	system := charter(kit.Offer{})
	if strings.Contains(system, "Kits by kind of idea") {
		t.Errorf("the charter still lists kits by kind:\n%s", system[strings.Index(system, "Kits by kind of idea"):][:200])
	}
	if !strings.Contains(system, "Each kit in the catalogue says what kinds of idea it suits.") {
		t.Error("the charter does not point to the catalogue for what each kit suits")
	}
}

// A plan for an app is offered looks that open as the app itself.
func TestDraw_AnAppIsOfferedTheAppItself(t *testing.T) {
	var system, user string
	stream := func(_ context.Context, s, u string, _ func(string)) (string, error) {
		system, user = s, u
		return page, nil
	}
	plan := []byte(`{"goal":"a habit tracker app where people tick off daily habits"}`)
	if _, err := Draw(context.Background(), stream, Request{Plan: plan, Seed: 5}, nil); err != nil {
		t.Fatal(err)
	}
	looks := regexp.MustCompile(`with the ([a-z-]+) first screen`).FindAllStringSubmatch(system+user, -1)
	if len(looks) == 0 {
		t.Fatal("no looks offered")
	}
	for _, l := range looks {
		if l[1] != "app" {
			t.Errorf("an app was offered the %s first screen", l[1])
		}
	}
}

// A website drawn in a brand's look picks its own composition from the
// catalogue, which then leaves out the app; an app in a brand's look keeps it.
func TestDraw_InABrandLookOnlyAnAppIsOfferedTheApp(t *testing.T) {
	look := &kit.Look{Colors: map[string]string{"bg": "#ffffff", "text": "#222222", "primary": "#8a4b2a"}}
	for _, tc := range []struct {
		plan string
		app  bool
	}{
		{`{"goal":"a website for a small bakery: today's bakes, opening hours and cake orders"}`, false},
		{`{"goal":"a habit tracker where each family member ticks off daily habits"}`, true},
	} {
		var system string
		stream := func(_ context.Context, s, _ string, _ func(string)) (string, error) {
			system = s
			return page, nil
		}
		if _, err := Draw(context.Background(), stream, Request{Plan: []byte(tc.plan), Look: look, LookIsBrand: true}, nil); err != nil {
			t.Fatal(err)
		}
		offered := strings.Contains(system, "\n- app: ")
		clause := strings.Contains(system, "`app` when the idea is")
		if offered != tc.app || clause != tc.app {
			t.Errorf("%s: app composition listed %v, charter names it %v, want %v", tc.plan, offered, clause, tc.app)
		}
	}
}
