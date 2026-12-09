//go:build !js

// browser_rod_snapshot.go implements the browse action "snapshot": a compact
// accessibility-style inventory of the interactive and landmark elements on
// the navigated page.
//
// This is an opinionated heuristic, not an ARIA conformance implementation.
// The role table below maps the elements a model actually interacts with onto
// the ARIA role a screen reader would announce for them; anything else is
// reported with its tag name as the role, and only elements that are
// interactive or structural are reported at all. The point is a short,
// deterministic list a model can read once and then click from — selectors
// are chosen so that `click` works with them (id, then data-testid, then a
// tag+class path), never a pseudo-selector or an accessibility locator.
package webcontent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-rod/rod"
)

// capturePageScreenshot writes a full-page screenshot, creating the
// directory when needed.
func capturePageScreenshot(page *rod.Page, outputPath string) error {
	data, err := page.Screenshot(true, nil)
	if err != nil {
		return fmt.Errorf("capture page screenshot: %w", err)
	}
	if dir := filepath.Dir(outputPath); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create screenshot directory %s: %w", dir, err)
		}
	}
	if err := os.WriteFile(outputPath, data, 0o644); err != nil {
		return fmt.Errorf("write screenshot %q: %w", outputPath, err)
	}
	return nil
}

const (
	// snapshotMaxElements bounds the inventory so a huge page cannot flood
	// the model's context. Elements are kept in document order.
	snapshotMaxElements = 80
	// snapshotNameMaxChars / snapshotSelectorMaxChars bound per-field text.
	snapshotNameMaxChars     = 120
	snapshotSelectorMaxChars = 200
	// snapshotMaxTextLines bounds the compact text rendering.
	snapshotMaxTextLines = 80
)

// SnapshotElement is one entry of the snapshot inventory.
type SnapshotElement struct {
	Role     string     `json:"role"`
	Name     string     `json:"name,omitempty"`
	Selector string     `json:"selector"`
	Tag      string     `json:"tag"`
	Visible  bool       `json:"visible"`
	Enabled  bool       `json:"enabled"`
	InView   bool       `json:"in_viewport"`
	Box      ElementBox `json:"box"`
}

// SnapshotResult is the structured result of the snapshot action.
type SnapshotResult struct {
	FinalURL   string            `json:"final_url"`
	Title      string            `json:"title,omitempty"`
	Count      int               `json:"count"`
	Truncated  bool              `json:"truncated,omitempty"`
	Elements   []SnapshotElement `json:"elements"`
	TextRender string            `json:"text,omitempty"`
}

