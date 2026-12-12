//go:build !js

package tools

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/appcheck"
)

// maxCheckAppImages bounds the screenshots one check attaches.
const maxCheckAppImages = 5

// checkAppShot is one screenshot the check took, with what it shows.
type checkAppShot struct {
	what string
	path string
}

// checkAppShots splits a report's screenshots into the ones worth showing
// the model straight away (the design, the home page at desktop and phone
// width, forms just after they were sent) and the rest. Paths are made
// absolute against the report's folder.
func checkAppShots(r *appcheck.Report, reportDir string) (show, rest []checkAppShot) {
	abs := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(reportDir, p)
	}
	add := func(list *[]checkAppShot, what, path string) {
		if path != "" {
			*list = append(*list, checkAppShot{what: what, path: abs(path)})
		}
	}
	if r.Design != nil {
		add(&show, "the design", r.Design.Desktop)
	}
	for i, p := range r.Pages {
		if i == 0 {
			add(&show, "page "+p.Route, p.Screenshot)
			add(&show, "page "+p.Route+" on a phone", p.Phone)
			continue
		}
		add(&rest, "page "+p.Route, p.Screenshot)
		add(&rest, "page "+p.Route+" on a phone", p.Phone)
	}
	if r.Design != nil {
		add(&rest, "the design on a phone", r.Design.Phone)
	}
	seen := map[string]bool{}
	for _, f := range r.Forms {
		key := f.Route + " " + f.Form
		if f.Screenshot == "" || seen[key] {
			continue
		}
		seen[key] = true
		list := &show
		if len(show) >= maxCheckAppImages {
			list = &rest
		}
		add(list, fmt.Sprintf("%q on %s just after sending", f.Form, f.Route), f.Screenshot)
	}
	return show, rest
}

// screenTop is the top of a screenshot, one screen high for its width, as
// a JPEG: what a visitor sees first, at full size, rather than a whole page
// shrunk to illegibility.
func screenTop(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	b := img.Bounds()
	height := b.Dx() * 900 / 1280
	if b.Dx() < 600 {
		height = b.Dx() * 844 / 390
	}
	if height > b.Dy() {
		height = b.Dy()
	}
	top := image.NewRGBA(image.Rect(0, 0, b.Dx(), height))
	draw.Draw(top, top.Bounds(), img, b.Min, draw.Src)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, top, &jpeg.Options{Quality: 80}); err != nil {
		return nil, fmt.Errorf("encode %s: %w", filepath.Base(path), err)
	}
	return out.Bytes(), nil
}

// attachCheckAppShots adds the screenshots to the result: the ones worth
// showing as images when the model takes them, and every path as text.
func attachCheckAppShots(r *appcheck.Report, reportDir string, seesImages bool, result *ToolResult) {
	show, rest := checkAppShots(r, reportDir)
	if len(show)+len(rest) == 0 {
		return
	}
	var b strings.Builder
	if seesImages {
		var shown []string
		for _, s := range show {
			data, err := screenTop(s.path)
			if err != nil {
				rest = append(rest, s)
				continue
			}
			result.Images = append(result.Images, ImageData{
				URI:      "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(data),
				MIMEType: "image/jpeg",
			})
			shown = append(shown, s.what)
		}
		if len(shown) > 0 {
			fmt.Fprintf(&b, "Attached, the top of each: %s. Look at them as a visitor would, each page beside the design, "+
				"and fix what looks wrong or unlike the design (a squeezed or tiny logo, spacing, colours, a layout that breaks on a phone, "+
				"a form still filled after its thank-you); then run the check again.\n", strings.Join(shown, "; "))
		}
	} else {
		rest = append(show, rest...)
	}
	if len(rest) > 0 {
		b.WriteString("Screenshots (read_file shows one whole):\n")
		for _, s := range rest {
			fmt.Fprintf(&b, "- %s: %s\n", s.what, s.path)
		}
	}
	result.Output += b.String()
}
