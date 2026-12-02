package mockup

import (
	"context"
	"strings"
	"testing"
)

// The offered charter names only the offered kits, so the prompt agrees
// with the catalogue it is paired with.
func TestDraw_OfferedCharterNamesOnlyOfferedKits(t *testing.T) {
	var system string
	stream := func(_ context.Context, s, _ string, _ func(string)) (string, error) {
		system = s
		return page, nil
	}
	plan := []byte(`{"goal":"a yoga studio with a timetable"}`)
	if _, err := Draw(context.Background(), stream, Request{Plan: plan, Seed: 11}, nil); err != nil {
		t.Fatal(err)
	}
	offered := map[string]bool{}
	kits := system[strings.Index(system, "Kits (data-kit)"):strings.Index(system, "First-screen compositions")]
	for _, line := range strings.Split(kits, "\n") {
		if strings.HasPrefix(line, "- ") {
			id := strings.Split(line[2:], ":")[0]
			offered[id] = true
		}
	}
	if len(offered) < 1 {
		t.Fatal("no kits offered")
	}
	for _, kit := range []string{"clean", "soft", "editorial", "bold", "minimal", "studio", "craft", "playful", "luxe", "organic", "retro", "sport", "night", "academic"} {
		if !offered[kit] && strings.Contains(system, "`"+kit+"`") {
			t.Errorf("offered charter names kit %q which is not on offer", kit)
		}
	}
}
