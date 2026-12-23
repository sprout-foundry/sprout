package mockup

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/mockup/kit"
)

const page = `<!doctype html><html data-kit="soft" data-palette="sage"><body><section data-screen="home"><h1>Crumb</h1></section><section data-screen="menu"></section></body></html>`

// replies answers each model call in turn, streaming whole replies in pieces.
func replies(t *testing.T, answers ...string) (StreamText, *[]string) {
	t.Helper()
	var asked []string
	return func(_ context.Context, system, user string, onChunk func(string)) (string, error) {
		asked = append(asked, user)
		if len(asked) > len(answers) {
			return "", errors.New("no answer")
		}
		a := answers[len(asked)-1]
		if onChunk != nil {
			for i := 0; i < len(a); i += 40 {
				end := min(i+40, len(a))
				onChunk(a[i:end])
			}
		}
		return a, nil
	}, &asked
}

type events []string

func (e *events) publish(event string, _ map[string]any) { *e = append(*e, event) }

func TestDraw_WholeFromThePlanStreams(t *testing.T) {
	stream, _ := replies(t, "Here it is:\n"+page)
	var got events
	res, err := Draw(context.Background(), stream, Request{Plan: []byte(`{"name":"Crumb"}`)}, got.publish)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "whole" || strings.Join(res.Screens, ",") != "home,menu" {
		t.Fatalf("result = %+v", res)
	}
	if !strings.Contains(res.HTML, `<h1 data-c="c1">Crumb</h1>`) || res.HTML == page {
		t.Fatal("the result is the assembled document, kit included")
	}
	if got[0] != EventStart || got[len(got)-1] != EventDone || !strings.Contains(strings.Join(got, ","), EventChunk) {
		t.Fatalf("events = %v", got)
	}
}