// snapshotScript is the in-page walker. It returns {elements: [...],
// truncated: bool}; role/selector heuristics live here rather than in Go
// because they need the live DOM (computed style, bounding rects).
//
// The script is a bare statement body with a top-level return; captureSnapshot
// wraps it in a function expression because rod's Eval requires a callable.
const snapshotScript = `
    const MAX = 80;
  const NAME_MAX = 120;
  const SEL_MAX = 200;
  // Opinionated tag -> implicit role table (not a full ARIA parser).
  const TAG_ROLES = {
    a: 'link', button: 'button', input: 'textbox', select: 'combobox',
    textarea: 'textbox', form: 'form', nav: 'navigation', main: 'main',
    header: 'banner', footer: 'contentinfo', aside: 'complementary',
    dialog: 'dialog', h1: 'heading', h2: 'heading', h3: 'heading',
    h4: 'heading', h5: 'heading', h6: 'heading', section: 'region',
    ul: 'list', ol: 'list', li: 'listitem', table: 'table',
    thead: 'rowgroup', tbody: 'rowgroup', tr: 'row', th: 'columnheader',
    td: 'cell', img: 'img', summary: 'button', details: 'group',
  };
  const INPUT_ROLES = {
    button: 'button', submit: 'button', reset: 'button', checkbox: 'checkbox',
    radio: 'radio', range: 'slider', file: 'textbox', search: 'searchbox',
    email: 'textbox', password: 'textbox', number: 'spinbutton', hidden: 'none',
  };
  const STRUCTURAL = new Set(['form','nav','main','header','footer','aside','section','dialog','table','img','summary']);

  const name = (el) => {
    const aria = el.getAttribute('aria-label');
    if (aria && aria.trim()) return aria.trim();
    const labelledby = el.getAttribute('aria-labelledby');
    if (labelledby) {
      const parts = labelledby.split(/\s+/)
        .map((id) => { const t = document.getElementById(id); return t ? (t.textContent || '') : ''; })
        .join(' ').trim();
      if (parts) return parts;
    }
    if (el.tagName === 'IMG') {
      const alt = el.getAttribute('alt');
      if (alt && alt.trim()) return alt.trim();
    }
    const text = (el.innerText || el.textContent || '').replace(/\s+/g, ' ').trim();
    if (text) return text;
    const ph = el.getAttribute('placeholder');
    if (ph && ph.trim()) return ph.trim();
    const title = el.getAttribute('title');
    if (title && title.trim()) return title.trim();
    const value = el.getAttribute('value');
    if (value && value.trim() && (el.tagName === 'INPUT' || el.tagName === 'BUTTON')) return value.trim();
    return '';
  };

  const cssEscape = (v) => (window.CSS && CSS.escape) ? CSS.escape(v) : v.replace(/[^a-zA-Z0-9_-]/g, '\\$&');

  // Deterministic selector: id > data-testid > data-* > tag + class tail.
  const selector = (el) => {
    const id = el.getAttribute('id');
    if (id && id.trim() && document.querySelectorAll('#' + cssEscape(id.trim())).length === 1) {
      return '#' + cssEscape(id.trim());
    }
    const testid = el.getAttribute('data-testid');
    if (testid && testid.trim()) {
      return '[data-testid="' + testid.trim().replace(/"/g, '\\"') + '"]';
    }
    for (const attr of el.attributes) {
      if (attr.name.startsWith('data-') && attr.name !== 'data-testid' && attr.value && attr.value.trim()) {
        return '[' + attr.name + '="' + attr.value.trim().replace(/"/g, '\\"') + '"]';
      }
    }
    const tag = el.tagName.toLowerCase();
    const classes = Array.from(el.classList || []).filter((c) => c && !/^[0-9]/.test(c));
    // Take the last class: it is usually the modifier (e.g. "btn-primary")
    // rather than a generic utility class.
    for (let i = classes.length - 1; i >= 0 && i >= classes.length - 2; i--) {
      const candidate = tag + '.' + cssEscape(classes[i]);
      if (document.querySelectorAll(candidate).length === 1) return candidate;
    }
    return tag;
  };

  const role = (el) => {
    const explicit = el.getAttribute('role');
    if (explicit && explicit.trim()) return explicit.trim().split(/\s+/)[0];
    const tag = el.tagName.toLowerCase();
    if (tag === 'input') {
      const type = (el.getAttribute('type') || 'text').toLowerCase();
      return INPUT_ROLES[type] || 'textbox';
    }
    if (tag === 'a') return el.getAttribute('href') ? 'link' : 'generic';
    return TAG_ROLES[tag] || '';
  };

  const isInteractive = (el) => {
    const tag = el.tagName.toLowerCase();
    if (['a','button','input','select','textarea','summary','details'].includes(tag)) return true;
    if (el.hasAttribute('role')) return true;
    if (el.hasAttribute('onclick')) return true;
    if (el.hasAttribute('tabindex') && el.getAttribute('tabindex') !== '-1') return true;
    return false;
  };

  const vw = window.innerWidth || 0;
  const vh = window.innerHeight || 0;
  const elements = [];
  let truncated = false;
  const all = document.querySelectorAll('body *');
  for (const el of all) {
    const tag = el.tagName.toLowerCase();
    const r = role(el);
    const structural = STRUCTURAL.has(tag) || (el.hasAttribute('role') && !isInteractive(el));
    if (!isInteractive(el) && !structural) continue;
    if (r === 'none' || r === '') continue;
    const rect = el.getBoundingClientRect();
    const style = window.getComputedStyle(el);
    const visible = !!(rect.width || rect.height || el.getClientRects().length) &&
      style.visibility !== 'hidden' && style.display !== 'none' && style.opacity !== '0';
    // Skip hidden non-structural elements: an invisible button is not
    // clickable and only adds noise.
    if (!visible && !structural) continue;
    const disabled = el.disabled === true || el.getAttribute('aria-disabled') === 'true';
    const inView = visible && rect.bottom >= 0 && rect.right >= 0 && rect.top <= vh && rect.left <= vw;
    if (elements.length >= MAX) { truncated = true; break; }
    elements.push({
      role: r,
      name: name(el).slice(0, NAME_MAX),
      selector: selector(el).slice(0, SEL_MAX),
      tag: tag,
      visible: visible,
      enabled: !disabled,
      in_viewport: inView,
      box: { x: Math.round(rect.x), y: Math.round(rect.y), width: Math.round(rect.width), height: Math.round(rect.height) },
    });
  }
  return { elements: elements, truncated: truncated };
`

