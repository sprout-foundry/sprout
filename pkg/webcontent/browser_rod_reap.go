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
// The whole sweep holds r.mu: every mutation of r.sessions — the reaper's
// deletes below and acquireSession's insertions/finds — runs under it, so a
// deleted session is unreachable no matter when the sweep finishes. A busy
// session (one a Run is serving) is skipped rather than closed underneath
// the caller; the next sweep picks it up. lastUsed is only read while holding
// the session mutex, since a concurrent Run refreshes it inside that critical
// section.
func (r *rodRenderer) reapSessions(now time.Time) {
	r.mu.Lock()
	if len(r.sessions) == 0 {
		r.mu.Unlock()
		return
	}
	type candidate struct {
		session  *browserSession
		lastUsed time.Time
	}
	var victims []*browserSession
	var idle []candidate
	for _, session := range r.sessions {
		if !session.mu.TryLock() {
			continue
		}
		lastUsed := session.lastUsed
		if now.Sub(lastUsed) > browserSessionTTL {
			// Locked; the sweep deletes and closes it below.
			victims = append(victims, session)
			continue
		}
		idle = append(idle, candidate{session: session, lastUsed: lastUsed})
	}

	var lruVictim map[*browserSession]bool
	if len(idle) > maxBrowserSessions {
		sort.Slice(idle, func(i, j int) bool {
			if idle[i].lastUsed.Equal(idle[j].lastUsed) {
				return idle[i].session.id < idle[j].session.id
			}
			return idle[i].lastUsed.Before(idle[j].lastUsed)
		})
		lruVictim = make(map[*browserSession]bool)
		for _, victim := range idle[:len(idle)-maxBrowserSessions] {
			victims = append(victims, victim.session)
			lruVictim[victim.session] = true
		}
	}

	// Unlock the idle sessions we are keeping; victims stay locked until the
	// delete below releases them.
	for _, v := range idle {
		if lruVictim == nil || !lruVictim[v.session] {
			v.session.mu.Unlock()
		}
	}
	// Erase the victims from the map while both r.mu (map mutation) and each
	// victim's session mutex (use) are held — a sweep holding r.mu blocks
	// every acquireSession at the map lock, so a deleted victim is
	// unreachable. Then release the mutexes and close the pages outside the
	// lock: the entry is already gone, so nothing can reach the pages, and
	// the renderer lock is not held across blocking browser teardown.
	for _, session := range victims {
		delete(r.sessions, session.id)
		session.mu.Unlock()
	}
	r.mu.Unlock()
	for _, session := range victims {
		if session.page != nil {
			_ = session.page.Close()
		}
		if session.incognito != nil {
			_ = session.incognito.Close()
		}
	}
}
