//go:build !js

package appcheck

import (
	"context"
	"errors"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

// The probe photographs a real page at desktop and phone width, a sent form
// in the viewport, and the design. Skipped when no browser can run here.
func TestProbeScreenshotsInABrowser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		_, _ = w.Write([]byte(`<html><body><h1>Home</h1><form onsubmit="event.preventDefault();fetch('/api/x',{method:'POST'}).then(()=>{this.replaceWith('Thanks')})">` +
			`<label>Name <input name="name" required></label><button>Send</button></form><div style="height:3000px"></div></body></html>`))
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	dir := t.TempDir()
	run, err := probe(ctx, probeConfig{Browser: NewWebcontentBrowser(), BaseURL: srv.URL, ShotsDir: dir, Budget: 20 * time.Second,
		Design: `<html><body><h1>Design</h1><div style="height:2000px"></div></body></html>`})
	if err != nil {
		if errors.Is(err, webcontent.ErrBrowserUnavailable) || BrowserUnavailable(err) {
			t.Skipf("no browser available: %v", err)
		}
		t.Fatalf("probe: %v", err)
	}
	width := func(path string) (int, int) {
		t.Helper()
		f, err := os.Open(path) //nolint:gosec // G304: temp dir path from the probe
		if err != nil {
			t.Fatalf("open %s: %v", path, err)
		}
		defer f.Close()
		cfg, err := png.DecodeConfig(f)
		if err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return cfg.Width, cfg.Height
	}
	// A full-page capture can lose a classic scrollbar's width on Linux.
	fits := func(got, want int) bool { return got <= want && got >= want-20 }
	if len(run.pages) == 0 {
		t.Fatal("no pages")
	}
	if w, h := width(run.pages[0].Screenshot); !fits(w, desktopViewport.width) || h < 3000 {
		t.Errorf("home is %dx%d, want the whole page at %d wide", w, h, desktopViewport.width)
	}
	if w, _ := width(run.pages[0].Phone); !fits(w, phoneViewport.width) {
		t.Errorf("home on a phone is %d wide, want %d", w, phoneViewport.width)
	}
	sent := ""
	for _, f := range run.forms {
		if f.Screenshot != "" {
			sent = f.Screenshot
		}
	}
	if sent == "" {
		t.Fatalf("no form screenshot: %+v", run.forms)
	}
	if w, h := width(sent); w != desktopViewport.width || h != desktopViewport.height {
		t.Errorf("sent form shot is %dx%d, want the viewport", w, h)
	}
	if run.design == nil || filepath.Base(run.design.Desktop) != "design.png" {
		t.Fatalf("design = %+v", run.design)
	}
	if w, h := width(run.design.Phone); !fits(w, phoneViewport.width) || h < 2000 {
		t.Errorf("design on a phone is %dx%d", w, h)
	}
}
