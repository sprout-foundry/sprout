package acp

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/mcp"
)

// ErrMissingCWD is returned when a session is created without a working
// directory; ACP requires one on session/new.
var ErrMissingCWD = errors.New("acp: session working directory is required")

// ErrUnknownSession is returned for operations naming a session that is not
// live on this connection.
var ErrUnknownSession = errors.New("acp: unknown session")

// Session is one conversation on this connection. Sessions are persisted to
// the session store so a fresh connection can resume them with session/load.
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

// Manager owns the live sessions of one connection and, when a store is
// attached, the persisted records behind them.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
	newID    func() (string, error)
	store    *sessionStore
	logf     func(format string, args ...any)
}

// NewSessionManager returns a manager with no sessions.
func NewSessionManager() *Manager {
	return NewSessionManagerWithStore(nil)
}

// NewSessionManagerWithStore returns a manager whose sessions are persisted
// under store. A nil store leaves sessions in memory only. The optional logf
// is used to surface record-save and record-removal failures without failing
// the session operation itself.
func NewSessionManagerWithStore(store *sessionStore, logf ...func(format string, args ...any)) *Manager {
	m := &Manager{sessions: make(map[string]*Session), newID: newSessionID, store: store}
	if len(logf) > 0 && logf[0] != nil {
		m.logf = logf[0]
	}
	return m
}

// SaveRecord writes a session record (id, cwd, times) to the store. It never
// fails the caller when the store is absent.
func (m *Manager) SaveRecord(id, cwd, title string, created, updated time.Time, msgs []api.Message) error {
	if m.store == nil {
		return nil
	}
	return m.store.save(newTranscriptRecord(id, cwd, created, updated, title, msgs))
}

// SaveRecordIfLive writes the record only while the session is still live.
// The lock is held across the save, so a concurrent close cannot interleave
// between the check and the write: a turn that completes after its session
// was closed becomes a no-op rather than resurrecting the record.
func (m *Manager) SaveRecordIfLive(id, cwd, title string, created, updated time.Time, msgs []api.Message) error {
	if m.store == nil {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[id]; !ok {
		return nil
	}
	return m.store.save(newTranscriptRecord(id, cwd, created, updated, title, msgs))
}

// LoadRecord reads the persisted record for id.
func (m *Manager) LoadRecord(id string) (*sessionRecord, error) {
	if m.store == nil {
		return nil, errors.New("acp: session persistence is not configured")
	}
	return m.store.load(id)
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
	if m.store != nil {
		// Persisting is best-effort at creation time: a read-only state dir
		// must not fail session/new. The record is rewritten on every prompt
		// completion, so a transient miss here self-heals.
		if err := m.store.save(newTranscriptRecord(sess.ID, sess.CWD, sess.CreatedAt, sess.UpdatedAt, sess.Title, nil)); err != nil && m.logf != nil {
			m.logf("persist session %s: %v", sess.ID, err)
		}
	}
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

// RestoreSession re-registers a persisted session as live, returning its
// session. The caller must ensure no session with the id is live already.
func (m *Manager) RestoreSession(rec *sessionRecord) (*Session, error) {
	if rec == nil {
		return nil, errors.New("acp: cannot restore a nil record")
	}
	if rec.ID == "" || rec.CWD == "" {
		return nil, errors.New("acp: persisted session record is missing id or cwd")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[rec.ID]; ok {
		// Already live: return the existing session unchanged.
		out := *m.sessions[rec.ID]
		return &out, nil
	}
	sess := &Session{
		ID:        rec.ID,
		CWD:       rec.CWD,
		Title:     rec.Title,
		CreatedAt: rec.CreatedAt,
		UpdatedAt: rec.UpdatedAt,
	}
	m.sessions[rec.ID] = sess
	out := *sess
	return &out, nil
}

// DropLive unregisters an id that RestoreSession registered, without deleting
// the persisted record. It reports whether the session was live. Used to
// back out a restore that failed: the transcript stays on disk for a later
// session/load, so a transient bootstrap failure cannot destroy the history.
func (m *Manager) DropLive(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.sessions[id]; !ok {
		return false
	}
	delete(m.sessions, id)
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

// ListAllSessions returns the live sessions and the persisted ones a fresh
// connection can load, live first; a session that is both is listed once.
func (m *Manager) ListAllSessions() []SessionInfo {
	infos := m.ListSessions()
	seen := make(map[string]bool, len(infos))
	for _, info := range infos {
		seen[info.SessionID] = true
	}
	stored := m.store.list()
	sort.Slice(stored, func(i, j int) bool { return stored[i].UpdatedAt.After(stored[j].UpdatedAt) })
	for _, rec := range stored {
		if seen[rec.ID] {
			continue
		}
		infos = append(infos, recordInfo(rec))
	}
	return infos
}

// SessionInfo describes the session id, live or persisted.
func (m *Manager) SessionInfo(id string) (SessionInfo, bool) {
	if sess, ok := m.GetSession(id); ok {
		return sess.Info(), true
	}
	if m.store == nil {
		return SessionInfo{}, false
	}
	rec, err := m.store.load(id)
	if err != nil {
		return SessionInfo{}, false
	}
	return recordInfo(*rec), true
}

func recordInfo(rec sessionRecord) SessionInfo {
	return SessionInfo{SessionID: rec.ID, CWD: rec.CWD, Title: rec.Title, UpdatedAt: rec.UpdatedAt.UTC().Format(time.RFC3339)}
}

// CloseSession drops the session and removes its persisted record, live or
// not. Closing is idempotent, so a second close is a no-op rather than an
// error. A record-removal failure is best-effort: it is logged rather than
// failing the response. It reports whether a live session was closed.
func (m *Manager) CloseSession(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, live := m.sessions[id]
	delete(m.sessions, id)
	if m.store != nil {
		if err := m.store.remove(id); err != nil && m.logf != nil {
			// Best-effort: closing the live session is the primary job. A
			// failed record removal leaves a stale file that gets replaced on
			// the next save for that id (or re-created by a fresh session/new).
			m.logf("remove session record %s: %v", id, err)
		}
	}
	return live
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
