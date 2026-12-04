//go:build !js

package slice_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/mockup/slice"
	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

// inlinePage is the page the browser test slices, Recomposes and compares:
// an inline page, no network.
const inlinePage = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Slice Fixture</title>
<style>
  body { margin: 0; background: #fff; font-family: sans-serif; }
  header { background: #1f2937; color: #fff; padding: 1rem 2rem; }
  header nav a { color: #fbbf24; text-decoration: none; margin-right: 1rem; }
  main { max-width: 720px; margin: 2rem auto; padding: 1rem; }
  .cards { display: grid; grid-template-columns: repeat(2, 1fr); gap: 1rem; }
  .card { padding: 1rem; border-radius: 8px; background: #f3f4f6; }
  .card h3 { margin: 0 0 .5rem; }
  .card img { width: 100%; height: 80px; object-fit: cover; border-radius: 6px; }
  .card a { color: #2563eb; }
  footer { padding: 1rem 2rem; color: #6b7280; text-align: center; }
</style></head><body>
<header><nav><a href="/">Home</a><a href="/services">Services</a></nav></header>
<main><h1>Services</h1>
<section class="cards">
  <div class="card"><h3>First</h3><img src="/a.png" alt="a"><a href="/a">Read</a></div>
  <div class="card"><h3>Second</h3><img src="/b.png" alt="b"><a href="/b">Read</a></div>
  <div class="card"><h3>Third</h3><img src="/c.png" alt="c"><a href="/c">Read</a></div>
</section></main>
<footer>All rights reserved</footer>
</body></html>`

func requireBrowser(t *testing.T) {
	t.Helper()
	// The fleet machine the platform runs this on has no configured proxy.
	t.Setenv("SPROUT_HTTP_PROXY", "")
	s, err := webcontent.GetGlobalBrowser().OpenRodSession(context.Background())
	if err != nil {
		t.Skipf("no browser available: %v", err)
	}
	s.Close()
}

func openInline(t *testing.T, htmlText string) *webcontent.RodSession {
	t.Helper()
	s, err := webcontent.GetGlobalBrowser().OpenRodSession(context.Background())
	if err != nil {
		t.Skipf("no browser available: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	dir := t.TempDir()
	pagePath := filepath.Join(dir, "page.html")
	if err := os.WriteFile(pagePath, []byte(htmlText), 0o644); err != nil {
		t.Fatalf("write inline page: %v", err)
	}
	page := s.Page
	if err := page.Navigate("file://" + pagePath); err != nil {
		t.Fatalf("navigate: %v", err)
	}
	if err := page.WaitLoad(); err != nil {
		t.Fatalf("wait load: %v", err)
	}
	return s
}

func TestSlice_RecomposeMatchesOriginal(t *testing.T) {
	requireBrowser(t)
	s := openInline(t, inlinePage)
	page := s.Page

	// Run the slicer on the live page and parse the result.
	script, err := slice.Script(slice.Options{Selector: ""})
	if err != nil {
		t.Fatal(err)
	}
	res, err := page.Eval(webcontent.EvalStatement(script))
	if err != nil {
		t.Fatalf("run slicer: %v", err)
	}
	raw := res.Value.JSON("", "")
	result, err := slice.Parse(raw)
	if err != nil {
		t.Fatalf("parse slicer result: %v (raw: %.400s)", err, raw)
	}
	t.Logf("components: %d, uses: %d", len(result.Components), len(result.Uses))
	for i, comp := range result.Components {
		t.Logf("component %d %q: %d bytes of css, %d inputs", i, comp.Name, len(comp.CSS), len(comp.Inputs))
	}

	// The original page's visible text.
	orig, err := page.Eval(`() => document.body.innerText || ''`)
	if err != nil {
		t.Fatalf("eval innerText: %v", err)
	}
	originalInnerText := orig.Value.String()

	// Recompose and load the result.
	doc, err := slice.Recompose(result)
	if err != nil {
		t.Fatalf("recompose: %v", err)
	}
	t.Logf("recomposed html:\n%s", doc)

	dir := t.TempDir()
	outPath := filepath.Join(dir, "recomposed.html")
	if err := os.WriteFile(outPath, []byte(doc), 0o644); err != nil {
		t.Fatalf("write recomposed: %v", err)
	}
	s2, err := webcontent.GetGlobalBrowser().OpenRodSession(context.Background())
	if err != nil {
		t.Fatalf("open recomposed page: %v", err)
	}
	defer s2.Close()
	page2 := s2.Page
	if err := page2.Navigate("file://" + outPath); err != nil {
		t.Fatalf("navigate recomposed: %v", err)
	}
	if err := page2.WaitLoad(); err != nil {
		t.Fatalf("wait load recomposed: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	recomp, err := page2.Eval(`() => document.body.innerText || ''`)
	if err != nil {
		t.Fatalf("eval recomposed innerText: %v", err)
	}
	recomposedInnerText := recomp.Value.String()

	if recomposedInnerText != originalInnerText {
		t.Errorf("visible text differs:\n--- original ---\n%q\n--- recomposed ---\n%q", originalInnerText, recomposedInnerText)
	}
}
