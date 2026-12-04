package slice

import (
	"strings"
	"testing"
)

// handResult builds a hand-written Result: one card component used three
// times (different text, image src and href per use), one base rule, and
// the component's own CSS once. The three uses come back out in the order
// they were declared.
func handResult(t *testing.T) *Result {
	t.Helper()
	card := Component{
		Name: "service",
		HTML: `<div class="card"><h3 data-c="c1">First</h3><img src="/a.png" data-cs="c2" alt="a"><a href="/a" data-ch="c3">Read</a></div>`,
		CSS:  ".card { padding: 1rem; border-radius: 8px; }",
		Inputs: []Input{
			{Key: "c1", Kind: "text"},
			{Key: "c2", Kind: "src"},
			{Key: "c3", Kind: "href"},
		},
	}
	results := []Use{
		{Component: "service", Values: map[string]string{"c1": "First", "c2": "/a.png", "c3": "/a"}},
		{Component: "service", Values: map[string]string{"c1": "Second", "c2": "/b.png", "c3": "/b"}},
		{Component: "service", Values: map[string]string{"c1": "Third", "c2": "/c.png", "c3": "/c"}},
	}
	return &Result{
		Title:      "Services",
		BaseCSS:    "body { margin: 0; }\n:root { --brand: #111; }",
		Components: []Component{card},
		Uses:       results,
	}
}

func TestRecompose_ThreeUsesOfOneComponent(t *testing.T) {
	doc, err := Recompose(handResult(t))
	if err != nil {
		t.Fatal(err)
	}
	// The three uses come out with their three different values, in order.
	for _, want := range []string{"First", "Second", "Third"} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing use text %q:\n%s", want, doc)
		}
	}
	for _, src := range []string{"/a.png", "/b.png", "/c.png"} {
		if !strings.Contains(doc, `src="`+src+`"`) {
			t.Errorf("missing use image %q:\n%s", src, doc)
		}
	}
	for _, href := range []string{"/a", "/b", "/c"} {
		if !strings.Contains(doc, `href="`+href+`"`) {
			t.Errorf("missing use href %q:\n%s", href, doc)
		}
	}
	// The three texts are not swapped.
	i := strings.Index(doc, "First")
	j := strings.Index(doc, "Second")
	k := strings.Index(doc, "Third")
	if !(i < j && j < k) {
		t.Errorf("uses out of order: First@%d Second@%d Third@%d", i, j, k)
	}
}

func TestRecompose_CSSOnceAndBaseFirst(t *testing.T) {
	doc, err := Recompose(handResult(t))
	if err != nil {
		t.Fatal(err)
	}
	// The component's CSS appears once, even though it is used three times.
	if n := strings.Count(doc, ".card { padding: 1rem;"); n != 1 {
		t.Errorf("component CSS appears %d times (want 1):\n%s", n, doc)
	}
	// The base CSS comes first.
	iBase := strings.Index(doc, "body { margin: 0; }")
	iComp := strings.Index(doc, ".card { padding: 1rem;")
	iBody := strings.Index(doc, "<body>")
	if !(iBase >= 0 && iBase < iComp && iComp < iBody) {
		t.Errorf("order wrong: base@%d component@%d body@%d", iBase, iComp, iBody)
	}
}

func TestRecompose_OrderKept(t *testing.T) {
	r := handResult(t)
	r.Order = []int{2, 0, 1}
	doc, err := Recompose(r)
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(doc, "Third")
	j := strings.Index(doc, "First")
	k := strings.Index(doc, "Second")
	if !(i >= 0 && j >= 0 && k >= 0 && i < j && j < k) {
		t.Errorf("order not kept: Third@%d First@%d Second@%d", i, j, k)
	}
}

func TestRecompose_ErrorsOnBadInput(t *testing.T) {
	if _, err := Recompose(nil); err == nil {
		t.Error("nil result should be an error")
	}
	if _, err := Recompose(&Result{Components: []Component{{Name: "x"}}}); err == nil {
		t.Error("result with no uses should be an error")
	}
	r := handResult(t)
	r.Uses[0].Values["c9"] = "x"
	if _, err := Recompose(r); err == nil {
		t.Error("unknown input key should be an error")
	}
	r2 := handResult(t)
	r2.Uses[0].Component = "nope"
	if _, err := Recompose(r2); err == nil {
		t.Error("unknown component should be an error")
	}
	r3 := handResult(t)
	r3.Order = []int{0, 0}
	if _, err := Recompose(r3); err == nil {
		t.Error("order listing a use twice should be an error")
	}
	r4 := handResult(t)
	r4.Order = []int{3}
	if _, err := Recompose(r4); err == nil {
		t.Error("order index out of range should be an error")
	}
}

func TestParse_RejectsEmptyResult(t *testing.T) {
	if _, err := Parse(`{"title":"T","components":[],"uses":[]}`); err == nil {
		t.Error("a result with no components or uses should be an error")
	}
	if _, err := Parse(`{"error":"selector not found: #x"}`); err == nil {
		t.Error("the page's error should be reported")
	}
	if _, err := Parse(`garbage`); err == nil {
		t.Error("garbage should be an error")
	}
}

func TestParse_Roundtrip(t *testing.T) {
	raw := `{"title":"T","baseCss":"body{}","components":[{"name":"a","html":"<div>x</div>","css":"","inputs":[]}],"uses":[{"component":"a","values":{},"items":[]}]}`
	r, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if r.Title != "T" || len(r.Components) != 1 || r.Components[0].Name != "a" {
		t.Errorf("unexpected result: %+v", r)
	}
	quoted := `"` + strings.ReplaceAll(raw, `"`, `\"`) + `"`
	r2, err := Parse(quoted)
	if err != nil {
		t.Fatal(err)
	}
	if r2.Title != "T" {
		t.Errorf("quoted parse lost the title: %+v", r2)
	}
}

func TestRecompose_ContainerWithItemUses(t *testing.T) {
	// A container holding a repeated group: the container's html holds a
	// hole, and each item use is the item component's html with its own
	// values.
	item := Component{
		Name:   "service",
		HTML:   `<div class="card"><h3 data-c="c1">One</h3><p data-c="c2">First value</p></div>`,
		CSS:    ".card { padding: 1rem; }",
		Inputs: []Input{{Key: "c1", Kind: "text"}, {Key: "c2", Kind: "text"}},
	}
	container := Component{
		Name:   "services",
		HTML:   `<section class="services"><h2>Services</h2><!-- items:service --></section>`,
		CSS:    ".services { display: grid; }",
		Inputs: []Input{},
	}
	r := &Result{
		Title:      "Services",
		BaseCSS:    "body { margin: 0; }",
		Components: []Component{container, item},
		Uses: []Use{
			{Component: "services", Values: map[string]string{}, Items: []Use{
				{Component: "service", Values: map[string]string{"c1": "One", "c2": "First value"}},
				{Component: "service", Values: map[string]string{"c1": "Two", "c2": "Second value"}},
			}},
		},
	}
	doc, err := Recompose(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"One", "Two", "First value", "Second value"} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing item text %q:\n%s", want, doc)
		}
	}
	// The item component's CSS appears once, even though two item uses.
	if n := strings.Count(doc, ".card { padding: 1rem;"); n != 1 {
		t.Errorf("item CSS appears %d times:\n%s", n, doc)
	}
	// The two item uses are in order.
	i := strings.Index(doc, "One")
	j := strings.Index(doc, "Two")
	if !(i >= 0 && j >= 0 && i < j) {
		t.Errorf("item uses out of order: One@%d Two@%d", i, j)
	}
}