// captureSnapshot runs the walker on the page and returns the structured
// inventory plus its compact text rendering.
func captureSnapshot(page *rod.Page) (*SnapshotResult, error) {
	// The walker is wrapped in a function expression: rod's Eval requires a
	// callable, and the indirect-eval form (scriptAsStatement) cannot host a
	// top-level return.
	res, err := page.Eval("() => {" + snapshotScript + "}")
	if err != nil {
		return nil, fmt.Errorf("evaluate snapshot walker: %w", err)
	}
	payload := struct {
		Elements  []SnapshotElement `json:"elements"`
		Truncated bool              `json:"truncated"`
	}{}
	if res == nil || res.Value.Nil() {
		return &SnapshotResult{}, nil
	}
	if err := json.Unmarshal([]byte(res.Value.JSON("", "")), &payload); err != nil {
		return nil, fmt.Errorf("decode snapshot walker result: %w", err)
	}

	info, err := page.Info()
	if err != nil {
		return nil, fmt.Errorf("snapshot page info: %w", err)
	}
	out := &SnapshotResult{
		FinalURL:  info.URL,
		Title:     truncateForBrowseResult(info.Title, snapshotNameMaxChars),
		Count:     len(payload.Elements),
		Truncated: payload.Truncated,
		Elements:  payload.Elements,
	}
	out.TextRender = renderSnapshotText(out)
	return out, nil
}

// renderSnapshotText renders the inventory as one line per element, in
// document order — the compact form the model reads first.
func renderSnapshotText(snap *SnapshotResult) string {
	var b strings.Builder
	if snap.Title != "" {
		fmt.Fprintf(&b, "title: %s\n", snap.Title)
	}
	fmt.Fprintf(&b, "elements: %d", snap.Count)
	if snap.Truncated {
		fmt.Fprintf(&b, " (truncated at %d)", snapshotMaxElements)
	}
	b.WriteString("\n")
	for i, el := range snap.Elements {
		if i >= snapshotMaxTextLines {
			fmt.Fprintf(&b, "... (%d more)\n", len(snap.Elements)-snapshotMaxTextLines)
			break
		}
		flags := ""
		if !el.Visible {
			flags += " hidden"
		}
		if !el.Enabled {
			flags += " disabled"
		}
		if !el.InView {
			flags += " offscreen"
		}
		label := el.Name
		if label == "" {
			label = "-"
		}
		fmt.Fprintf(&b, "- %s %q %s [%d,%d %dx%d]%s\n",
			el.Role, label, el.Selector, int(el.Box.X), int(el.Box.Y), int(el.Box.Width), int(el.Box.Height), flags)
	}
	return strings.TrimRight(b.String(), "\n")
}

// marshalSnapshot encodes the structured inventory as indented JSON, the
// same shape the inspect action returns.
func marshalSnapshot(snap *SnapshotResult) (string, error) {
	encoded, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal snapshot result: %w", err)
	}
	return string(encoded), nil
}
