//go:build !js

// new_tab_urls.go holds the pure target-list filter for popup-window
// detection. Kept untagged apart from the rod imports so the rule stays
// testable next to the rod code that feeds it.
package webcontent

import (
	"strings"

	"github.com/go-rod/rod/lib/proto"
)

// newTabURLsFromTargetInfos returns the URLs of popup windows opened by the
// page with the given target ID (the main page). Popups — a link with
// target="_blank" or a window.open() call — carry the opener's target ID in
// their OpenerID, so the opener is matched without attaching to each popup.
// Blank and duplicate URLs are dropped; the first appearance wins.
func newTabURLsFromTargetInfos(targets []*proto.TargetTargetInfo, mainTargetID proto.TargetTargetID) []string {
	seen := map[string]bool{}
	var urls []string
	for _, t := range targets {
		if t == nil {
			continue
		}
		if t.Type != proto.TargetTargetInfoTypePage {
			continue
		}
		if t.OpenerID != mainTargetID {
			continue
		}
		u := strings.TrimSpace(t.URL)
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		urls = append(urls, u)
	}
	return urls
}
