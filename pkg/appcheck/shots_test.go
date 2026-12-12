//go:build !js

package appcheck

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each page is photographed at desktop and phone width, each sent form just
// after its submit, and the design like the pages.
func TestProbeScreenshots(t *testing.T) {
	dir := t.TempDir()
	ops := newFixturePageOps(fixtureApp())
	run, err := runProbe(ops, "", dir, 30*time.Second)
	if err != nil {
		t.Fatalf("runProbe: %v", err)
	}
	if len(run.pages) == 0 {
		t.Fatal("no pages")
	}
	home := run.pages[0]
	if home.Screenshot != filepath.Join(dir, "page-0.png") || home.Phone != filepath.Join(dir, "page-0-phone.png") {
		t.Errorf("home shots = %q, %q", home.Screenshot, home.Phone)
	}
	if len(ops.viewports) < 2 || ops.viewports[0] != phoneViewport || ops.viewports[1] != desktopViewport {
		t.Errorf("viewports = %v, want phone then desktop again", ops.viewports)
	}
	sent := 0
	for _, f := range run.forms {
		if f.SubmitButton && strings.HasPrefix(filepath.Base(f.Screenshot), "sent-") {
			sent++
		}
	}
	if sent == 0 {
		t.Errorf("no form has a screenshot after its submit: %+v", run.forms)
	}

	design := designShots(ops, "<html><body>Design</body></html>", dir)
	if ops.shown != "<html><body>Design</body></html>" {
		t.Errorf("shown = %q", ops.shown)
	}
	if design == nil || design.Desktop != filepath.Join(dir, "design.png") || design.Phone != filepath.Join(dir, "design-phone.png") {
		t.Errorf("design = %+v", design)
	}
}
