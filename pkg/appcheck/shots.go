//go:build !js

package appcheck

import (
	"path/filepath"
	"time"
)

// shots photographs the page as it is at desktop and at phone width, as
// <name>.png and <name>-phone.png, and returns their paths ("" for one that
// failed).
func (p *prober) shots(name string) (desktop, phone string) {
	path := filepath.Join(p.shotsDir, name+".png")
	if err := p.page.screenshot(path, true); err == nil {
		desktop = path
	}
	if p.page.setViewport(phoneViewport) != nil {
		return desktop, ""
	}
	time.Sleep(reflowDelay)
	path = filepath.Join(p.shotsDir, name+"-phone.png")
	if err := p.page.screenshot(path, true); err == nil {
		phone = path
	}
	_ = p.page.setViewport(desktopViewport)
	return desktop, phone
}

// designShots photographs the agreed design the way the app's pages are, so
// the two can be put side by side.
func designShots(page pageOps, html, shotsDir string) *DesignShots {
	if err := page.showDocument(html); err != nil {
		return nil
	}
	p := &prober{page: page, shotsDir: shotsDir}
	desktop, phone := p.shots("design")
	if desktop == "" {
		return nil
	}
	return &DesignShots{Desktop: desktop, Phone: phone}
}
