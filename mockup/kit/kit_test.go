package kit

import (
	"slices"
	"strings"
	"testing"
)

const doc = `<!doctype html><html lang="en" data-kit="soft" data-palette="terracotta"><head><title>x</title></head>
<body><section data-screen="home"><svg class="i"><use href="#i-cake"/></svg> <svg class="i"><use href="#i-nope"/></svg></section>
<section data-screen="order"></section></body></html>`

func TestCatalogAndData(t *testing.T) {
	if len(palettes) < 150 {
		t.Fatalf("%d palettes, want at least 150", len(palettes))
	}
	if len(icons) < 200 || len(kits) < 5 {
		t.Fatalf("icons %d kits %d", len(icons), len(kits))
	}
	cat := Catalog()
	for _, want := range []string{"editorial", "sage-linen", "shopping-cart"} {
		if !strings.Contains(cat, want) {
			t.Errorf("catalog lacks %q", want)
		}
	}
}

func TestChoiceOf(t *testing.T) {
	c := ChoiceOf(doc)
	if !c.Uses || c.Kit != "soft" || c.Palette != "terracotta" {
		t.Fatalf("choice = %+v", c)
	}
	if c := ChoiceOf(`<html data-kit="nope" data-palette="sage-linen-soft-dark"><body></body></html>`); c.Kit != DefaultKit || c.Palette != "sage-linen" {
		t.Fatalf("fallbacks = %+v", c)
	}
	if c := ChoiceOf(`<html><body><p>plain</p></body></html>`); c.Uses {
		t.Fatal("a plain document was taken as using the kit")
	}
}

// Assemble adds the kit once, inside <body>, with only the icons used; Strip
// gives back the model's document; a plain document is left alone.
func TestAssembleAndStrip(t *testing.T) {
	out := Assemble(doc)
	if strings.Count(out, blockStart) != 1 || !strings.Contains(out, `<symbol id="i-cake"`) || strings.Contains(out, `id="i-coffee"`) {
		t.Fatalf("assembled document is wrong")
	}
	if !strings.Contains(out, "--primary:") || !strings.Contains(out, "--radius-btn:999px") {
		t.Fatal("palette or kit variables missing")
	}
	if i, j := strings.Index(out, "<body>"), strings.Index(out, blockStart); j != i+len("<body>") {
		t.Fatalf("block not just inside body (%d, %d)", i, j)
	}
	if Assemble(out) != out {
		t.Fatal("assembling twice changed the document")
	}
	if Strip(out) != doc {
		t.Fatal("strip did not give back the source")
	}
	plain := `<html><body><p>plain</p></body></html>`
	if Assemble(plain) != plain {
		t.Fatal("a plain document was changed")
	}
}

// The streamer adds the kit right after <body>, even when the tag is split
// across pieces, and only once.
func TestStreamer(t *testing.T) {
	var s Streamer
	var shown strings.Builder
	for _, piece := range []string{`<!doctype html><html data-kit="bold" data-palette="flamingo"><head></head><bo`, `dy class="x">`, `<section data-screen="a">hi</section>`, `</body></html>`} {
		shown.WriteString(s.Feed(piece))
	}
	got := shown.String()
	if strings.Count(got, blockStart) != 1 || !strings.Contains(got, `<body class="x">`+blockStart) {
		t.Fatalf("streamed document = %.200s", got)
	}
	if Strip(got) != `<!doctype html><html data-kit="bold" data-palette="flamingo"><head></head><body class="x"><section data-screen="a">hi</section></body></html>` {
		t.Fatal("the streamed document is not the source plus the kit")
	}
}

