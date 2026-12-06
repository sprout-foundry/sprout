package acp

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/redact"
)

// sessionRecordVersion pins the on-disk shape; a reader checks it and refuses
// to silently misread a newer file.
const sessionRecordVersion = 1

// sessionRecord is the persisted per-session record: everything needed to
// resume the conversation in a fresh connection. Credentials, provider keys
// and MCP secrets are never written here.
type sessionRecord struct {
	Version   int           `json:"version"`
	ID        string        `json:"id"`
	CWD       string        `json:"cwd"`
	CreatedAt time.Time     `json:"createdAt"`
	UpdatedAt time.Time     `json:"updatedAt"`
	Title     string        `json:"title,omitempty"`
	Messages  []api.Message `json:"messages,omitempty"`
}

// sessionFileName builds the file name for a session. The id is sanitized to
// a safe charset so it can never escape the sessions directory.
var sessionIDSafe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func sessionFileName(id string) (string, error) {
	if id == "" {
		return "", errors.New("acp: empty session id")
	}
	if !sessionIDSafe.MatchString(id) {
		return "", fmt.Errorf("acp: unsafe session id %q", id)
	}
	return id + ".json", nil
}

// sessionStore persists session records under <dir>/acp/sessions/<id>.json.
// It is safe for concurrent use.
type sessionStore struct{ dir string }

// newSessionStore resolves the sessions directory. dir is the global config
// directory (- or a temp dir in tests); empty falls back to no persistence.
func newSessionStore(dir string) *sessionStore {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil
	}
	return &sessionStore{dir: filepath.Join(dir, "acp", "sessions")}
}

// path returns the record path for id.
func (s *sessionStore) path(id string) (string, error) {
	name, err := sessionFileName(id)
	if err != nil {
		return "", err
	}
	return filepath.Join(s.dir, name), nil
}

// save writes the record atomically (temp file + rename). The messages are
// redacted before the file lands on disk.
func (s *sessionStore) save(rec sessionRecord) error {
	if s == nil {
		return nil
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("creating sessions dir: %w", err)
	}
	out := rec
	out.Messages = redactMessages(rec.Messages)
	path, err := s.path(rec.ID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding session record: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, ".tmp-*.json")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return fmt.Errorf("chmod session record: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("renaming session record: %w", err)
	}
	return nil
}

// load reads and validates the record for id. Unknown or corrupt records
// return the error, so the caller can answer with a loud failure.
func (s *sessionStore) load(id string) (*sessionRecord, error) {
	if s == nil {
		return nil, errors.New("acp: session persistence is not configured")
	}
	path, err := s.path(id)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading session record: %w", err)
	}
	var rec sessionRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("decoding session record: %w", err)
	}
	if rec.Version != sessionRecordVersion {
		return nil, fmt.Errorf("unsupported session record version %d", rec.Version)
	}
	if rec.ID != id {
		return nil, fmt.Errorf("session record id mismatch: file is for %q, asked for %q", rec.ID, id)
	}
	if rec.CWD == "" {
		return nil, errors.New("session record is missing a cwd")
	}
	return &rec, nil
}

// remove deletes the record for id. A missing record is not an error.
func (s *sessionStore) remove(id string) error {
	if s == nil {
		return nil
	}
	path, err := s.path(id)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("removing session record: %w", err)
	}
	return nil
}

// list returns the records on disk, without their messages. A file that does
// not read as a record is skipped.
func (s *sessionStore) list() []sessionRecord {
	if s == nil {
		return nil
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	var out []sessionRecord
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasPrefix(name, ".") {
			continue
		}
		rec, err := s.load(strings.TrimSuffix(name, ".json"))
		if err != nil {
			continue
		}
		rec.Messages = nil
		out = append(out, *rec)
	}
	return out
}

// redactMessages returns a copy of msgs with secrets scrubbed from every
// user-visible field. Images are dropped: they are binary blobs, not text, and
// are not needed to resume the conversation.
func redactMessages(msgs []api.Message) []api.Message {
	if len(msgs) == 0 {
		return nil
	}
	out := make([]api.Message, len(msgs))
	for i, m := range msgs {
		c := m
		c.Content = redact.String(m.Content)
		c.ReasoningContent = redact.String(m.ReasoningContent)
		c.ToolCallID = redact.String(m.ToolCallID)
		c.Status = redact.String(m.Status)
		if len(m.Images) > 0 {
			c.Images = nil
		}
		if len(m.ToolCalls) > 0 {
			calls := make([]api.ToolCall, len(m.ToolCalls))
			for j, call := range m.ToolCalls {
				cc := call
				cc.ID = redact.String(call.ID)
				cc.Type = redact.String(call.Type)
				cc.Function.Name = redact.String(call.Function.Name)
				cc.Function.Arguments = redact.String(call.Function.Arguments)
				calls[j] = cc
			}
			c.ToolCalls = calls
		}
		if len(m.Meta) > 0 {
			meta := make(map[string]string, len(m.Meta))
			for k, v := range m.Meta {
				meta[k] = redact.String(v)
			}
			c.Meta = meta
		}
		out[i] = c
	}
	return out
}

// newTranscriptRecord builds a record from the inputs directly. The title is
// redacted here as well: it can carry a model echo and never lands on disk
// verbatim.
func newTranscriptRecord(id, cwd string, created, updated time.Time, title string, msgs []api.Message) sessionRecord {
	return sessionRecord{
		Version:   sessionRecordVersion,
		ID:        id,
		CWD:       cwd,
		CreatedAt: created.UTC(),
		UpdatedAt: updated.UTC(),
		Title:     redact.String(title),
		Messages:  msgs,
	}
}
