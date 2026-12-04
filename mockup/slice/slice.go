// Package slice is the page slicer: a rendered page is split into the
// landmarks and top-level blocks it is made of (header, nav, each
// top-level section of main or of the body, footer), and a block holding
// repeated children is split into the container and its item. Every
// component holds the CSS rules that apply to it, and the values that
// differ between its uses become its inputs. The package embeds the
// page-side slicer script — the caller runs it in its own page, the way
// mockup/capture's serializer is run — and Recompose rebuilds one HTML
// document from the result: the base CSS, then every component's CSS once,
// then the uses in order. The package itself imports no browser library.
//
// Placeholder convention (see slice.js for the page-side half): a
// component's HTML holds the FIRST use's values, and every value that
// differs between the uses is marked so Recompose can find it again:
//   - a text that differs — data-c="cN" on the element, holding the text
//     or the button label; Recompose replaces the element's own text with
//     the use's value (a button's value replaces its label);
//   - an image whose src differs — data-cs="cN" on the <img>;
//   - a link whose href differs — data-ch="cN" on the <a>;
//   - a repeated group — a hole: the comment <!-- items:<name> --> where
//     the repeated children sat.
package slice

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"

	nethtml "golang.org/x/net/html"
)

//go:embed slice.js
var sliceJS string

// Options carries the slicer's inputs.
type Options struct {
	// Selector limits the slice to one element; empty slices document.body.
	Selector string
}

// Input is one value that differs between a component's uses.
type Input struct {
	Key  string `json:"key"`
	Kind string `json:"kind"` // text | label | src | href
}

// Component is one piece of the page: its markup, its CSS and the inputs
// that differ between its uses.
type Component struct {
	Name   string  `json:"name"`
	HTML   string  `json:"html"`
	CSS    string  `json:"css"`
	Inputs []Input `json:"inputs,omitempty"`
}

// Use is one use of a component. Values holds the use's input values by
// key; Items holds one use per repeated child of a container component.
type Use struct {
	Component string            `json:"component"`
	Values    map[string]string `json:"values,omitempty"`
	Items     []Use             `json:"items,omitempty"`
}

// Result is what the page-side slicer returns.
type Result struct {
	Title      string      `json:"title"`
	BaseCSS    string      `json:"baseCss"`
	Components []Component `json:"components"`
	Uses       []Use       `json:"uses"`
	// Order names the use indices to emit; empty emits every use in order.
	Order []int `json:"order,omitempty"`
}

// Script returns the page-side slicer with the options injected. The
// result contains no __OPTS__ placeholder.
func Script(opts Options) (string, error) {
	optsJSON, err := json.Marshal(map[string]any{
		"selector": opts.Selector,
	})
	if err != nil {
		return "", fmt.Errorf("marshal slicer options: %w", err)
	}
	script := strings.Replace(sliceJS, "__OPTS__", string(optsJSON), 1)
	if strings.Contains(script, "__OPTS__") {
		return "", fmt.Errorf("slicer embed lost __OPTS__ placeholder")
	}
	return script, nil
}

// Parse unwraps the raw value the page returns (a JSON object, or a JSON
// string holding one) and reports errors.
func Parse(raw string) (*Result, error) {
	var parsed Result
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		var inner string
		if err2 := json.Unmarshal([]byte(raw), &inner); err2 != nil {
			return nil, fmt.Errorf("parse slicer result: %w (raw: %.200s)", err, raw)
		}
		if err3 := json.Unmarshal([]byte(inner), &parsed); err3 != nil {
			return nil, fmt.Errorf("parse slicer result: %w (raw: %.200s)", err3, raw)
		}
	}
	if errMsg := errorMessage(raw); errMsg != "" {
		return nil, fmt.Errorf("%s", errMsg)
	}
	if len(parsed.Components) == 0 || len(parsed.Uses) == 0 {
		return nil, fmt.Errorf("slicer returned no components or uses")
	}
	return &parsed, nil
}

