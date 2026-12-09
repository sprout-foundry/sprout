//go:build !js

package webcontent

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newReapTestSession builds a session with no page or incognito browser, so a
// sweep's teardown exercises the closeSessionByID path without Chromium.
func newReapTestSession(id string, lastUsed time.Time) *browserSession {
	return &browserSession{id: id, createdAt: lastUsed, lastUsed: lastUsed}
}

func newReapTestRenderer(sessions ...*browserSession) *rodRenderer {
	r := &rodRenderer{sessions: make(map[string]*browserSession, len(sessions))}
	for _, s := range sessions {
		r.sessions[s.id] = s
	}
	return r
}

func reapTestIDs(r *rodRenderer) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]string, 0, len(r.sessions))
	for id := range r.sessions {
		ids = append(ids, id)
	}
	return ids
}

func TestReapSessionsClosesStaleSession(t *testing.T) {
	now := time.Now()
	stale := newReapTestSession("stale", now.Add(-browserSessionTTL-time.Minute))
	fresh := newReapTestSession("fresh", now.Add(-time.Minute))
	r := newReapTestRenderer(stale, fresh)

	r.reapSessions(now)

	assert.Equal(t, []string{"fresh"}, reapTestIDs(r))
}

func TestReapSessionsKeepsFreshSession(t *testing.T) {
	now := time.Now()
	fresh := newReapTestSession("fresh", now.Add(-browserSessionTTL+time.Second))
	r := newReapTestRenderer(fresh)

	r.reapSessions(now)

	assert.Equal(t, []string{"fresh"}, reapTestIDs(r))
	assert.Same(t, fresh, r.sessions["fresh"])
}

func TestReapSessionsEvictsLeastRecentlyUsedBeyondCap(t *testing.T) {
	now := time.Now()
	sessions := make([]*browserSession, 0, maxBrowserSessions+3)
	for i := range maxBrowserSessions + 3 {
		// id "s0" is the oldest, "s12" the newest.
		lastUsed := now.Add(-time.Duration(maxBrowserSessions+3-i) * time.Second)
		sessions = append(sessions, newReapTestSession(fmt.Sprintf("s%d", i), lastUsed))
	}
	r := newReapTestRenderer(sessions...)

	r.reapSessions(now)

	ids := reapTestIDs(r)
	require.Len(t, ids, maxBrowserSessions)
	for i := range 3 {
		assert.NotContains(t, ids, fmt.Sprintf("s%d", i), "oldest session s%d should be evicted", i)
	}
	assert.Contains(t, ids, fmt.Sprintf("s%d", maxBrowserSessions+2))
}

func TestReapSessionsIsSafeWithNoSessions(t *testing.T) {
	assert.NotPanics(t, func() {
		(&rodRenderer{}).reapSessions(time.Now())
	})
	assert.NotPanics(t, func() {
		newReapTestRenderer().reapSessions(time.Now())
	})
}

func TestReapSessionsSkipsSessionInUse(t *testing.T) {
	now := time.Now()
	busy := newReapTestSession("busy", now.Add(-browserSessionTTL-time.Minute))
	busy.mu.Lock()
	defer busy.mu.Unlock()
	r := newReapTestRenderer(busy)

	r.reapSessions(now)

	assert.Equal(t, []string{"busy"}, reapTestIDs(r))
}
