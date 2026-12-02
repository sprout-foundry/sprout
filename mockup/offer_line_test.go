package mockup

import (
	"context"
	"regexp"
	"strings"
	"testing"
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