func TestKitsHaveBriefs(t *testing.T) {
	if len(kitNames) < 14 {
		t.Fatalf("kits = %v, want at least 14", kitNames)
	}
	used := map[string]bool{}
	for _, name := range kitNames {
		k := kits[name]
		if k.About == "" || len(k.Brief) < 120 || k.Vars["--font-head"] == "" {
			t.Errorf("kit %q needs an about, a brief and its fonts", name)
		}
		if len(k.Compositions) < 3 {
			t.Errorf("kit %q offers %d compositions, want 3 or more", name, len(k.Compositions))
		}
		for _, c := range k.Compositions {
			if _, ok := compBy[c]; !ok {
				t.Errorf("kit %q names unknown composition %q", name, c)
			}
			used[c] = true
		}
		for _, f := range k.Fonts {
			if _, ok := fontBy[f]; !ok {
				t.Errorf("kit %q names unknown font %q", name, f)
			}
		}
		if !strings.Contains(Catalog(), "- "+name+": "+k.About) || !strings.Contains(Catalog(), k.Brief) {
			t.Errorf("the catalogue must carry kit %q's brief", name)
		}
		if strings.Contains(k.Brief, "rating") {
			t.Errorf("kit %q's brief invites a rating", name)
		}
	}
	for _, c := range comps {
		if !used[c.ID] {
			t.Errorf("no kit offers composition %q", c.ID)
		}
		if !strings.Contains(Catalog(), "- "+c.ID+": ") {
			t.Errorf("the catalogue must list composition %q", c.ID)
		}
	}
}

// A page names its composition and heading font; only the named face is
// embedded, and it becomes the heading font.
func TestCompositionAndFont(t *testing.T) {
	doc := `<html data-kit="craft" data-palette="terracotta" data-composition="content" data-font="fraunces"><body></body></html>`
	c := ChoiceOf(doc)
	if c.Composition != "content" || c.Font != "fraunces" {
		t.Fatalf("choice = %+v", c)
	}
	block := Block(c, []string{})
	if strings.Count(block, "@font-face") != 1 || !strings.Contains(block, `font-family:"Fraunces"`) || !strings.Contains(block, `--font-head:"Fraunces",`) {
		t.Errorf("the named font is not embedded as the heading font")
	}
	if plain := Block(ChoiceOf(`<html data-kit="craft" data-font="no-such-font"><body></body></html>`), []string{}); strings.Contains(plain, "@font-face") {
		t.Errorf("an unknown font embedded a face")
	}
	if !strings.Contains(FontLicense(), "SIL Open Font License") || !strings.Contains(FontLicense(), "Fraunces") {
		t.Errorf("the font licence is missing")
	}
	look := Look{Colors: map[string]string{"primary": "#123456"}, FontBody: "Inter, sans-serif"}
	if withLook := Block(Choice{Kit: "craft", Palette: LookPalette, Font: "fraunces", Look: &look, Uses: true}, []string{}); strings.Contains(withLook, `font-family:"Fraunces"`) {
		t.Errorf("a product's own look got a bundled font over its type")
	}
	if f, b, ok := FontFile("fraunces"); !ok || f.Family != "Fraunces" || len(b) < 1000 {
		t.Errorf("FontFile(fraunces) = %+v, %d bytes, %v", f, len(b), ok)
	}
}

