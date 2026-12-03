// Pages combines one captured page per page into one mockup document: a
// <section data-screen="id"> per page, with navigation between captured pages
// as data-go links. The first page is the home page.
package capture

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/sprout-foundry/sprout/mockup"
)

// Page is one captured page: the serializer's HTML (Result.HTML) plus the
// page's URL and title.
type Page struct {
	URL   string
	Title string
	HTML  string
}

type pageDoc struct {
	page   Page
	root   *nethtml.Node
	body   *nethtml.Node
	head   *nethtml.Node
	styles []string
}

// Pages builds one mockup document from the captured pages: one
// <section data-screen> per page (the screen id comes from the page's path),
// the pages' <style> blocks combined in the head (a rule that appears in
// several pages is kept once), and the captured pages' own navigation turned
// into data-go links. The result is keyed (mockup.Keyed) and carries its
// content file (mockup.WithContent), the way the drawn mockup is stored.
// The first page is the home page.
func Pages(pages []Page) (string, error) {
	if len(pages) == 0 {
		return "", fmt.Errorf("no pages to capture")
	}

	docs := make([]*pageDoc, 0, len(pages))
	for _, p := range pages {
		root, err := nethtml.Parse(strings.NewReader(p.HTML))
		if err != nil {
			return "", fmt.Errorf("page %q: parse html: %w", p.URL, err)
		}
		body := firstElement(root, "body")
		if body == nil {
			return "", fmt.Errorf("page %q: no body", p.URL)
		}
		// A body that holds nothing at all is a page with no content; the
		// capture failed before there was anything to put on a screen.
		if len(childNodes(body)) == 0 {
			return "", fmt.Errorf("page %q: no body content", p.URL)
		}
		removeActive(body)
		head := firstElement(root, "head")
		doc := &pageDoc{page: p, root: root, body: body, head: head}
		if head != nil {
			for c := head.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == nethtml.ElementNode && c.Data == "style" {
					doc.styles = append(doc.styles, textOf(c))
				}
			}
		}
		docs = append(docs, doc)
	}

	// Screen ids: the page's path, lower-cased, made unique. The first page
	// is the home page ("/" -> "home").
	ids := make([]string, 0, len(docs))
	used := map[string]bool{}
	for _, d := range docs {
		id := screenID(d.page.URL)
		base := id
		for n := 2; used[id]; n++ {
			id = fmt.Sprintf("%s-%d", base, n)
		}
		used[id] = true
		ids = append(ids, id)
	}

	// A link whose target is another captured page gets data-go to that
	// screen and its href becomes "#"; other links stay as they are.
	pagesByTarget := map[string]string{}
	for i, d := range docs {
		if key := pageKey(d.page.URL); key != "" {
			pagesByTarget[key] = ids[i]
		}
	}
	for _, d := range docs {
		for _, a := range descendants(d.body, "a") {
			href := attr(a, "href")
			if href == "" {
				continue
			}
			target := resolveTarget(d.page.URL, href)
			if target == nil {
				continue
			}
			id, ok := pagesByTarget[targetKey(target)]
			if !ok {
				continue
			}
			setAttr(a, "data-go", id)
			setAttr(a, "href", "#")
		}
	}

	// The new document: the first page's <html> attributes and <title>, the
	// pages' styles combined in the head, and one section per page.
	first := docs[0]
	htmlEl := firstElement(first.root, "html")

	newRoot := &nethtml.Node{Type: nethtml.DocumentNode}
	newRoot.AppendChild(&nethtml.Node{Type: nethtml.DoctypeNode, Data: "html"})
	newHTML := &nethtml.Node{Type: nethtml.ElementNode, Data: "html"}
	if htmlEl != nil {
		newHTML.Attr = append([]nethtml.Attribute(nil), htmlEl.Attr...)
	}
	newRoot.AppendChild(newHTML)
	newHead := &nethtml.Node{Type: nethtml.ElementNode, Data: "head"}
	newHTML.AppendChild(newHead)
	newBody := &nethtml.Node{Type: nethtml.ElementNode, Data: "body"}
	newHTML.AppendChild(newBody)

	// The first page's title is kept: its own <title>, else the page's title.
	title := firstTitleText(first.head)
	if title == "" {
		title = strings.TrimSpace(first.page.Title)
	}
	if title != "" {
		t := &nethtml.Node{Type: nethtml.ElementNode, Data: "title"}
		t.AppendChild(&nethtml.Node{Type: nethtml.TextNode, Data: title})
		newHead.AppendChild(t)
	}

	// Of the first page's head only its plain meta tags carry over: styles
	// and title are rebuilt below, and nothing that runs or loads is kept.
	if first.head != nil {
		for c := first.head.FirstChild; c != nil; {
			next := c.NextSibling
			first.head.RemoveChild(c)
			if c.Type == nethtml.ElementNode && c.Data == "meta" && attr(c, "http-equiv") == "" {
				newHead.AppendChild(c)
			}
			c = next
		}
	}

	if css := combinedCSS(docs); strings.TrimSpace(css) != "" {
		style := &nethtml.Node{Type: nethtml.ElementNode, Data: "style"}
		style.AppendChild(&nethtml.Node{Type: nethtml.TextNode, Data: css})
		newHead.AppendChild(style)
	}

	// One section per page; the body's inline style moves onto its section.
	for i, d := range docs {
		section := &nethtml.Node{Type: nethtml.ElementNode, Data: "section"}
		setAttr(section, "data-screen", ids[i])
		if style := attr(d.body, "style"); strings.TrimSpace(style) != "" {
			setAttr(section, "style", style)
		}
		for c := d.body.FirstChild; c != nil; {
			next := c.NextSibling
			d.body.RemoveChild(c)
			section.AppendChild(c)
			c = next
		}
		newBody.AppendChild(section)
	}

	var doc strings.Builder
	if err := nethtml.Render(&doc, newRoot); err != nil {
		return "", fmt.Errorf("page %q: render document: %w", docs[0].page.URL, err)
	}

	// Key the texts so they can be edited, and embed the content file.
	keyed, content := mockup.Keyed(doc.String(), nil)
	out := mockup.WithContent(keyed, content)
	if len(out) > mockup.MaxBytes {
		return "", fmt.Errorf("the captured pages come to %d KB, over a design's %d KB: capture fewer pages or keep pictures as addresses", len(out)>>10, mockup.MaxBytes>>10)
	}
	return out, nil
}

