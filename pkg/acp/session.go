package acp

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/sprout-foundry/sprout/pkg/mcp"
)

// ErrMissingCWD is returned when a session is created without a working
// directory; ACP requires one on session/new.
var ErrMissingCWD = errors.New("acp: session working directory is required")

// ErrUnknownSession is returned for operations naming a session that is not
// live on this connection.
var ErrUnknownSession = errors.New("acp: unknown session")

// Session is one conversation on this connection. Sessions are in-memory
// only: closing the process ends them, and loadSession is not advertised.
//
// Manager and SessionServers carry the per-session MCP servers dialled at
// session/new. Both are optional: a session with no MCP servers has neither.
// Manager owns the live process set; SessionServers is the marker a session
// owns, used by the agent to skip its own servers in initializeMCP and in
// runtime reconcile (reconcile never removes what a session owns).
type Session struct {
	ID             string
	CWD            string
	Title          string
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Manager        *mcp.DefaultMCPManager
	SessionServers map[string]bool
}

// Info renders the session as a `session/list` entry.
func (s *Session) Info() SessionInfo {
	return SessionInfo{
		SessionID: s.ID,
		CWD:       s.CWD,
		Title:     s.Title,
		UpdatedAt: s.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// Manager owns the live sessions of one connection.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	newID    func() (string, error)
}

// NewSessionManager returns a manager with no sessions.
func NewSessionManager() *Manager {
	return &Manager{sessions: make(map[string]*Session), newID: newSessionID}
}

// CreateSession records a new session for cwd and returns it.
func (m *Manager) CreateSession(cwd string) (*Session, error) {
	return m.CreateSessionWithMCP(cwd, nil, nil)
}

// CreateSessionWithMCP records a new session for cwd together with the
// per-session MCP servers it dialled at session/new. mcp is the dialled
// manager (nil when no servers were configured); servers is the set of
// connected server names that session owns (also nil when there are none).
// The returned session is a copy; the manager and the name set are shared
// with the live session.
func (m *Manager) CreateSessionWithMCP(cwd string, mcp *mcp.DefaultMCPManager, servers map[string]bool) (*Session, error) {
	if cwd == "" {
		return nil, ErrMissingCWD
	}
	id, err := m.newID()
	if err != nil {
		return nil, fmt.Errorf("generate session id: %w", err)
	}
	now := time.Now()
	sess := &Session{ID: id, CWD: cwd, CreatedAt: now, UpdatedAt: now, Manager: mcp, SessionServers: servers}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[id] = sess
	out := *sess
	return &out, nil
}

// GetSession returns a copy of the session with the given id.
func (m *Manager) GetSession(id string) (*Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sess, ok := m.sessions[id]
	if !ok {
		return nil, false
	}
	out := *sess
	return &out, true
}

// Touch bumps the session's UpdatedAt to when, reporting whether the session
// is live. Called on prompt completion so clients that sort by updatedAt
// see the session most recently active first.
func (m *Manager) Touch(id string, when time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[id]
	if !ok {
		return false
	}
	sess.UpdatedAt = when
	return true
}

// ListSessions returns every live session, oldest first.
func (m *Manager) ListSessions() []SessionInfo {
	type snapshot struct {
		id, cwd, title   string
		created, updated time.Time
	}
	m.mu.RLock()
	ordered := make([]snapshot, 0, len(m.sessions))
	for _, sess := range m.sessions {
		ordered = append(ordered, snapshot{
			id:      sess.ID,
			cwd:     sess.CWD,
			title:   sess.Title,
			created: sess.CreatedAt,
			updated: sess.UpdatedAt,
		})
	}
	m.mu.RUnlock()

	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].created.Equal(ordered[j].created) {
			return ordered[i].id < ordered[j].id
		}
		return ordered[i].created.Before(ordered[j].created)
	})

	infos := make([]SessionInfo, 0, len(ordered))
	for _, s := range ordered {
		infos = append(infos, SessionInfo{
			SessionID: s.id,
			CWD:       s.cwd,
			Title:     s.title,
			UpdatedAt: s.updated.UTC().Format(time.RFC3339),
		})
	}
	return infos
}

// CloseSession drops the session and reports whether it existed. Closing is
// idempotent, so a second close is a no-op rather than an error.
func (m *Manager) CloseSession(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[id]; !ok {
		return false
	}
	delete(m.sessions, id)
	return true
}

// Len reports how many sessions are live.
func (m *Manager) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.sessions)
}

// newSessionID returns an unguessable "sess_<16 hex chars>" identifier.
func newSessionID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "sess_" + hex.EncodeToString(b[:]), nil
}
