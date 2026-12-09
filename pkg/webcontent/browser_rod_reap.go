//go:build !js

// browser_rod_reap.go reclaims persistent browse sessions that outlived their
// flow. A session otherwise dies only when the model passes close_session, so
// a model that forgets leaks a whole Chromium process per session.

package webcontent

import (
	"sort"
	"time"
)

const (
	// browserSessionTTL is how long a persistent session may sit unused before
	// the next sweep closes it. Persistent sessions exist to carry state across
	// the steps of one QA/debug flow, not to live for the process lifetime.
	browserSessionTTL = 10 * time.Minute

	// maxBrowserSessions caps concurrently open persistent sessions. A sweep
	// closes the least-recently-used sessions beyond the cap.
	maxBrowserSessions = 10
)

// reapSessions closes sessions idle for longer than browserSessionTTL and then
// evicts the least-recently-used sessions beyond maxBrowserSessions. It is
// called synchronously before a Run acquires a session: the map is tiny, so a
// sweep per call is cheaper than a background goroutine to own.
//
// A session currently serving a Run holds its mu, so it is skipped rather
// than closed underneath the caller; the next sweep picks it up. Closing goes
// through closeSessionByID so eviction and an explicit close_session share one
// teardown path.
func (r *rodRenderer) reapSessions(now time.Time) {
	r.mu.Lock()
	if len(r.sessions) == 0 {
		r.mu.Unlock()
		return
	}
	type candidate struct {
		id       string
		lastUsed time.Time
	}
	var (
		stale []string
		idle  []candidate
	)
	for id, session := range r.sessions {
		lastUsed := session.lastUsed
		if session.mu.TryLock() {
			session.mu.Unlock()
		} else {
			// Busy: in use by a Run, so it is neither idle nor a fair LRU
			// victim. Its lastUsed will be refreshed when the Run finishes.
			continue
		}
		if now.Sub(lastUsed) > browserSessionTTL {
			stale = append(stale, id)
			continue
		}
		idle = append(idle, candidate{id: id, lastUsed: lastUsed})
	}
	r.mu.Unlock()

	for _, id := range stale {
		_ = r.closeSessionByID(id)
	}

	remaining := len(idle)
	if remaining <= maxBrowserSessions {
		return
	}
	sort.Slice(idle, func(i, j int) bool {
		if idle[i].lastUsed.Equal(idle[j].lastUsed) {
			return idle[i].id < idle[j].id
		}
		return idle[i].lastUsed.Before(idle[j].lastUsed)
	})
	for _, victim := range idle[:remaining-maxBrowserSessions] {
		_ = r.closeSessionByID(victim.id)
	}
}
