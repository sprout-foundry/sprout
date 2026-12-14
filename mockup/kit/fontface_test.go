package kit

import (
	"strings"
	"testing"
)

// A look set in one of the kit's fonts is shown in it: its block embeds that
// face, each once; a look in a font the kit lacks embeds none.
func TestBlockEmbedsTheKitFontsALookNames(t *testing.T) {
	fraunces, ok := fontBy["fraunces"]
	if !ok {
		t.Fatal("the kit has no fraunces font")
	}
	look := &Look{Colors: map[string]string{"primary": "#7a4b2a"}, FontHead: `"Fraunces", serif`, FontBody: "fraunces, serif"}
	if got := LookFonts(*look); len(got) != 2 || got[0].ID != "fraunces" || got[1].ID != "fraunces" {
		t.Fatalf("LookFonts = %+v", got)
	}
	block := Block(Choice{Kit: "craft", Palette: DefaultPalette, Look: look, Uses: true}, []string{})
	if n := strings.Count(block, "@font-face{font-family:"+`"`+fraunces.Family+`"`); n != 1 {
		t.Errorf("the look's face is embedded %d times, want once", n)
	}

	other := Block(Choice{Kit: "craft", Palette: DefaultPalette, Look: &Look{FontHead: "Brand Sans, sans-serif"}, Uses: true}, []string{})
	if strings.Contains(other, "@font-face") {
		t.Error("a font the kit lacks is embedded")
	}
}

// A kit choice embeds its heading and body faces, the same face once.
func TestBlockEmbedsAKitChoicesFonts(t *testing.T) {
	both := Block(Choice{Kit: "craft", Palette: DefaultPalette, Font: "fraunces", Options: map[string]string{"body-font": "nunito"}, Uses: true}, []string{})
	if n := strings.Count(both, "@font-face"); n != 2 {
		t.Errorf("heading and body: %d faces, want 2", n)
	}
	same := Block(Choice{Kit: "craft", Palette: DefaultPalette, Font: "fraunces", Options: map[string]string{"body-font": "fraunces"}, Uses: true}, []string{})
	if n := strings.Count(same, "@font-face"); n != 1 {
		t.Errorf("one font for both: %d faces, want 1", n)
	}
}
