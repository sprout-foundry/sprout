// Package mockup draws and changes mockups: one self-contained HTML document
// of screens, drawn by a model against the design kit (package kit). Sprout's
// draw_mockup tool and the platform's server-side Sprout both draw with it,
// so a mockup looks and changes the same wherever it is made.
package mockup

// The mockup document: one self-contained HTML file, design/mockup.html, with
// a <section data-screen="id"> per screen. A change is made by edits rather
// than by writing the document again (seconds rather than a minute): the
// model replies with find-and-replace edits on the current document, which
// are applied here. Each edit must find its text exactly once; the model
// often shifts indentation, so a find that does not match as written is
// matched again line by line with the indentation ignored. Edits that cannot
// be applied, or that leave no document, fall back to writing it whole.

import (
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/sprout-foundry/sprout/mockup/kit"
)

//go:embed prompts/mockup-charter.md
var charterFile string

//go:embed prompts/mockup-edit.md
var editFile string

// MaxBytes bounds a mockup document.
const MaxBytes = 400 << 10

var (
	editRe   = regexp.MustCompile(`(?s)<<<FIND\n(.*?)\n===\n(.*?)\n?>>>`)
	removeRe = regexp.MustCompile(`<<<REMOVE SCREEN ([A-Za-z0-9_-]+)\s*>>>`)
	screenRe = regexp.MustCompile(`data-screen\s*=\s*["']([^"']+)["']`)
)

// charter and editCharter are the prompts without their version line,
// followed by the design kit's catalogue: for a new design, only what it is
// offered, so the model names a palette, kit and composition from that.
func charter(offer kit.Offer) string { return withKitCatalog(charterFile, offer) }
func editCharter() string            { return withKitCatalog(editFile, kit.Offer{}) }

func withKitCatalog(text string, offer kit.Offer) string {
	cat := kit.CatalogOf(offer)
	if offer.Palettes != nil {
		cat += "\n\n## Palette shortlist\n\nPick the palette from the shortlist above — do not name a palette that is not in it. " +
			"A color the person named in their words always wins.\n"
	}
	if len(offer.Looks) > 0 {
		text = withOfferedComposition(text)
		text = withOfferedKits(text, offer.Looks)
		cat += "\n## On offer for this design\n\nThis design picks its kit, first-screen composition, heading font and surface from the ones listed above — " +
			"do not name others. Of those, pick what suits this idea best.\n"
	} else {
		text = strings.Replace(text, staticKitsByKind, "Each kit in the catalogue says what kinds of idea it suits.", 1)
	}
	if offer.Unfit["app"] {
		text = strings.Replace(text, appCompositionClause, "", 1)
	}
	return stripCharterVersion(text) + "\n\n## The kit's catalogue\n\n" + cat
}

const appCompositionClause = "`app` when the idea is\n  something people use rather than read about (a tracker, a family or team\n  tool, a booking, lending or inbox app, a dashboard), so it opens as the\n  app itself, "

// withOfferedComposition rewrites the charter's composition/font guidance
// for a draw offered whole looks: the composition and font are the ones
// the look names, not "any of the kit's".

func withOfferedComposition(text string) string {
	old := "The composition is one of the kit's: `content` when the offer\n  itself is the draw (a menu, a timetable, prices), " + appCompositionClause + "`product` for a website that sells software to people who do\n  not use it yet, otherwise whichever of the kit's makes this idea's first screen\n  striking. The font is one of the kit's or any other that fits."
	with := "The composition and font are the ones the look on offer names for this kit — do not name another composition or font."
	return strings.Replace(text, old, with, 1)
}

// withOfferedKits rewrites the charter's "Kits by kind of idea" list so
// that, when looks are offered, it names only the offered kits, each by
// what it is for — a list of kits the offer forbids would contradict the
// catalogue.
func withOfferedKits(text string, looks []kit.LookOption) string {
	var b strings.Builder
	b.WriteString("Kits by kind of idea, as a start:")
	for i, l := range looks {
		if i > 0 {
			b.WriteString("; ")
		} else {
			b.WriteString(" ")
		}
		b.WriteString(l.Kit + " (" + kit.KitKinds(l.Kit) + ")")
	}
	b.WriteString(".")
	return strings.Replace(text, staticKitsByKind, b.String(), 1)
}

