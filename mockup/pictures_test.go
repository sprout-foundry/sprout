package mockup

import (
	"strings"
	"testing"
)

const picturePage = `<!doctype html><html><body>
<nav class="nav"><div class="container"><a class="nav-brand"><span class="logo">R</span> Rosa's Cakes</a></div></nav>
<section data-screen="home"><h1>Cakes made to order</h1>
<div class="media media-wide" data-img="cakes" data-label="Photo of the cakes"><svg class="i"><use href="#i-cake"/></svg></div>
</section></body></html>`

func TestPictures_SlotsAndThePersonsPictures(t *testing.T) {
	page, c := Keyed(picturePage, nil)
	if len(c.Pictures) != 2 || c.Pictures[0].Key != LogoSlot || c.Pictures[0].Label != "Logo" || c.Pictures[1].Label != "Photo of the cakes" {
		t.Fatalf("pictures = %+v", c.Pictures)
	}
	if !strings.Contains(page, `class="logo" data-img="logo"`) {
		t.Error("the nav's logo is the slot logo")
	}

	page, c = ApplyPictures(page, c, map[string]string{"cakes": "img-42"})
	if !strings.Contains(page, `data-img-id="img-42"`) || c.Pictures[1].Image != "img-42" {
		t.Fatalf("the picture is not in its slot: %+v", c.Pictures)
	}
	// Saving text, and a redraw that keeps the slot, keep the picture.
	page, c = ApplyContent(page, c, map[string]string{keyOf(t, c, "Cakes made to order"): "Rosa's cakes"})
	if c.Pictures[1].Image != "img-42" || !strings.Contains(page, `data-img-id="img-42"`) {
		t.Fatal("a text save dropped the picture")
	}
	redrawn, rc := Keyed(picturePage, &c)
	if rc.Pictures[1].Image != "img-42" || !strings.Contains(redrawn, `data-img-id="img-42"`) {
		t.Fatal("a redraw that keeps the slot dropped its picture")
	}
	// Clearing the slot brings the stand-in back.
	page, c = ApplyPictures(page, c, map[string]string{"cakes": ""})
	if strings.Contains(page, "data-img-id") || c.Pictures[1].Image != "" {
		t.Fatal("the slot was not cleared")
	}
}

// A key the drawing misspelt is written as a key, so its slot is kept.
func TestPictures_MisspeltKeysAreSlots(t *testing.T) {
	page, c := Keyed(`<html><body><section data-screen="team">
<div class="media" data-img="groomer- Sam" data-label="Photo of groomer Sam"></div>
<div class="media" data-img='Groomer Maya!' data-label="Photo of groomer Maya"></div>
<div class="media" data-img="!!" data-label="Nothing"></div>
</section></body></html>`, nil)
	var keys []string
	for _, p := range c.Pictures {
		keys = append(keys, p.Key)
	}
	if strings.Join(keys, ",") != "groomer-sam,groomer-maya" {
		t.Fatalf("keys = %v", keys)
	}
	if !strings.Contains(page, `data-img="groomer-sam"`) || !strings.Contains(page, `data-img="groomer-maya"`) {
		t.Errorf("the page keeps the misspelt keys:\n%s", page)
	}
	built := "<script>list.innerHTML = rows.map(r => `<div data-img=\"${r.key}\"></div>`).join('')</script>"
	if got := tidyPictureKeys(built); got != built {
		t.Errorf("a key a script builds was rewritten: %s", got)
	}
}

// Slots sharing a key under different labels are different pictures; the
// same label under one key is one picture shown twice.
func TestPictures_SharedKeysSplitByLabel(t *testing.T) {
	page, c := Keyed(`<html><body><section data-screen="team">
<div class="media" data-img="barber-portrait" data-label="Photo of Dan at the chair"></div>
<div class="media" data-img="barber-portrait" data-label="Photo of Marcus at the chair"></div>
<div class="media" data-img="barber-portrait-2" data-label="Photo of the shop"></div>
<div class="media" data-img="barber-portrait" data-label="Photo of Theo at the chair"></div>
</section><section data-screen="visit">
<div class="media" data-img="barber-portrait" data-label="Photo of Dan at the chair"></div>
</section></body></html>`, nil)
	var got []string
	for _, p := range c.Pictures {
		got = append(got, p.Key+"="+p.Label)
	}
	want := "barber-portrait=Photo of Dan at the chair,barber-portrait-3=Photo of Marcus at the chair,barber-portrait-2=Photo of the shop,barber-portrait-4=Photo of Theo at the chair"
	if strings.Join(dedupe(got), ",") != want {
		t.Fatalf("pictures = %v", got)
	}
	if strings.Count(page, `data-img="barber-portrait"`) != 2 {
		t.Errorf("Dan's picture on both screens should share its key:\n%s", page)
	}
}