// A host adds a composition and a kit that uses it; a kit naming an unknown
// composition is refused.
func TestExtend(t *testing.T) {
	if err := Extend(Extension{Kits: map[string]Kit{"x": {Compositions: []string{"nope"}}}}); err == nil {
		t.Fatal("a kit with an unknown composition was accepted")
	}
	err := Extend(Extension{
		Compositions: []Composition{{ID: "gallery", About: "A wall of the work itself."}},
		Kits: map[string]Kit{"gallerist": {About: "For galleries.", Brief: "Quiet.", Compositions: []string{"gallery", "type"},
			Vars: map[string]string{"--font-head": "Georgia,serif"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { delete(kits, "gallerist"); comps = comps[:len(comps)-1]; reindex() })
	if c := ChoiceOf(`<html data-kit="gallerist" data-composition="gallery"><body></body></html>`); c.Kit != "gallerist" || c.Composition != "gallery" {
		t.Errorf("choice = %+v", c)
	}
	if !strings.Contains(Catalog(), "- gallery: A wall of the work itself.") {
		t.Errorf("the catalogue does not list the added composition")
	}
}

func TestBlockCarriesTheKitsOwnRules(t *testing.T) {
	craft := Block(Choice{Kit: "craft", Palette: DefaultPalette, Uses: true}, []string{})
	if !strings.Contains(craft, kits["craft"].CSS) || !strings.Contains(craft, ".menu-item") {
		t.Errorf("the block must carry the shared components and the kit's own rules")
	}
	if clean := Block(Choice{Kit: "clean", Palette: DefaultPalette, Uses: true}, []string{}); strings.Contains(clean, kits["craft"].CSS) {
		t.Errorf("one kit's rules must not leak into another's block")
	}
}

func TestDarkPaletteKeepsDarkBandsDark(t *testing.T) {
	dark := Block(Choice{Kit: "bold", Palette: "charcoal-ember-dark", Uses: true}, []string{})
	light := Block(Choice{Kit: "bold", Palette: "charcoal-ember", Uses: true}, []string{})
	if !strings.Contains(dark, darkPaletteCSS) || strings.Contains(light, darkPaletteCSS) {
		t.Errorf("only a dark palette gets the dark-band override")
	}
}

func TestWithChoice(t *testing.T) {
	c := Choice{Kit: "clean", Palette: "sage-linen", Composition: "band", Font: "fraunces"}
	out := WithChoice(`<!doctype html><html data-kit="soft" data-palette="terracotta" data-composition="hero" data-font="lato" data-lang="en"><body></body></html>`, c)
	if got := ChoiceOf(out); got.Kit != "clean" || got.Palette != "sage-linen" || got.Composition != "band" || got.Font != "fraunces" {
		t.Fatalf("choice = %+v", got)
	}
	if !strings.Contains(out, `data-lang="en"`) {
		t.Error("the tag's other attributes were dropped")
	}
	// Empty fields are removed, leaving the document with the default.
	out = WithChoice(`<!doctype html><html data-kit="soft" data-palette="sage-linen"><body></body></html>`, Choice{Palette: "sage-linen"})
	if got := ChoiceOf(out); got.Kit != DefaultKit || got.Palette != "sage-linen" || got.Composition != "" || got.Font != "" {
		t.Fatalf("choice = %+v", got)
	}
	// A document without an <html> tag is left alone.
	plain := `<body>plain</body>`
	if out := WithChoice(plain, c); out != plain {
		t.Errorf("no html tag: document changed: %s", out)
	}
}

// A picker lists every kit and heading font, each one a choice ChoiceOf reads.
func TestKitsAndFontsList(t *testing.T) {
	ks, fs := Kits(), Fonts()
	if len(ks) == 0 || len(fs) == 0 {
		t.Fatalf("kits %d, fonts %d", len(ks), len(fs))
	}
	p := BasePalettes()[0].ID
	for _, k := range ks {
		if c := ChoiceOf(`<html data-kit="` + k.ID + `" data-palette="` + p + `"></html>`); c.Kit != k.ID {
			t.Errorf("kit %q reads back as %q", k.ID, c.Kit)
		}
	}
	for _, f := range fs {
		if f.File != "" {
			t.Errorf("font %q lists its file", f.ID)
		}
		if c := ChoiceOf(`<html data-kit="` + ks[0].ID + `" data-palette="` + p + `" data-font="` + f.ID + `"></html>`); c.Font != f.ID {
			t.Errorf("font %q reads back as %q", f.ID, c.Font)
		}
	}
}

func TestSurfaces(t *testing.T) {
	known := map[string]bool{}
	for _, id := range SurfaceIDs() {
		known[id] = true
	}
	if len(known) == 0 {
		t.Fatal("no surfaces")
	}
	for name, k := range kits {
		for _, s := range k.Surfaces {
			if !known[s] {
				t.Errorf("kit %s names unknown surface %q", name, s)
			}
		}
	}
	c := ChoiceOf(`<html data-kit="craft" data-surface="paper"><body></body></html>`)
	if c.Surface != "paper" {
		t.Fatalf("surface %q, want paper", c.Surface)
	}
	if ChoiceOf(`<html data-kit="craft" data-surface="velvet">`).Surface != "" {
		t.Fatal("an unknown surface is read as none")
	}
	doc := WithChoice(`<html data-surface="dots"><body></body></html>`, Choice{Kit: "craft", Surface: "linen"})
	if !strings.Contains(doc, `data-surface="linen"`) || strings.Contains(doc, `data-surface="dots"`) {
		t.Fatalf("WithChoice did not set the surface: %s", doc)
	}
	if !strings.Contains(Catalog(), "tex-<id>") {
		t.Fatal("the catalog does not list surfaces")
	}
}

func TestPageOptions(t *testing.T) {
	c := ChoiceOf(`<html data-kit="craft" data-nav="masthead" data-edge="wave" data-frame="nope" data-body-font="nunito" data-other="x"><body></body></html>`)
	if c.Options["nav"] != "masthead" || c.Options["edge"] != "wave" || c.Options["body-font"] != "nunito" {
		t.Fatalf("options = %v", c.Options)
	}
	if _, ok := c.Options["frame"]; ok {
		t.Fatal("an unknown value is read as none")
	}
	doc := WithChoice(`<html data-nav="pill" data-other="x"><body></body></html>`, Choice{Kit: "craft", Options: map[string]string{"footer": "columns"}})
	if strings.Contains(doc, `data-nav=`) || !strings.Contains(doc, `data-footer="columns"`) || !strings.Contains(doc, `data-other="x"`) {
		t.Fatalf("WithChoice did not set exactly the options: %s", doc)
	}
	block := Block(Choice{Kit: "craft", Palette: DefaultPalette, Font: "fraunces", Options: map[string]string{"body-font": "nunito"}}, []string{})
	if strings.Count(block, "@font-face") != 2 || !strings.Contains(block, `--font-body:"Nunito Text"`) {
		t.Errorf("the body font is not embedded as the text face")
	}
	if same := Block(Choice{Kit: "craft", Palette: DefaultPalette, Font: "young-serif", Options: map[string]string{"body-font": "young-serif"}}, []string{}); strings.Count(same, "@font-face") != 1 {
		t.Errorf("one face used for both was embedded twice")
	}
	if !strings.Contains(Catalog(), "data-edge") || len(OptionValues("nav")) == 0 {
		t.Fatal("the catalog does not list the page options")
	}
}

// A photo band shows its photo however it is set (the drawing's inline
// background, or --img in a built app), and keeps its scrim under a texture.
func TestPhotoBandCSS(t *testing.T) {
	for _, want := range []string{
		`.section-photo.has-img{color:#fff;background:var(--img) center/cover no-repeat}`,
		`-webkit-mask:none;mask:none}`,
		`:root[data-frame="boxed"][data-surface]:not([data-surface="mesh"]) body::before{position:absolute}`,
	} {
		if !strings.Contains(baseCSS, want) {
			t.Errorf("base.css lacks %s", want)
		}
	}
}

// WithSurface changes only the page texture: the other choices stay.
func TestWithSurface(t *testing.T) {
	doc := `<html data-kit="craft" data-palette="look" data-surface="paper" lang="en"><body></body></html>`
	got := WithSurface(doc, "linen")
	if !strings.Contains(got, `data-surface="linen"`) || strings.Contains(got, `"paper"`) || !strings.Contains(got, `data-palette="look"`) || !strings.Contains(got, `lang="en"`) {
		t.Fatalf("WithSurface = %s", got)
	}
	if plain := WithSurface(doc, ""); strings.Contains(plain, "data-surface") {
		t.Fatalf("a plain page keeps a texture: %s", plain)
	}
}

// An icon the kit does not have is named with the kit's closest ones; a
// known icon and a self-drawn shape are not.
func TestUnknownIcons(t *testing.T) {
	doc := `<svg class="i"><use href="#i-cupcake"/></svg><svg class="i"><use href="#i-cake"/></svg><svg viewBox="0 0 24 24"><path d="M2 2h20"/></svg>`
	got := UnknownIcons(doc)
	if len(got) != 1 {
		t.Fatalf("unknown icons = %v", got)
	}
	near := got["cupcake"]
	if !slices.Contains(near, "cake") || !slices.Contains(near, "cake-slice") {
		t.Fatalf("near cupcake = %v", near)
	}
}

// The timetable first-screen composition is styled and offered: base.css
// defines its first-screen classes and an academic look naming it is listed.
func TestTimetableComposition(t *testing.T) {
	for _, want := range []string{".timetable-hero", ".timetable-next"} {
		if !strings.Contains(baseCSS, want) {
			t.Errorf("base.css lacks %s", want)
		}
	}
	cat := CatalogOf(Offer{Looks: []LookOption{{Kit: "academic", Composition: "timetable", Font: "young-serif"}}})
	if !strings.Contains(cat, "Compositions: timetable.") || !strings.Contains(cat, "\n- timetable: ") {
		t.Errorf("the catalogue does not offer the timetable composition to academic:\n%s", cat)
	}
}

// The menu first-screen composition is styled and offered: base.css defines
// its first-screen classes and a craft look naming it is listed.
func TestMenuComposition(t *testing.T) {
	for _, want := range []string{".menu-hero", ".menu-board"} {
		if !strings.Contains(baseCSS, want) {
			t.Errorf("base.css lacks %s", want)
		}
	}
	cat := CatalogOf(Offer{Looks: []LookOption{{Kit: "craft", Composition: "menu", Font: "fraunces"}}})
	if !strings.Contains(cat, "Compositions: menu.") || !strings.Contains(cat, "\n- menu: ") {
		t.Errorf("the catalogue does not offer the menu composition to craft:\n%s", cat)
	}
}

// Every surface a page names gets its texture, and a section using it as a
// class is isolated so the texture stays behind its content.
func TestEverySurfaceIsStyledAndIsolated(t *testing.T) {
	isolated := ""
	for _, line := range strings.Split(baseCSS, "\n") {
		if strings.HasPrefix(line, ":is(.tex-") && strings.HasSuffix(line, "{position:relative;isolation:isolate}") {
			isolated = line
		}
	}
	for _, id := range SurfaceIDs() {
		if id != "mesh" && !strings.Contains(baseCSS, `:root[data-surface="`+id+`"]`) {
			t.Errorf("surface %q has no texture", id)
		}
		if !strings.Contains(isolated, ".tex-"+id+",") && !strings.Contains(isolated, ".tex-"+id+")") {
			t.Errorf("surface %q is not isolated as a section class", id)
		}
	}
}

// Markup a drawing gets slightly wrong still lays out: a section with no
// container keeps the page's side margins, timetable rows written as
// timetables are rows, a lone child fills the timetable first screen, and a
// short last row of facts leaves no filled cell.
func TestBaseCSSToleratesLooseMarkup(t *testing.T) {
	for _, want := range []string{
		":is(.section,.timetable-hero,.menu-hero):not(.split-photo,.photo-hero,:has(>.container,>.narrow,>.links,>.split-photo-text)){padding-inline:",
		":is(.split-photo,:has(>.split-photo-text)){display:grid;",
		".timetable:has(>.day,>.time){display:grid;",
		".timetable-hero>:only-child{grid-column:1/-1}",
		".photo-hero-over>.media.has-img~.photo-hero-text",
		".section-band{--muted:",
		".section-band .btn-ghost{color:",
		":root[data-footer=\"band\"] .footer :is(a:not(.btn),",
		".link-list>a:first-child :is(h2,h3,h4,p,span,.muted,.small,small){color:inherit}",
		".photo-hero>.container>.media{--ratio:21/9;",
		".masthead nav a:not(.btn){",
		".nav{position:sticky;top:0;z-index:20;min-width:0;max-width:100%;",
		":is(.main,.app>main){padding:1.75rem}",
		".app>.sidebar{position:sticky;top:0;align-self:start;height:100vh;",
		"body:has([data-screen]:not([hidden]) .app,.app [data-screen]:not([hidden])) :is(.nav,.footer,header,footer):not(.app *,[data-screen] *)",
		"@media (max-width:820px){.app>.sidebar{display:flex;position:fixed;inset:auto 0 0 0;",
		".section-primary :is(.muted,.lead,.eyebrow){color:var(--on-primary)}",
		":is(.section-dark,.section-primary) .card{background-color:var(--surface)}",
		".app{display:grid;grid-template-columns:var(--sidebar,250px) minmax(0,1fr);",
		".sidebar :is(nav,.nav-links,ul){display:flex;flex-direction:column;",
		".app>:is(.main,main) .section{padding:0;",
		".bars>*::before{content:\"\";flex:0 1 var(--v,50%);",
		".topbar{flex-wrap:wrap;",
		":where(.table,table:not([class])){display:block;overflow-x:auto}",
		":where(.gallery-hero){display:flex;grid-template-rows:none;",
		".invite-date span{font-family:var(--font-body);",
		".has-img:not(.section-photo)>:not(.float-card,.media-caption,.photo-hero-text){visibility:hidden}",
		".logo.has-img{color:transparent;text-shadow:none}",
		".photo-hero-over>.media>.photo-hero-text{position:absolute;",
		".container>.split-photo>.media{border-radius:var(--radius)}",
		".media{position:relative;max-width:100%;min-width:0;",
		".footer>:not(.container,.narrow){padding-inline:",
		":where(.gallery-hero){display:grid;",
		":where(.gallery-hero:not(:has(>.media:nth-child(4 of .media)))){grid-template-columns:2fr 1fr}",
		":where(.gallery-hero>.media:nth-child(4 of .media):nth-last-child(1 of .media)){grid-column:span 2}",
	} {
		if !strings.Contains(baseCSS, want) {
			t.Errorf("base.css lacks %q", want)
		}
	}
	if strings.Contains(baseCSS, ".facts{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:1px;background:var(--border)") {
		t.Error("facts still paint their gaps, which fills an empty last cell")
	}
}

// A page that builds its icon references from its data names the icons only
// in quoted strings: those join the sprite, and a page without such a
// reference keeps only the icons it names in full.
func TestIconsUsed_ReferencesBuiltAsThePageRuns(t *testing.T) {
	built := "<svg class=\"i\"><use href=\"#i-cake\"/></svg><script>el.innerHTML=items.map(p=>`<use href=\"#i-${p.cold?\"snowflake\":'package'}\"/>`)</script>"
	got := IconsUsed(built)
	for _, want := range []string{"cake", "snowflake", "package"} {
		if !slices.Contains(got, want) {
			t.Fatalf("IconsUsed = %v, missing %s", got, want)
		}
	}
	if joined := IconsUsed(`<script>use.setAttribute("href", "#i-" + icon); const icon = "leaf";</script>`); !slices.Contains(joined, "leaf") {
		t.Fatalf("IconsUsed with a joined reference = %v", joined)
	}
	if plain := IconsUsed(`<p class="home">x</p><use href="#i-cake"/>`); !slices.Equal(plain, []string{"cake"}) {
		t.Fatalf("IconsUsed without a built reference = %v", plain)
	}
}
