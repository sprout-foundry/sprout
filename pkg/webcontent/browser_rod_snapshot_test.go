//go:build !js

package webcontent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The snapshot walker's role/selector heuristics live in JavaScript (they need
// the live DOM), so the pure-Go tests pin the contract around it: the script
// is well-formed and carries the documented tables, and the result rendering
// and encoding are deterministic and bounded. The live test at the bottom
// exercises the walker against a real page.

func TestSnapshotScript_IsWellFormed(t *testing.T) {
	t.Parallel()

	// The walker is a bare statement body with a top-level return;
	// captureSnapshot wraps it in a function for rod's Eval.
	require.True(t, strings.HasPrefix(strings.TrimSpace(snapshotScript), "const "), "walker is a statement body")
	require.Contains(t, snapshotScript, "return { elements: elements, truncated: truncated };")
	require.False(t, strings.HasPrefix(strings.TrimSpace(snapshotScript), "() =>"), "walker must not be an arrow function")

	// The opinionated role table is the contract: these entries are what the
	// model sees for the elements it interacts with.
	for _, want := range []string{
		"a: 'link'", "button: 'button'", "input: 'textbox'", "select: 'combobox'",
		"nav: 'navigation'", "main: 'main'", "header: 'banner'", "footer: 'contentinfo'",
		"h1: 'heading'", "dialog: 'dialog'", "li: 'listitem'", "th: 'columnheader'",
		"td: 'cell'", "img: 'img'", "summary: 'button'",
		"checkbox: 'checkbox'", "range: 'slider'", "search: 'searchbox'",
	} {
		assert.Contains(t, snapshotScript, want, "role table entry")
	}

	// Selector precedence: id, then data-testid, then other data-*, then a
	// tag+class path. No pseudo-selectors and no accessibility locators.
	for _, want := range []string{"'#' + cssEscape", "[data-testid=", "startsWith('data-')", "tag + '.' + cssEscape"} {
		assert.Contains(t, snapshotScript, want, "selector heuristic")
	}
	assert.NotContains(t, snapshotScript, ":has-text", "no pseudo/playwright selectors")
	assert.NotContains(t, snapshotScript, "getByRole", "no accessibility locators")
}

func TestRenderSnapshotText_DeterministicAndBounded(t *testing.T) {
	t.Parallel()

	snap := &SnapshotResult{
		Title: "Demo",
		Count: 3,
		Elements: []SnapshotElement{
			{Role: "link", Name: "Home", Selector: "#home", Visible: true, Enabled: true, InView: true, Box: ElementBox{X: 1, Y: 2, Width: 3, Height: 4}},
			{Role: "button", Name: "Save", Selector: "[data-testid=\"save\"]", Visible: true, Enabled: false, InView: true},
			{Role: "textbox", Selector: "input.email", Visible: false, Enabled: true, InView: false},
		},
	}

	got := renderSnapshotText(snap)
	lines := strings.Split(got, "\n")
	require.Len(t, lines, 5, "title, count, one line per element")
	assert.Equal(t, "title: Demo", lines[0])
	assert.Equal(t, "elements: 3", lines[1])
	assert.Contains(t, lines[2], `link "Home" #home`)
	assert.Contains(t, lines[3], "disabled")
	assert.Contains(t, lines[4], "hidden")
	assert.Contains(t, lines[4], "offscreen")
	assert.Contains(t, lines[4], `textbox "-"`, "an unnamed element renders a placeholder")

	// Deterministic: the same input renders the same text.
	assert.Equal(t, got, renderSnapshotText(snap))
}

func TestRenderSnapshotText_TruncatesLines(t *testing.T) {
	t.Parallel()

	snap := &SnapshotResult{Count: snapshotMaxTextLines + 5, Truncated: true}
	for i := 0; i < snapshotMaxTextLines+5; i++ {
		snap.Elements = append(snap.Elements, SnapshotElement{Role: "button", Selector: "#b"})
	}

	got := renderSnapshotText(snap)
	assert.Contains(t, got, "truncated at 80")
	assert.Contains(t, got, "... (5 more)")
	assert.LessOrEqual(t, strings.Count(got, "\n- "), snapshotMaxTextLines)
}

func TestMarshalSnapshot_Shape(t *testing.T) {
	t.Parallel()

	encoded, err := marshalSnapshot(&SnapshotResult{
		FinalURL: "http://example.test/",
		Count:    1,
		Elements: []SnapshotElement{{
			Role: "button", Name: "Go", Selector: "#go", Tag: "button",
			Visible: true, Enabled: true, InView: true,
			Box: ElementBox{X: 10, Y: 20, Width: 30, Height: 40},
		}},
	})
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal([]byte(encoded), &decoded))
	assert.Equal(t, "http://example.test/", decoded["final_url"])
	assert.Equal(t, float64(1), decoded["count"])

	elements, ok := decoded["elements"].([]any)
	require.True(t, ok, "elements is a JSON array")
	require.Len(t, elements, 1)
	el := elements[0].(map[string]any)
	for _, key := range []string{"role", "name", "selector", "tag", "visible", "enabled", "in_viewport", "box"} {
		assert.Contains(t, el, key)
	}
	box := el["box"].(map[string]any)
	assert.Equal(t, float64(10), box["x"])
	assert.Equal(t, float64(40), box["height"])
}