func dedupe(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// An <img> is a slot too, whether written <img> or <img/>, and keeps the
// person's picture through a text save.
func TestPictures_ImgSlots(t *testing.T) {
	page := `<!doctype html><html><body><section data-screen="home"><h1>Cakes</h1>
<img src="https://example.com/a.jpg" data-img="site-1" data-label="Wedding cake">
<img src="https://example.com/b.jpg" data-img="site-2"/>
<img src="https://example.com/c.jpg" alt="not a slot">
</section></body></html>`
	page, c := Keyed(page, nil)
	if len(c.Pictures) != 2 || c.Pictures[0].Key != "site-1" || c.Pictures[0].Label != "Wedding cake" || c.Pictures[1].Key != "site-2" || c.Pictures[0].Section == "" {
		t.Fatalf("pictures = %+v", c.Pictures)
	}
	page, c = ApplyPictures(page, c, map[string]string{"site-1": "img-1", "site-2": "img-2"})
	if !strings.Contains(page, `data-img-id="img-1">`) || !strings.Contains(page, `data-img-id="img-2" />`) {
		t.Fatalf("the pictures are not in their slots:\n%s", page)
	}
	page, c = ApplyContent(page, c, map[string]string{keyOf(t, c, "Cakes"): "Our cakes"})
	if len(c.Pictures) != 2 || c.Pictures[0].Image != "img-1" || c.Pictures[1].Image != "img-2" || !strings.Contains(page, `data-img-id="img-2"`) {
		t.Fatalf("a text save dropped a picture: %+v", c.Pictures)
	}
	if strings.Count(page, "<img") != 3 || strings.Contains(page, "</img>") {
		t.Fatalf("the images were rewritten:\n%s", page)
	}
}

// A redraw that renames a spot holding the person's picture gives it its old
// key back: by its label, or as the only new spot.
func TestPictures_RedrawKeepsRenamedSpots(t *testing.T) {
	saved := Content{Pictures: []Picture{
		{Key: LogoSlot, Label: "Logo"},
		{Key: "loaves", Label: "Photo of this week's loaves", Image: "img-1"},
		{Key: "team", Label: "The bakers at work"},
	}}
	redraw := `<!doctype html><html><body><section data-screen="home">
<div class="media" data-img="counter" data-label="Photo of the loaves on the counter"></div>
<div class="media" data-img="ovens" data-label="The ovens at dawn"></div>
</section></body></html>`
	page, c := Keyed(redraw, &saved)
	if !strings.Contains(page, `data-img="loaves"`) || strings.Contains(page, `data-img="counter"`) {
		t.Fatalf("the renamed spot did not get its key back: %s", page)
	}
	var got Picture
	for _, p := range c.Pictures {
		if p.Key == "loaves" {
			got = p
		}
	}
	if got.Image != "img-1" || !strings.Contains(page, `data-img-id="img-1"`) {
		t.Fatalf("the picture did not stay: %+v", c.Pictures)
	}
	if !strings.Contains(page, `data-img="ovens"`) {
		t.Error("an unrelated new spot was renamed")
	}

	only := `<section data-screen="home"><div class="media" data-img="hero" data-label="A warm welcome"></div></section>`
	if page, _ := Keyed(only, &saved); !strings.Contains(page, `data-img="loaves"`) {
		t.Errorf("the only new spot should take the picture: %s", page)
	}

	kept := `<section data-screen="home"><div class="media" data-img="loaves" data-label="Loaves"></div><div class="media" data-img="extra" data-label="Loaves too"></div></section>`
	if page, _ := Keyed(kept, &saved); !strings.Contains(page, `data-img="extra"`) {
		t.Errorf("a spot the redraw kept should leave the others be: %s", page)
	}
}

// Sprout's picks are marked, kept through a redraw, and unmarked once the
// person sets a picture.
func TestApplyPicks(t *testing.T) {
	page := `<section data-screen="home"><div data-img="hero" data-label="Hero photo"></div><div data-img="cakes" data-label="Cakes"></div></section>`
	doc, c := Keyed(page, nil)
	doc, c = ApplyPicks(doc, c, map[string]string{"hero": "stock:1", "cakes": "stock:2"})
	for _, p := range c.Pictures {
		if !p.Picked || p.Image == "" {
			t.Fatalf("pick not marked: %+v", p)
		}
	}
	_, again := Keyed(page, &c)
	for _, p := range again.Pictures {
		if !p.Picked {
			t.Fatalf("a redraw dropped the mark: %+v", p)
		}
	}
	_, mine := ApplyPictures(doc, c, map[string]string{"hero": "pic-9"})
	for _, p := range mine.Pictures {
		if p.Key == "hero" && (p.Picked || p.Image != "pic-9") {
			t.Fatalf("the person's picture is marked as a pick: %+v", p)
		}
		if p.Key == "cakes" && !p.Picked {
			t.Fatalf("another slot lost its mark: %+v", p)
		}
	}
}

// A redraw that relabels a spot in other words still finds it by the key.
func TestPictures_RedrawMatchesASpotByItsKey(t *testing.T) {
	saved := Content{Pictures: []Picture{
		{Key: "dog-walk", Label: "Photo of a happy client", Image: "img-2"},
	}}
	redraw := `<section data-screen="home">
<div class="media" data-img="hero" data-label="Photo of a dog walk in the park"></div>
<div class="media" data-img="van" data-label="Photo of the van"></div>
</section>`
	page, _ := Keyed(redraw, &saved)
	if !strings.Contains(page, `data-img="dog-walk"`) || !strings.Contains(page, `data-img-id="img-2"`) {
		t.Fatalf("the spot was not found by its key: %s", page)
	}
	if !strings.Contains(page, `data-img="van"`) {
		t.Error("an unrelated new spot was renamed")
	}
}
