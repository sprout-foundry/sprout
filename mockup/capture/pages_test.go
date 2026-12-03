package capture

import (
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/mockup"
)

const (
	homeHTML = `<!doctype html><html lang="en"><head><title>Home</title><style>
body { margin: 0; }
.hero { color: red; }
</style></head><body style="width:390px">
<nav><a href="/">Home</a> <a href="/our-menu/">Our menu</a> <a href="https://example.org/">outside</a></nav>
<h1>Welcome</h1>
</body></html>`
	menuHTML = `<!doctype html><html lang="en"><head><title>Menu</title><style>
body { margin: 0; }
.menu { padding: 4px; }
</style></head><body style="width:390px">
<h1>Our menu</h1>
<a href="/">Home</a>
</body></html>`
)

func home() Page {
	return Page{URL: "https://example.com/", Title: "Home", HTML: homeHTML}
}

func menu() Page {
	return Page{URL: "https://example.com/our-menu/", Title: "Menu", HTML: menuHTML}
}

func TestPages_OneSectionPerPage(t *testing.T) {
	out, err := Pages([]Page{home(), menu()})
	if err != nil {
		t.Fatal(err)
	}
	if ids := mockup.ScreenIDs(out); strings.Join(ids, ",") != "home,our-menu" {
		t.Errorf("screen ids = %v, want [home our-menu]", ids)
	}
	if strings.Count(out, `data-screen="home"`) != 1 || strings.Count(out, `data-screen="our-menu"`) != 1 {
		t.Errorf("sections with data-screen: %q", out)
	}
	if !strings.Contains(out, "<title>Home</title>") {
		t.Errorf("first page title kept: %q", out)
	}
}

func TestPages_NavigationAsDataGo(t *testing.T) {
	out, err := Pages([]Page{home(), menu()})
	if err != nil {
		t.Fatal(err)
	}
	// A link to a captured page: data-go and href="#".
	if !strings.Contains(out, `href="#" data-go="our-menu"`) && !strings.Contains(out, `data-go="our-menu" href="#"`) {
		t.Errorf("nav link to the menu is not data-go: %q", out)
	}
	if !strings.Contains(out, `data-go="home"`) {
		t.Errorf("nav link back home is not data-go: %q", out)
	}
	// An outside link stays exactly as it was.
	if !strings.Contains(out, `href="https://example.org/"`) {
		t.Errorf("outside link was not left alone: %q", out)
	}
	if strings.Contains(out, `data-go="`) && strings.Count(out, "https://example.org/") < 1 {
		t.Errorf("outside link was rewritten: %q", out)
	}
}

func TestPages_SharedStyleRuleKeptOnce(t *testing.T) {
	out, err := Pages([]Page{home(), menu()})
	if err != nil {
		t.Fatal(err)
	}
	n := strings.Count(out, "margin: 0")
	if n != 1 {
		t.Errorf("shared rule appears %d times: %q", n, out)
	}
	if !strings.Contains(out, ".menu") {
		t.Errorf("menu's own rule is missing: %q", out)
	}
	if !strings.Contains(out, ".hero") {
		t.Errorf("home's own rule is missing: %q", out)
	}
}

func TestPages_KeysAndEdits(t *testing.T) {
	out, err := Pages([]Page{home(), menu()})
	if err != nil {
		t.Fatal(err)
	}
	// The result is keyed: the heading carries a data-c key.
	if !strings.Contains(out, `data-c="c4"`) {
		t.Errorf("texts are not keyed: %q", out)
	}
	// An edit through mockup.ApplyEdits changes a captured heading.
	edited, err := mockup.ApplyEdits(out, "<<<FIND\n<h1 data-c=\"c4\">Welcome</h1>\n===\n<h1 data-c=\"c4\">Welcome home</h1>\n>>>")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(edited, "Welcome home") {
		t.Errorf("edit did not change the captured heading: %q", edited)
	}
}

func TestPages_EmptyAndNoBody(t *testing.T) {
	if _, err := Pages(nil); err == nil {
		t.Error("no pages should be an error")
	}
	if _, err := Pages([]Page{{URL: "https://example.com/", Title: "Home", HTML: "<body></body>"}}); err == nil {
		t.Error("a page with no body should be an error")
	} else if !strings.Contains(err.Error(), "example.com") {
		t.Errorf("error names the page: %v", err)
	}
}

func TestPages_RepeatedPathGetSuffix(t *testing.T) {
	// Two captures of the same path: the second id gets a -2 suffix.
	out, err := Pages([]Page{home(), home()})
	if err != nil {
		t.Fatal(err)
	}
	if ids := mockup.ScreenIDs(out); strings.Join(ids, ",") != "home,home-2" {
		t.Errorf("screen ids = %v, want [home home-2]", ids)
	}
}

func TestPages_HTMLAttributesAndTitleKept(t *testing.T) {
	out, err := Pages([]Page{home(), menu()})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `<html lang="en">`) && !strings.Contains(out, `lang="en"`) {
		t.Errorf("first page's <html> attributes are not kept: %q", out)
	}
	if strings.Contains(out, "<title>Menu</title>") {
		t.Errorf("only the first page's <title> should be kept: %q", out)
	}
}

func TestPages_NothingFromTheSiteRuns(t *testing.T) {
	page := Page{URL: "https://example.com/", HTML: `<!doctype html><html><head>
<script>steal()</script><base href="https://example.org/"><meta http-equiv="refresh" content="0;url=https://example.org/">
<meta charset="utf-8"></head><body>
<h1 onclick="steal()">Welcome</h1>
<a href=" JaVa&#x09;script:steal()">Go</a>
<img src="https://example.com/a.jpg" onerror="steal()">
<iframe src="https://example.org/"></iframe><object data="x.swf"></object>
<svg><script>steal()</script><circle r="1"/></svg>
<form action="javascript:steal()"><button formaction="javascript:steal()">Send</button></form>
</body></html>`}
	out, err := Pages([]Page{page})
	if err != nil {
		t.Fatal(err)
	}
	low := strings.ToLower(out)
	for _, bad := range []string{"steal()", "<iframe", "<object", "<base", "http-equiv", "onclick", "onerror", "javascript:"} {
		if strings.Contains(low, bad) {
			t.Errorf("the design still carries %q:\n%s", bad, out)
		}
	}
	for _, kept := range []string{"Welcome", `src="https://example.com/a.jpg"`, `charset="utf-8"`, "<circle"} {
		if !strings.Contains(out, kept) {
			t.Errorf("the design lost %q:\n%s", kept, out)
		}
	}
}

func TestPages_MultiLineCommentsAreDropped(t *testing.T) {
	page := Page{URL: "https://example.com/", HTML: `<html><head><style>/* a {
note */ .a { color: red; }</style></head><body><p class="a">Hi</p></body></html>`}
	out, err := Pages([]Page{page})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "note") || !strings.Contains(out, ".a { color: red; }") {
		t.Fatalf("style = %s", out)
	}
}

func TestPages_TooBigIsAnError(t *testing.T) {
	big := strings.Repeat("<p>"+strings.Repeat("x", 1000)+"</p>", mockup.MaxBytes/1000+10)
	_, err := Pages([]Page{{URL: "https://example.com/", HTML: "<html><body>" + big + "</body></html>"}})
	if err == nil || !strings.Contains(err.Error(), "KB") {
		t.Fatalf("err = %v", err)
	}
}