// staticKitsByKind is the charter's own "Kits by kind of idea" list, which
// names only some kits: a draw replaces it with the kits it may use.
const staticKitsByKind = "Kits by kind of idea, as a\n  start: parties, kids and family apps `playful`; bars, gigs and late\n  nights `night`; gyms, coaches and clubs `sport`; salons, fine dining and\n  bespoke services `luxe`; wellness, gardens and therapists `organic`;\n  tutors, lessons and courses `academic`; record shops, barbers and diners\n  `retro`; bakeries, cafés and makers `craft` or `editorial`; trades and\n  local services `bold`, `clean` or `soft`; apps and tools `clean` or\n  `studio`."

func stripCharterVersion(text string) string {
	if i := strings.Index(text, "\n"); i >= 0 && strings.HasPrefix(text, "charter-version:") {
		text = text[i+1:]
	}
	return strings.TrimSpace(text)
}

// ApplyEdits applies the model's edits to doc in order, then removes the
// screens it names (<<<REMOVE SCREEN id>>>).
func ApplyEdits(doc, reply string) (string, error) {
	edits := editRe.FindAllStringSubmatch(reply, -1)
	removes := removeRe.FindAllStringSubmatch(reply, -1)
	if len(edits) == 0 && len(removes) == 0 {
		return "", errors.New("no edits")
	}
	for _, e := range edits {
		find, replace := e[1], e[2]
		if find == "" {
			return "", errors.New("an edit has nothing to find")
		}
		if strings.Count(doc, find) == 1 {
			doc = strings.Replace(doc, find, replace, 1)
			continue
		}
		start, end, ok := findIgnoringIndent(doc, find)
		if !ok {
			return "", fmt.Errorf("edit does not match once: %.60q", find)
		}
		doc = doc[:start] + replace + doc[end:]
	}
	for _, r := range removes {
		var err error
		if doc, err = removeScreen(doc, r[1]); err != nil {
			return "", err
		}
	}
	return doc, nil
}

// removeScreen cuts the screen id's section out of doc, by its tags; the
// only screen is never removed.
func removeScreen(doc, id string) (string, error) {
	if len(screenRe.FindAllString(doc, -1)) < 2 {
		return "", errors.New("the only screen cannot be removed")
	}
	open := regexp.MustCompile(`<section\b[^>]*\bdata-screen\s*=\s*["']` + regexp.QuoteMeta(id) + `["'][^>]*>`)
	loc := open.FindStringIndex(doc)
	if loc == nil {
		return "", fmt.Errorf("there is no screen %q to remove", id)
	}
	tags := regexp.MustCompile(`(?i)<section\b|</section\s*>`)
	depth := 0
	for _, m := range tags.FindAllStringIndex(doc[loc[0]:], -1) {
		start, end := loc[0]+m[0], loc[0]+m[1]
		if strings.HasPrefix(doc[start:], "</") {
			depth--
			if depth == 0 {
				return doc[:loc[0]] + doc[end:], nil
			}
			continue
		}
		depth++
	}
	return "", fmt.Errorf("the screen %q has no end", id)
}

// findIgnoringIndent finds find in doc line by line, ignoring the spaces and
// tabs around each line, and reports where when it occurs exactly once.
func findIgnoringIndent(doc, find string) (int, int, bool) {
	lines := strings.Split(strings.Trim(find, "\n"), "\n")
	for i, l := range lines {
		lines[i] = regexp.QuoteMeta(strings.TrimSpace(l))
	}
	re, err := regexp.Compile(`[ \t]*` + strings.Join(lines, `[ \t]*\r?\n[ \t]*`) + `[ \t]*`)
	if err != nil {
		return 0, 0, false
	}
	found := re.FindAllStringIndex(doc, 2)
	if len(found) != 1 {
		return 0, 0, false
	}
	return found[0][0], found[0][1], true
}

// Clean trims what a model may put around the document (code
// fences, a sentence before or after) and reports whether a document is
// left: it must start at <!doctype or <html, carry a <body, and fit the size
// bound.
func Clean(raw string) (string, bool) {
	text := strings.TrimSpace(raw)
	lower := strings.ToLower(text)
	start := strings.Index(lower, "<!doctype")
	if start < 0 {
		start = strings.Index(lower, "<html")
	}
	if start < 0 {
		return "", false
	}
	text = text[start:]
	lower = lower[start:]
	if end := strings.LastIndex(lower, "</html>"); end >= 0 {
		text = text[:end+len("</html>")]
	}
	if len(text) > MaxBytes || !strings.Contains(strings.ToLower(text), "<body") {
		return "", false
	}
	return text, true
}