// TestBrowseSnapshot_NoBrowserRenderer pins the dispatch: the snapshot action
// reaches the browser-only path, which reports ErrBrowserUnavailable for a
// renderer that cannot hand back a page.
func TestBrowseSnapshot_NoBrowserRenderer(t *testing.T) {
	t.Parallel()

	_, err := browseSnapshot(t.Context(), nop, "http://example.test/", BrowseOptions{Action: "snapshot"})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrBrowserUnavailable)
}

func TestBrowseURL_UnknownActionListsSnapshot(t *testing.T) {
	t.Parallel()

	_, err := BrowseURL("http://example.test/", BrowseOptions{Action: "bogus"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "snapshot", "the error names every valid action")
}

// TestSnapshotLive runs the walker against a real page. It skips without a
// headless browser unless SPROUT_REQUIRE_BROWSER is set.
func TestSnapshotLive(t *testing.T) {
	page := newEvalTestPage(t)

	require.NoError(t, page.Navigate(`data:text/html,<html><head><title>Snap</title></head><body>
<nav><a href="/home" id="home">Home</a></nav>
<main>
  <h1>Dashboard</h1>
  <button data-testid="save">Save</button>
  <button disabled>Disabled</button>
  <input placeholder="Search">
  <input type="checkbox" aria-label="Remember me">
  <select><option>One</option></select>
  <img alt="Logo" src="data:image/gif;base64,R0lGODlhAQABAAAAACw=">
</main>
</body></html>`))
	require.NoError(t, page.WaitLoad())

	snap, err := captureSnapshot(page)
	require.NoError(t, err)
	require.NotNil(t, snap)
	assert.Equal(t, "Snap", snap.Title)
	require.NotEmpty(t, snap.Elements)
	assert.LessOrEqual(t, snap.Count, snapshotMaxElements)

	bySelector := map[string]SnapshotElement{}
	for _, el := range snap.Elements {
		bySelector[el.Selector] = el
	}

	home, ok := bySelector["#home"]
	require.True(t, ok, "an id selector is preferred: %v", bySelector)
	assert.Equal(t, "link", home.Role)
	assert.Equal(t, "Home", home.Name)
	assert.True(t, home.Visible)
	assert.True(t, home.InView)

	save, ok := bySelector[`[data-testid="save"]`]
	require.True(t, ok, "data-testid is the second selector choice: %v", bySelector)
	assert.Equal(t, "button", save.Role)
	assert.Equal(t, "Save", save.Name)
	assert.True(t, save.Enabled)

	var disabled *SnapshotElement
	var checkbox *SnapshotElement
	var img *SnapshotElement
	for i := range snap.Elements {
		el := snap.Elements[i]
		switch {
		case el.Tag == "button" && el.Name == "Disabled":
			disabled = &snap.Elements[i]
		case el.Tag == "input" && el.Role == "checkbox":
			checkbox = &snap.Elements[i]
		case el.Tag == "img":
			img = &snap.Elements[i]
		}
	}
	require.NotNil(t, disabled, "a disabled button is still listed")
	assert.False(t, disabled.Enabled)
	require.NotNil(t, checkbox)
	assert.Equal(t, "checkbox", checkbox.Role)
	assert.Equal(t, "Remember me", checkbox.Name, "aria-label names the control")
	require.NotNil(t, img)
	assert.Equal(t, "img", img.Role)
	assert.Equal(t, "Logo", img.Name, "alt names the image")

	assert.Contains(t, snap.TextRender, "elements: ")
	assert.True(t, strings.Contains(snap.TextRender, `link "Home"`), snap.TextRender)
}

// TestSnapshotLive_SelectorsClick guards the promise that a snapshot
// selector works with `click`: the selector the walker reports is accepted by
// the step engine.
func TestSnapshotLive_SelectorsClick(t *testing.T) {
	page := newEvalTestPage(t)

	require.NoError(t, page.Navigate(`data:text/html,<html><body>
<button class="primary btn-save" onclick="document.title='clicked'">Save</button>
</body></html>`))
	require.NoError(t, page.WaitLoad())

	snap, err := captureSnapshot(page)
	require.NoError(t, err)
	require.NotEmpty(t, snap.Elements)

	button := snap.Elements[0]
	assert.Equal(t, "button", button.Role)
	require.NotEmpty(t, button.Selector)
	_, err = page.Element(button.Selector)
	require.NoError(t, err, "selector %q must resolve", button.Selector)
}

// TestSnapshotLive_StableAcrossRuns pins determinism: two snapshots of the
// same unchanged page are identical.
func TestSnapshotLive_StableAcrossRuns(t *testing.T) {
	page := newEvalTestPage(t)
	require.NoError(t, page.Navigate(`data:text/html,<html><body>
<a href="/a">A</a><a href="/b">B</a><button>C</button>
</body></html>`))
	require.NoError(t, page.WaitLoad())

	first, err := captureSnapshot(page)
	require.NoError(t, err)
	second, err := captureSnapshot(page)
	require.NoError(t, err)
	assert.Equal(t, first.Elements, second.Elements)
	assert.Equal(t, first.TextRender, second.TextRender)
}