func errorMessage(raw string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		var inner string
		if err2 := json.Unmarshal([]byte(raw), &inner); err2 != nil {
			return ""
		}
		if err3 := json.Unmarshal([]byte(inner), &m); err3 != nil {
			return ""
		}
	}
	if v, ok := m["error"]; ok && v != nil {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// placeholderHole marks the spot where a container's item uses go.
var placeholderHole = regexp.MustCompile(`<!-- items:[a-z0-9-]+ -->`)

// Recompose rebuilds one HTML document from a slicer result: the base CSS,
// then every component's CSS once, then the uses in order (the result's
// Order, or every use in slice order), each use being its component's
// html with that use's input values filled in.
func Recompose(r *Result) (string, error) {
	if r == nil {
		return "", fmt.Errorf("no result to recompose")
	}
	if len(r.Components) == 0 {
		return "", fmt.Errorf("result has no components")
	}
	if len(r.Uses) == 0 {
		return "", fmt.Errorf("result has no uses")
	}
	byName := make(map[string]*Component, len(r.Components))
	for i := range r.Components {
		c := &r.Components[i]
		if c.Name == "" {
			return "", fmt.Errorf("component at index %d has no name", i)
		}
		if _, dup := byName[c.Name]; dup {
			return "", fmt.Errorf("duplicate component name %q", c.Name)
		}
		byName[c.Name] = c
	}
	order, err := orderedUses(r)
	if err != nil {
		return "", err
	}
	if err := validateUses(r, byName); err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n")
	if strings.TrimSpace(r.Title) != "" {
		b.WriteString("<title>" + html.EscapeString(r.Title) + "</title>\n")
	}
	if strings.TrimSpace(r.BaseCSS) != "" {
		b.WriteString("<style>\n" + strings.TrimSuffix(r.BaseCSS, "\n") + "\n</style>\n")
	}
	for _, c := range r.Components {
		if strings.TrimSpace(c.CSS) == "" {
			continue
		}
		b.WriteString("<style>\n" + strings.TrimSuffix(c.CSS, "\n") + "\n</style>\n")
	}
	b.WriteString("</head>\n<body>\n")
	for _, idx := range order {
		htmlText, err := renderUse(byName, r.Uses[idx])
		if err != nil {
			return "", fmt.Errorf("use %d (%s): %w", idx, r.Uses[idx].Component, err)
		}
		b.WriteString(htmlText)
		b.WriteByte('\n')
	}
	b.WriteString("</body>\n</html>\n")
	return b.String(), nil
}

// orderedUses names the uses to emit: the result's Order if it names any,
// else every use in order.
func orderedUses(r *Result) ([]int, error) {
	if len(r.Order) == 0 {
		idx := make([]int, 0, len(r.Uses))
		for i := range r.Uses {
			idx = append(idx, i)
		}
		return idx, nil
	}
	idx := make([]int, 0, len(r.Order))
	for _, i := range r.Order {
		if i < 0 || i >= len(r.Uses) {
			return nil, fmt.Errorf("order index %d out of range (%d uses)", i, len(r.Uses))
		}
		for _, prev := range idx {
			if prev == i {
				return nil, fmt.Errorf("order lists use %d twice", i)
			}
		}
		idx = append(idx, i)
	}
	return idx, nil
}

// validateUses checks every use against its component.
func validateUses(r *Result, byName map[string]*Component) error {
	for i, use := range r.Uses {
		if err := validateUse(byName, use, fmt.Sprintf("use %d (%s)", i, use.Component)); err != nil {
			return err
		}
	}
	return nil
}

func validateUse(byName map[string]*Component, use Use, label string) error {
	comp, ok := byName[use.Component]
	if !ok {
		return fmt.Errorf("%s: unknown component %q", label, use.Component)
	}
	inputKeys := map[string]bool{}
	for _, in := range comp.Inputs {
		inputKeys[in.Key] = true
	}
	for key := range use.Values {
		if !inputKeys[key] {
			return fmt.Errorf("%s: unknown input key %q", label, key)
		}
	}
	for i, item := range use.Items {
		if err := validateUse(byName, item, fmt.Sprintf("%s item %d (%s)", label, i, item.Component)); err != nil {
			return err
		}
	}
	return nil
}

// renderUse renders one use: its component's html with that use's values
// filled in, and, for a container, the hole replaced by its item uses.
func renderUse(byName map[string]*Component, use Use) (string, error) {
	comp, ok := byName[use.Component]
	if !ok {
		return "", fmt.Errorf("unknown component %q", use.Component)
	}
	htmlText := comp.HTML
	if hole := placeholderHole.FindString(htmlText); hole != "" {
		itemsHTML, err := renderItems(byName, use)
		if err != nil {
			return "", err
		}
		htmlText = placeholderHole.ReplaceAllString(htmlText, itemsHTML)
	}
	return fillInputs(htmlText, comp.Inputs, use.Values)
}

func renderItems(byName map[string]*Component, use Use) (string, error) {
	var b strings.Builder
	for _, item := range use.Items {
		htmlText, err := renderUse(byName, item)
		if err != nil {
			return "", err
		}
		b.WriteString(htmlText)
	}
	return b.String(), nil
}

// fillInputs replaces the marks the slicer put in the html with the use's
// values. Marks that are not in the use's Values are left as the
// component's first use.
func fillInputs(htmlText string, inputs []Input, values map[string]string) (string, error) {
	root, err := nethtml.Parse(strings.NewReader(htmlText))
	if err != nil {
		return "", fmt.Errorf("parse component html: %w", err)
	}
	var body *nethtml.Node
	var find func(n *nethtml.Node)
	find = func(n *nethtml.Node) {
		if body != nil {
			return
		}
		if n.Type == nethtml.ElementNode && n.Data == "body" {
			body = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	var walk func(n *nethtml.Node)
	walk = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			fillInput(n, values)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if body == nil {
		return "", fmt.Errorf("component html has no body")
	}
	var b strings.Builder
	for c := body.FirstChild; c != nil; c = c.NextSibling {
		if err := nethtml.Render(&b, c); err != nil {
			return "", fmt.Errorf("render use html: %w", err)
		}
	}
	return b.String(), nil
}

func fillInput(n *nethtml.Node, values map[string]string) {
	if values == nil {
		return
	}
	if key := attrOf(n, "data-c"); key != "" {
		if v, ok := values[key]; ok {
			if n.Data == "button" || n.Data == "input" {
				setAttrValue(n, "value", v)
			} else {
				replaceOwnText(n, v)
			}
		}
	}
	if key := attrOf(n, "data-cs"); key != "" {
		if v, ok := values[key]; ok {
			setAttrValue(n, "src", v)
			// A missing src means the image is not present.
			if v == "" {
				n.Attr = removeAttr(n.Attr, "src")
			}
		}
	}
	if key := attrOf(n, "data-ch"); key != "" {
		if v, ok := values[key]; ok {
			if v == "" {
				n.Attr = removeAttr(n.Attr, "href")
			} else {
				setAttrValue(n, "href", v)
			}
		}
	}
}

func attrOf(n *nethtml.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func setAttrValue(n *nethtml.Node, name, value string) {
	for i, a := range n.Attr {
		if a.Key == name {
			n.Attr[i].Val = value
			return
		}
	}
	n.Attr = append(n.Attr, nethtml.Attribute{Key: name, Val: value})
}

func removeAttr(attrs []nethtml.Attribute, name string) []nethtml.Attribute {
	var out []nethtml.Attribute
	for _, a := range attrs {
		if a.Key != name {
			out = append(out, a)
		}
	}
	return out
}

// replaceOwnText replaces an element's own text with the use's value,
// keeping the element's own markup. A differing text is never nested
// inside another element in a way that would break the html.
func replaceOwnText(n *nethtml.Node, text string) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		n.RemoveChild(c)
		c = next
	}
	n.AppendChild(&nethtml.Node{Type: nethtml.TextNode, Data: text})
}