// firstTitleText is the first page's <title> text.
func firstTitleText(head *nethtml.Node) string {
	if head == nil {
		return ""
	}
	for c := head.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == nethtml.ElementNode && c.Data == "title" {
			return strings.TrimSpace(textOf(c))
		}
	}
	return ""
}

// firstElement returns the first element of the given tag, depth-first.
func firstElement(n *nethtml.Node, tag string) *nethtml.Node {
	if n == nil {
		return nil
	}
	if n.Type == nethtml.ElementNode && n.Data == tag {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := firstElement(c, tag); f != nil {
			return f
		}
	}
	return nil
}

// descendants returns every element of the given tag under n, in document
// order.
func descendants(n *nethtml.Node, tag string) []*nethtml.Node {
	var out []*nethtml.Node
	var walk func(*nethtml.Node)
	walk = func(x *nethtml.Node) {
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == nethtml.ElementNode && c.Data == tag {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(n)
	return out
}

// textOf is the concatenated text of an element's whole subtree.
func textOf(n *nethtml.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*nethtml.Node)
	walk = func(x *nethtml.Node) {
		if x.Type == nethtml.TextNode {
			b.WriteString(x.Data)
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func attr(n *nethtml.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func setAttr(n *nethtml.Node, name, value string) {
	for i, a := range n.Attr {
		if a.Key == name {
			n.Attr[i].Val = value
			return
		}
	}
	n.Attr = append(n.Attr, nethtml.Attribute{Key: name, Val: value})
}

// screenID is the screen id for a page: the last path segment, lower-cased
// and split into hyphen-separated words. "/" (and an empty or unparseable
// path) gives "home".
func screenID(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "home"
	}
	p := strings.TrimSuffix(u.EscapedPath(), "/")
	seg := ""
	if i := strings.LastIndex(p, "/"); i >= 0 {
		seg = p[i+1:]
	} else if p != "" {
		seg = p
	}
	// Decode percent-escapes so a segment like "Pag%20e" becomes "pag e"
	// before it is hyphenated.
	if dec, err := url.QueryUnescape(seg); err == nil {
		seg = dec
	}
	seg = regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(seg), "-")
	seg = strings.Trim(seg, "-")
	if seg == "" {
		seg = "home"
	}
	return seg
}

// targetKey is a page's key: its host and path, ignoring query and fragment.
func targetKey(u *url.URL) string {
	if u == nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return ""
	}
	p := strings.TrimSuffix(u.EscapedPath(), "/")
	return host + "|" + p
}

// pageKey is a page's key for the pages-by-target map.
func pageKey(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return targetKey(u)
}

// resolveTarget resolves a link's href against the page's URL.
func resolveTarget(pageURL, href string) *url.URL {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	ref, err := url.Parse(href)
	if err != nil {
		return nil
	}
	return base.ResolveReference(ref)
}

var (
	commentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	wsRe      = regexp.MustCompile(`\s+`)
)

// combinedCSS concatenates every page's rules, one per distinct text, in the
// order the rules first appear.
func combinedCSS(docs []*pageDoc) string {
	seen := map[string]bool{}
	var out []string
	for _, d := range docs {
		for _, style := range d.styles {
			for _, rule := range splitRules(style) {
				norm := normalizeRule(rule)
				if norm == "" || seen[norm] {
					continue
				}
				seen[norm] = true
				out = append(out, norm)
			}
		}
	}
	return strings.Join(out, "\n")
}

// splitRules splits a <style> text into top-level rules.
func splitRules(text string) []string {
	text = commentRe.ReplaceAllString(text, "")
	var rules []string
	var cur strings.Builder
	depth := 0
	inQuote := ""
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inQuote != "" {
			cur.WriteByte(c)
			if c == inQuote[0] {
				inQuote = ""
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = string(c)
			cur.WriteByte(c)
			continue
		}
		if c == '{' {
			depth++
			cur.WriteByte(c)
			continue
		}
		if c == '}' {
			depth--
			cur.WriteByte(c)
			if depth == 0 {
				if strings.TrimSpace(cur.String()) != "" {
					rules = append(rules, cur.String())
				}
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if strings.TrimSpace(cur.String()) != "" {
		rules = append(rules, cur.String())
	}
	return rules
}

// normalizeRule trims a rule and collapses whitespace, so rules that differ
// only in formatting compare equal.
func normalizeRule(rule string) string {
	rule = strings.TrimSpace(rule)
	rule = wsRe.ReplaceAllString(rule, " ")
	return rule
}

// childNodes is body's own children (not the whole subtree).
func childNodes(n *nethtml.Node) []*nethtml.Node {
	var out []*nethtml.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		out = append(out, c)
	}
	return out
}

// activeElements run or load something when the page is shown; a captured
// page is the site's own markup, so none of it is trusted.
var activeElements = map[string]bool{
	"script": true, "iframe": true, "frame": true, "frameset": true, "object": true,
	"embed": true, "applet": true, "base": true, "link": true, "meta": true, "portal": true,
}

// urlAttributes hold an address that a javascript: URL could hide in.
var urlAttributes = map[string]bool{
	"href": true, "src": true, "action": true, "formaction": true, "xlink:href": true,
	"poster": true, "background": true, "data": true, "srcdoc": true,
}

// removeActive strips what would run in a captured page: active elements,
// event handlers and script addresses.
func removeActive(n *nethtml.Node) {
	for c := n.FirstChild; c != nil; {
		next := c.NextSibling
		if c.Type == nethtml.ElementNode && activeElements[strings.ToLower(c.Data)] {
			n.RemoveChild(c)
		} else {
			if c.Type == nethtml.ElementNode {
				kept := c.Attr[:0]
				for _, a := range c.Attr {
					key := strings.ToLower(a.Key)
					if strings.HasPrefix(key, "on") || key == "srcdoc" || (urlAttributes[key] && scriptURL(a.Val)) {
						continue
					}
					kept = append(kept, a)
				}
				c.Attr = kept
			}
			removeActive(c)
		}
		c = next
	}
}

// scriptURL reports an address that runs script rather than loads a page.
func scriptURL(v string) bool {
	v = strings.ToLower(strings.Map(func(r rune) rune {
		if r <= ' ' {
			return -1
		}
		return r
	}, v))
	return strings.HasPrefix(v, "javascript:") || strings.HasPrefix(v, "vbscript:") || strings.HasPrefix(v, "data:text/html")
}
