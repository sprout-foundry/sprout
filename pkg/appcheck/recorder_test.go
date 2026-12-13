//go:build !js

package appcheck

import "testing"

// A page reached through a redirect answers with the document it landed on;
// a page nothing answered stays -1.
func TestRecorderStatusOfFollowsARedirect(t *testing.T) {
	r := newRecorder("http://localhost:1")
	r.mu.Lock()
	r.recordDocumentLocked("http://localhost:1/", 200)
	r.mu.Unlock()

	mark := r.mark()
	if got := r.statusOf("http://localhost:1/account", mark); got != -1 {
		t.Errorf("nothing answered: got %d, want -1", got)
	}
	r.mu.Lock()
	r.recordDocumentLocked("http://localhost:1/account/", 200)
	r.recordDocumentLocked("http://localhost:1/frame", 404)
	r.mu.Unlock()
	if got := r.statusOf("http://localhost:1/account", mark); got != 200 {
		t.Errorf("redirected: got %d, want 200", got)
	}
	if got := r.statusOf("http://localhost:1/frame", mark); got != 404 {
		t.Errorf("exact match: got %d, want 404", got)
	}
}
