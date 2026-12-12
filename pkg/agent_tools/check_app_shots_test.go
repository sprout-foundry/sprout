//go:build !js

package tools

import (
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/appcheck"
)

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
}

func shotsReport(t *testing.T) (*appcheck.Report, string) {
	dir := t.TempDir()
	shots := filepath.Join(dir, "app-check")
	if err := os.MkdirAll(shots, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, size := range map[string][2]int{
		"design.png": {1280, 3000}, "design-phone.png": {390, 5000},
		"page-0.png": {1280, 2400}, "page-0-phone.png": {390, 4000},
		"page-1.png": {1280, 600}, "page-1-phone.png": {390, 900},
		"sent-0.png": {1280, 900}, "sent-1.png": {1280, 900},
	} {
		writePNG(t, filepath.Join(shots, name), size[0], size[1])
	}
	return &appcheck.Report{
		Status: appcheck.StatusRan,
		Design: &appcheck.DesignShots{Desktop: "app-check/design.png", Phone: "app-check/design-phone.png"},
		Pages: []appcheck.Page{
			{Route: "/", Screenshot: "app-check/page-0.png", Phone: "app-check/page-0-phone.png"},
			{Route: "/about", Screenshot: "app-check/page-1.png", Phone: "app-check/page-1-phone.png"},
		},
		Forms: []appcheck.FormOutcome{
			{Route: "/", Form: "Enquiry", SubmitButton: true, Screenshot: "app-check/sent-0.png"},
			{Route: "/", Form: "Enquiry", SubmitButton: true, Screenshot: "app-check/sent-1.png"},
		},
	}, dir
}

// The design, the home page at both widths and each sent form are shown as
// the top of their page; the rest are listed by path.
func TestAttachCheckAppShots(t *testing.T) {
	report, dir := shotsReport(t)
	var result ToolResult
	attachCheckAppShots(report, dir, true, &result)

	if len(result.Images) != 4 {
		t.Fatalf("images = %d, want 4 (design, home, home on a phone, the sent form once)", len(result.Images))
	}
	for _, want := range []string{
		`Attached, the top of each: the design; page /; page / on a phone; "Enquiry" on / just after sending.`,
		"- page /about: " + filepath.Join(dir, "app-check", "page-1.png"),
		"- page /about on a phone: " + filepath.Join(dir, "app-check", "page-1-phone.png"),
		"- the design on a phone: " + filepath.Join(dir, "app-check", "design-phone.png"),
	} {
		if !strings.Contains(result.Output, want) {
			t.Errorf("output lacks %q:\n%s", want, result.Output)
		}
	}
	if strings.Contains(result.Output, "sent-1.png") {
		t.Error("a form used twice is shown once")
	}
}

// A model that takes no images gets every screenshot as a path.
func TestAttachCheckAppShotsWithoutImages(t *testing.T) {
	report, dir := shotsReport(t)
	var result ToolResult
	attachCheckAppShots(report, dir, false, &result)
	if len(result.Images) != 0 {
		t.Fatalf("images = %d, want none", len(result.Images))
	}
	if !strings.Contains(result.Output, "- the design: "+filepath.Join(dir, "app-check", "design.png")) {
		t.Errorf("output lacks the design's path:\n%s", result.Output)
	}
}

// The top of a long page is one screen of it at full size.
func TestScreenTop(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		w, h, wantH int
	}{{1280, 4000, 900}, {390, 4000, 844}, {1280, 500, 500}} {
		path := filepath.Join(dir, "shot.png")
		writePNG(t, path, c.w, c.h)
		data, err := screenTop(path)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := jpeg.DecodeConfig(strings.NewReader(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != c.w || cfg.Height != c.wantH {
			t.Errorf("%dx%d: top is %dx%d, want %dx%d", c.w, c.h, cfg.Width, cfg.Height, c.w, c.wantH)
		}
	}
}