// ScreenIDs lists the document's data-screen ids in order, once each.
func ScreenIDs(doc string) []string {
	seen := map[string]bool{}
	ids := []string{}
	for _, m := range screenRe.FindAllStringSubmatch(doc, -1) {
		id := strings.TrimSpace(m[1])
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// ChangeNote is the change as the model reads it: pinned to a part
// when one is named ("On the button “Order a cake” on the home screen: make
// it bigger").
func ChangeNote(change, part string) string {
	change = strings.TrimSpace(change)
	part = strings.TrimSpace(part)
	if part == "" {
		return change
	}
	return "On " + part + ": " + change
}

// now is the clock the requests read today's date from.
var now = time.Now

// todayLine tells the model the date, so a date it makes up for an event or
// an opening is not already past.
func todayLine(t time.Time) string {
	return "Today is " + t.Format("Monday, 2 January 2006") + ". A date you make up is after today.\n\n"
}

// localeLine asks for the page in the locale's currency, date format,
// spelling and places; empty for no locale.
func localeLine(locale string) string {
	if !localeRe.MatchString(locale) {
		return ""
	}
	return "\n\nWrite for people in the " + locale + " locale: its currency, date and number formats, spelling, and places there, unless the plan says otherwise."
}

var localeRe = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)

// wholeRequest is the request for a whole document: the plan (when
// there is one) and, for a change, the current mockup and the change.
func wholeRequest(planJSON []byte, current, note string) string {
	var b strings.Builder
	b.WriteString(todayLine(now()))
	if len(planJSON) > 0 {
		b.WriteString("The agreed plan:\n")
		b.Write(planJSON)
		b.WriteString("\n")
	}
	switch {
	case current != "" && note != "":
		b.WriteString("\nThe current mockup:\n")
		b.WriteString(current)
		b.WriteString("\n\nThe change they asked for: ")
		b.WriteString(note)
		b.WriteString("\n\nWrite the whole updated document.")
	case note != "":
		b.WriteString("\nThey also asked: ")
		b.WriteString(note)
		b.WriteString("\n\nWrite the mockup.")
	default:
		b.WriteString("\nWrite the mockup.")
	}
	return b.String()
}

// lookRequest tells the model the mockup is of an existing product, drawn
// in its own look; "" for a new idea.
func lookRequest(look *kit.Look, notes string, editing, brand bool) string {
	if look == nil {
		return ""
	}
	if brand {
		return brandLookRequest(notes, editing)
	}
	var b strings.Builder
	b.WriteString("\n\nThis is a screen of an existing product, and it must look like that product, not like a new site. ")
	if editing {
		b.WriteString("Keep data-palette=\"" + kit.LookPalette + "\" on <html>: it is the product's own colors, type and corners.")
	} else {
		b.WriteString("On <html> use data-palette=\"" + kit.LookPalette + "\": it is the product's own colors, type and corners. " +
			"Choose the kit whose layout is closest to the product (clean for most apps and dashboards), and build the screen as the product's interface " +
			"(its navigation, panels, lists and forms), not as a marketing page.")
	}
	b.WriteString(" Name no data-font and no modifiers: the product's own type and spacing apply. The kit guide by kind of idea, " +
		"any direction you are given and the preference for content as the picture are for new ideas, not this: lay the screen out " +
		"the way the product's existing screens are, with their kinds of section.")
	if notes != "" {
		b.WriteString(" How the product is laid out and styled: ")
		b.WriteString(notes)
	}
	return b.String()
}

// brandLookRequest is lookRequest for a business's brand: the page is
// designed for the idea, in the brand's colours, type and corners.
func brandLookRequest(notes string, editing bool) string {
	var b strings.Builder
	if editing {
		b.WriteString("\n\nKeep data-palette=\"" + kit.LookPalette + "\" on <html>: it is the business's brand.")
	} else {
		b.WriteString("\n\nDraw this in the business's brand. On <html> use data-palette=\"" + kit.LookPalette + "\": it is the brand's " +
			"colors, type and corners. Choose the kit, first-screen composition and layout that suit the idea, as for any new idea. " +
			"Name no data-font: the brand's own type applies.")
	}
	if notes != "" {
		b.WriteString(" About the brand: ")
		b.WriteString(notes)
	}
	return b.String()
}

// editRequest is the request for edits to the current mockup.
func editRequest(current, note string) string {
	return todayLine(now()) + "The current mockup:\n" + current + "\n\nThe change they asked for: " + note
}