func TestDraw_InTheProductsOwnLook(t *testing.T) {
	product := `<!doctype html><html data-kit="clean" data-palette="project"><head></head><body><section data-screen="board"><h1>Board</h1></section></body></html>`
	stream, asked := replies(t, product)
	look := &kit.Look{Colors: map[string]string{"primary": "#7c3aed", "bg": "#0b0d12"}, FontBody: "Inter, sans-serif", Dark: true}
	res, err := Draw(context.Background(), stream, Request{Plan: []byte(`{"brief":"archive cards"}`), Look: look, LookNotes: "a dark app with a left sidebar"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains((*asked)[0], `data-palette="project"`) || !strings.Contains((*asked)[0], "a dark app with a left sidebar") {
		t.Fatalf("the model is told about the product: %s", (*asked)[0])
	}
	if !strings.Contains(res.HTML, "--primary:#7c3aed;") || !strings.Contains(res.HTML, `name="mockupkit-look"`) {
		t.Fatal("the finished page carries the product's look")
	}
	// The variety steering is for new ideas: a product's screen gets no
	// direction or kit offer, and is told to keep its own type and layout.
	if strings.Contains((*asked)[0], "lean toward") || strings.Contains((*asked)[0], "take one of these looks") {
		t.Fatalf("a product's screen was steered like a new idea: %s", (*asked)[0])
	}
	if !strings.Contains((*asked)[0], "Name no data-font") || !strings.Contains((*asked)[0], "the way the product's existing screens are") {
		t.Fatalf("the product's own type and layout are not asked for: %s", (*asked)[0])
	}
	withFont := strings.Replace(product, `data-palette="project"`, `data-palette="project" data-font="fraunces"`, 1)
	stream, _ = replies(t, withFont)
	if res, err = Draw(context.Background(), stream, Request{Plan: []byte(`{"brief":"archive cards"}`), Look: look}, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.HTML, `font-family:"Fraunces"`) {
		t.Fatal("a product's screen got a bundled font over its own type")
	}
	// A new idea is drawn as before: nothing about a product.
	stream, asked = replies(t, page)
	if _, err := Draw(context.Background(), stream, Request{Plan: []byte(`{"name":"Crumb"}`)}, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains((*asked)[0], "existing product") {
		t.Fatal("no product look for a new idea")
	}
	if !strings.Contains((*asked)[0], "take one of these looks") {
		t.Fatal("a new idea is not offered its kits")
	}
}

func TestDraw_AChangeIsMadeByEdits(t *testing.T) {
	stream, asked := replies(t, "<<<FIND\n<h1>Crumb</h1>\n===\n<h1>Fresh Crumb</h1>\n>>>")
	res, err := Draw(context.Background(), stream, Request{Saved: page, Change: "rename it"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "edit" || !strings.Contains(res.HTML, "Fresh Crumb") || len(*asked) != 1 {
		t.Fatalf("result = %s, asked %d", res.Mode, len(*asked))
	}
}

func TestDraw_EditsThatDoNotApplyDrawItWhole(t *testing.T) {
	changed := strings.Replace(page, "Crumb", "Fresh Crumb", 1)
	stream, asked := replies(t, "<<<FIND\n<h2>Nope</h2>\n===\nx\n>>>", changed)
	res, err := Draw(context.Background(), stream, Request{Saved: page, Change: "rename it", Part: "the title"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "whole" || !strings.Contains(res.HTML, "Fresh Crumb") {
		t.Fatalf("result = %+v", res.Mode)
	}
	if !strings.Contains((*asked)[1], "On the title: rename it") {
		t.Fatalf("the whole draw is asked for the change: %q", (*asked)[1])
	}
}

func TestDraw_ABareRequestNeedsAPlanOrAChange(t *testing.T) {
	stream, asked := replies(t, page)
	if _, err := Draw(context.Background(), stream, Request{}, nil); !errors.Is(err, ErrNothingToDraw) {
		t.Fatalf("err = %v", err)
	}
	if len(*asked) != 0 {
		t.Fatalf("the model must not be called when there is nothing to draw from: %v", *asked)
	}
}

func TestDraw_ChangeWithoutPlanDrawsAWholeDocument(t *testing.T) {
	// The thin request: no plan and no saved mockup, just a change in the
	// person's words. The whole document is drawn from the change.
	stream, asked := replies(t, page)
	res, err := Draw(context.Background(), stream, Request{Change: "an agent using an MCP for SQL"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "whole" || !strings.Contains(res.HTML, "Crumb") {
		t.Fatalf("result = %+v", res)
	}
	if !strings.Contains((*asked)[0], "an agent using an MCP for SQL") {
		t.Fatalf("the request must carry the change: %q", (*asked)[0])
	}
}

func TestDraw_AFailureAfterItBeganSaysSo(t *testing.T) {
	stream, _ := replies(t, "I could not draw that.")
	var got events
	_, err := Draw(context.Background(), stream, Request{Plan: []byte(`{}`)}, got.publish)
	if err == nil || !strings.Contains(err.Error(), "did not come out as a page") {
		t.Fatalf("err = %v", err)
	}
	if got[len(got)-1] != EventError {
		t.Fatalf("events = %v", got)
	}
}

// A different look on purpose redraws the whole page, steering away from the
// current look; the person's recent looks are steered away from too.
func TestDraw_FreshAndAvoid(t *testing.T) {
	other := strings.Replace(page, `data-kit="soft" data-palette="sage"`, `data-kit="retro" data-palette="ocean" data-composition="band"`, 1)
	stream, asked := replies(t, other)
	res, err := Draw(context.Background(), stream, Request{
		Saved: kit.Assemble(page), Fresh: true,
		Avoid: []kit.Choice{{Kit: "craft", Palette: "terracotta", Composition: "art", Font: "fraunces"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "whole" || len(*asked) != 1 {
		t.Fatalf("mode = %s, asked %d", res.Mode, len(*asked))
	}
	ask := (*asked)[0]
	for _, want := range []string{"a different look", "a kit other than soft, craft", "a palette family other than", "a first-screen composition other than art"} {
		if !strings.Contains(ask, want) {
			t.Errorf("the request does not say %q:\n%s", want, ask)
		}
	}
	if c := kit.ChoiceOf(res.HTML); c.Kit != "retro" || c.Composition != "band" {
		t.Errorf("result choice = %+v", c)
	}
}

func TestSteerRequestIsEmptyWithNothingToAvoid(t *testing.T) {
	if s := steerRequest(nil, false, "", nil); s != "" {
		t.Errorf("steer = %q", s)
	}
}

// A whole redraw with Keep uses exactly that kit, palette, composition and
// font, whatever the model chose, and ignores Avoid.
func TestDraw_KeepOnWholeRedraw(t *testing.T) {
	kept := kit.Choice{Kit: "soft", Palette: "sage-linen", Composition: "band", Font: "fraunces"}
	other := strings.Replace(page, `data-kit="soft" data-palette="sage"`, `data-kit="retro" data-palette="ocean" data-composition="band"`, 1)
	stream, asked := replies(t, other)
	res, err := Draw(context.Background(), stream, Request{
		Plan:  []byte(`{"name":"Crumb"}`),
		Keep:  &kept,
		Avoid: []kit.Choice{{Kit: "craft", Palette: "terracotta", Composition: "art", Font: "fraunces"}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(*asked) != 1 || !strings.Contains((*asked)[0], "Keep the current design") || strings.Contains((*asked)[0], "recent designs") {
		t.Fatalf("the ask = %v", *asked)
	}
	if c := kit.ChoiceOf(res.HTML); c.Kit != "soft" || c.Palette != "sage-linen" || c.Composition != "band" || c.Font != "fraunces" {
		t.Fatalf("choice = %+v", c)
	}
}

// A whole redraw of a saved update keeps the saved design: Saved without
// Fresh keeps ChoiceOf(Saved), and the current look is not steered away from.
func TestDraw_SavedKeepsItsChoice(t *testing.T) {
	fresh := strings.Replace(page, `data-kit="soft" data-palette="sage"`, `data-kit="retro" data-palette="ocean" data-composition="band" data-font="fraunces"`, 1)
	stream, asked := replies(t, "<<<FIND\n<h2>Nope</h2>\n===\nx\n>>>", fresh)
	res, err := Draw(context.Background(), stream, Request{Saved: kit.Assemble(page), Change: "rename it"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "whole" {
		t.Fatalf("mode = %s", res.Mode)
	}
	saved := kit.ChoiceOf(kit.Assemble(page))
	if c := kit.ChoiceOf(res.HTML); c.Kit != saved.Kit || c.Palette != saved.Palette || c.Composition != saved.Composition || c.Font != saved.Font {
		t.Fatalf("choice = %+v, want %+v", c, saved)
	}
	if len(*asked) != 2 || !strings.Contains((*asked)[1], "data-kit=\"soft\"") {
		t.Fatalf("the whole redraw was asked to keep the saved design: %v", *asked)
	}
}

// Fresh (a different look on purpose) picks anew even with Saved set.
func TestDraw_FreshPicksAnew(t *testing.T) {
	other := strings.Replace(page, `data-kit="soft" data-palette="sage"`, `data-kit="retro" data-palette="ocean" data-composition="band" data-font="fraunces"`, 1)
	stream, _ := replies(t, other)
	res, err := Draw(context.Background(), stream, Request{Saved: kit.Assemble(page), Fresh: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != "whole" {
		t.Fatalf("mode = %s", res.Mode)
	}
	if c := kit.ChoiceOf(res.HTML); c.Kit == kit.ChoiceOf(kit.Assemble(page)).Kit {
		t.Fatalf("Fresh kept the old design: %+v", c)
	}
}

// A business's brand is drawn as a new idea is, in the brand's colours, type
// and corners: no existing product's screens to copy.
func TestDraw_InABrand(t *testing.T) {
	page := `<!doctype html><html data-kit="soft" data-palette="project"><head></head><body><section data-screen="home"><h1>Example Yoga</h1></section></body></html>`
	stream, asked := replies(t, page)
	look := &kit.Look{Colors: map[string]string{"primary": "#4f6f52"}, FontHead: "Georgia, serif"}
	res, err := Draw(context.Background(), stream, Request{Plan: []byte(`{"brief":"a yoga class"}`), Look: look, LookNotes: "calm and earthy", LookIsBrand: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	q := (*asked)[0]
	if !strings.Contains(q, "Draw this in the business's brand") || !strings.Contains(q, "calm and earthy") {
		t.Fatalf("the model is not told about the brand: %s", q)
	}
	if strings.Contains(q, "existing product") || strings.Contains(q, "not as a marketing page") {
		t.Fatalf("a brand was drawn as an existing product's screen: %s", q)
	}
	if !strings.Contains(res.HTML, "--primary:#4f6f52;") {
		t.Fatal("the finished page carries the brand's colours")
	}
}

// A new design is offered a few kits and first screens, not the whole kit.
func TestDraw_NewDesignIsOfferedAShortlistOfKits(t *testing.T) {
	var system string
	stream := func(_ context.Context, s, _ string, _ func(string)) (string, error) {
		system = s
		return page, nil
	}
	plan := []byte(`{"goal":"A florist's stall with this week's bouquets"}`)
	if _, err := Draw(context.Background(), stream, Request{Plan: plan, Seed: 7}, nil); err != nil {
		t.Fatal(err)
	}
	kits := system[strings.Index(system, "Kits (data-kit)"):strings.Index(system, "First-screen compositions")]
	if n := strings.Count(kits, "\n- "); n != KitShortlistSize {
		t.Errorf("offered %d kits, want %d:\n%s", n, KitShortlistSize, kits)
	}
	if !strings.Contains(system, "do not name others") {
		t.Error("the charter does not hold the model to the kits on offer")
	}
}

// A draw in a product's or brand's own look keeps the whole kit to choose
// from and is offered no looks; a project with no styling of its own yet is
// a new design and is offered them.
func TestDraw_OnlyANewDesignIsOfferedLooks(t *testing.T) {
	look := &kit.Look{Colors: map[string]string{"primary": "#7c3aed", "bg": "#0b0d12"}, Dark: true}
	root := t.TempDir()
	for name, c := range map[string]struct {
		req     Request
		offered bool
	}{
		"product":          {Request{Plan: []byte(`{"brief":"archive cards"}`), Look: look}, false},
		"brand":            {Request{Plan: []byte(`{"brief":"a bakery"}`), Look: look, LookIsBrand: true}, false},
		"unstyled project": {Request{Plan: []byte(`{"brief":"a bakery"}`), Root: root, Files: dirFiles{root}}, true},
		"new idea":         {Request{Plan: []byte(`{"brief":"a bakery"}`)}, true},
	} {
		var system, user string
		stream := func(_ context.Context, s, u string, _ func(string)) (string, error) {
			system, user = s, u
			return page, nil
		}
		if _, err := Draw(context.Background(), stream, c.req, nil); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := kitsListed(kit.Catalog())
		if c.offered {
			want = KitShortlistSize
		}
		if n := kitsListed(system); n != want {
			t.Errorf("%s: the catalogue lists %d kits, want %d", name, n, want)
		}
		if got := strings.Contains(system, "do not name others") && strings.Contains(user, "take one of these looks"); got != c.offered {
			t.Errorf("%s: offered looks = %v, want %v", name, got, c.offered)
		}
	}
}

func kitsListed(catalogue string) int {
	return strings.Count(catalogue[strings.Index(catalogue, "Kits (data-kit)"):strings.Index(catalogue, "First-screen compositions")], "\n- ")
}
