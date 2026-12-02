package mockup

import (
	"strings"
	"testing"
)

func TestUnknownIconsNote_EmptyWhenAllIconsExist(t *testing.T) {
	doc := `<svg class="i"><use href="#i-calendar"/></svg>`
	if got := UnknownIconsNote(doc); got != "" {
		t.Errorf("expected empty note, got %q", got)
	}
}

func TestUnknownIconsNote_NamesUnknownIconsSorted(t *testing.T) {
	doc := `<svg><use href="#i-leafy"/></svg><svg><use href="#i-shop"/></svg>`
	got := UnknownIconsNote(doc)
	if got == "" {
		t.Fatal("expected a note")
	}
	if !strings.Contains(got, `"shop"`) || !strings.Contains(got, `"leafy"`) {
		t.Errorf("note must name both unknown icons, got %q", got)
	}
	if strings.Index(got, `"leafy"`) > strings.Index(got, `"shop"`) {
		t.Errorf("icons must be sorted by name, got %q", got)
	}
	if strings.Contains(got, "closest:") == false {
		t.Errorf("note must suggest closest kit icons, got %q", got)
	}
}

func TestUnknownIconsNote_NoCloseMatch(t *testing.T) {
	doc := `<svg><use href="#i-zzzzqqqq"/></svg>`
	got := UnknownIconsNote(doc)
	if !strings.Contains(got, `"zzzzqqqq" (no close match)`) {
		t.Errorf("expected no-close-match wording, got %q", got)
	}
}
