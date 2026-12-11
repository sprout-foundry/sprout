package acp

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCreateSession(t *testing.T) {
	m := NewSessionManager()
	dir := t.TempDir()

	first, err := m.CreateSession(dir)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if !strings.HasPrefix(first.ID, "sess_") || len(first.ID) != len("sess_")+16 {
		t.Errorf("id = %q, want sess_ plus 16 hex chars", first.ID)
	}
	if first.CWD != dir {
		t.Errorf("cwd = %q, want %q", first.CWD, dir)
	}
	if first.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero")
	}

	second, err := m.CreateSession(dir)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if second.ID == first.ID {
		t.Errorf("session ids collide: %q", first.ID)
	}
	if m.Len() != 2 {
		t.Errorf("Len() = %d, want 2", m.Len())
	}
}

func TestCreateSessionRequiresCWD(t *testing.T) {
	if _, err := NewSessionManager().CreateSession(""); !errors.Is(err, ErrMissingCWD) {
		t.Fatalf("error = %v, want ErrMissingCWD", err)
	}
}

func TestGetSession(t *testing.T) {
	m := NewSessionManager()
	created, err := m.CreateSession(t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	got, ok := m.GetSession(created.ID)
	if !ok {
		t.Fatal("GetSession returned false for a live session")
	}
	if got.ID != created.ID || got.CWD != created.CWD {
		t.Errorf("got %+v, want %+v", got, created)
	}
	if _, ok := m.GetSession("sess_missing"); ok {
		t.Error("GetSession returned true for an unknown session")
	}
}

func TestListSessions(t *testing.T) {
	m := NewSessionManager()
	if got := m.ListSessions(); len(got) != 0 {
		t.Fatalf("ListSessions() = %v, want empty", got)
	}

	dirA := t.TempDir()
	dirB := t.TempDir()
	var created []string
	for _, dir := range []string{dirA, dirB, dirA} {
		sess, err := m.CreateSession(dir)
		if err != nil {
			t.Fatalf("CreateSession: %v", err)
		}
		created = append(created, sess.ID)
	}

	infos := m.ListSessions()
	if len(infos) != len(created) {
		t.Fatalf("ListSessions() returned %d sessions, want %d", len(infos), len(created))
	}
	seen := make(map[string]bool, len(infos))
	var previous time.Time
	for _, info := range infos {
		seen[info.SessionID] = true
		updated, err := time.Parse(time.RFC3339, info.UpdatedAt)
		if err != nil {
			t.Errorf("updatedAt %q is not RFC3339: %v", info.UpdatedAt, err)
		}
		if updated.Before(previous) {
			t.Errorf("sessions are not ordered oldest first: %v before %v", updated, previous)
		}
		previous = updated
	}
	for _, id := range created {
		if !seen[id] {
			t.Errorf("session %s missing from ListSessions", id)
		}
	}
}

func TestCloseSessionIsIdempotent(t *testing.T) {
	m := NewSessionManager()
	sess, err := m.CreateSession(t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	if !m.CloseSession(sess.ID) {
		t.Error("first CloseSession returned false, want true")
	}
	if m.CloseSession(sess.ID) {
		t.Error("second CloseSession returned true, want false")
	}
	if m.CloseSession("sess_missing") {
		t.Error("CloseSession of an unknown session returned true")
	}
	if m.Len() != 0 {
		t.Errorf("Len() = %d, want 0", m.Len())
	}
	if _, ok := m.GetSession(sess.ID); ok {
		t.Error("closed session is still readable")
	}
}

func TestSessionInfo(t *testing.T) {
	m := NewSessionManager()
	sess, err := m.CreateSession(t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	sess.Title = "Debug the auth flow"

	info := sess.Info()
	if info.SessionID != sess.ID || info.CWD != sess.CWD || info.Title != sess.Title {
		t.Errorf("Info() = %+v, want id/cwd/title from %+v", info, sess)
	}
	if _, err := time.Parse(time.RFC3339, info.UpdatedAt); err != nil {
		t.Errorf("updatedAt %q is not RFC3339: %v", info.UpdatedAt, err)
	}
}
