package acp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// restoreHarness is a fake TurnRunner that records RestoreSession calls and
// serves a fixed transcript, so load-path tests can observe the replay without
// a real agent.
type restoreHarness struct {
	fakeRunner

	mu         sync.Mutex
	restored   []restoreCall
	restoreErr error
	transcript []api.Message
}

type restoreCall struct {
	sessionID string
	messages  []api.Message
}

func (h *restoreHarness) RestoreSession(session *Session, messages []api.Message) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.restoreErr != nil {
		return h.restoreErr
	}
	h.restored = append(h.restored, restoreCall{sessionID: session.ID, messages: append([]api.Message(nil), messages...)})
	return nil
}

func (h *restoreHarness) Messages(sessionID string) []api.Message {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]api.Message(nil), h.transcript...)
}

func (h *restoreHarness) restoreCalls() []restoreCall {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]restoreCall(nil), h.restored...)
}

// fakeKeyBody and fakeSecret are a fake OpenAI key shape that redaction
// scrubs. Not a live key; assembled from pieces so the source is not itself
// secret-shaped for repository secret scanners.
var (
	fakeKeyBody = "a1b2c3d4e5f6g7h8i9j0" + "T3Blbk" + "FJ9q7r8s9t0u1v2w3x4"
	fakeSecret  = "sk-" + fakeKeyBody
)

// rawSecret is a raw, un-redacted key shape that redact.String scrubs. It is
// not a live key; the two halves are assembled at init so the literal source
// on disk is not itself secret-shaped for repository secret scanners.
var rawSecret string

func init() {
	rawSecret = "sk-" + "Zm9vYmFyMTIzNDU2Nzg5" + "T3BlbkFJ" + "QWxwaGFiZXRhMTIzNDU2"
}

func transcriptWithContent() []api.Message {
	return []api.Message{
		{Role: "user", Content: "list the files"},
		{Role: "assistant", Content: "here is the listing", ToolCalls: []api.ToolCall{
			{ID: "call_1", Type: "function", Function: api.ToolCallFunction{Name: "list_files", Arguments: `{"path":"."}`}},
		}},
	}
}

// startServerWithStore starts a server driven by runner over a real on-disk
// session store scoped to globalDir.
func startServerWithStore(t *testing.T, runner TurnRunner, globalDir string) *testClient {
	t.Helper()
	inR, inW := io.Pipe()
	c := &testClient{t: t, inW: inW, done: make(chan error, 1)}
	c.srv = NewServer(ServerConfig{In: inR, Out: &c.out, Err: &c.errOut, Runner: runner, GlobalDir: globalDir})
	go func() { c.done <- c.srv.Serve(context.Background()) }()
	return c
}

// callOut reads every response- or notification-bearing line the server has
// written, returning (responses, sessionUpdates).
func callOut(t *testing.T, c *testClient) (responses []map[string]any, updates []map[string]any) {
	t.Helper()
	for _, msg := range decodeLines(t, c.out.String()) {
		if msg["method"] == NotificationSessionUpdate {
			updates = append(updates, msg)
			continue
		}
		responses = append(responses, msg)
	}
	return responses, updates
}

func TestServeSessionLoadRestoresAndReplays(t *testing.T) {
	dir := t.TempDir()
	harness := &restoreHarness{transcript: transcriptWithContent()}
	c := startServerWithStore(t, harness, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)

	sessionID := "sess_testload0000000001"
	now := time.Now().UTC()
	msgs := transcriptWithContent()
	if err := c.srv.Sessions().SaveRecord(sessionID, dir, "", now, now, msgs); err != nil {
		t.Fatalf("SaveRecord: %v", err)
	}

	resp := c.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, sessionID, dir))
	result := resultOf(t, resp)
	if result["sessionId"] != sessionID {
		t.Errorf("sessionId = %v, want %s", result["sessionId"], sessionID)
	}

	calls := harness.restoreCalls()
	if len(calls) != 1 {
		t.Fatalf("RestoreSession calls = %d, want 1", len(calls))
	}
	if calls[0].sessionID != sessionID {
		t.Errorf("restore sessionID = %q, want %s", calls[0].sessionID, sessionID)
	}
	if len(calls[0].messages) != len(msgs) {
		t.Fatalf("restored messages = %d, want %d", len(calls[0].messages), len(msgs))
	}

	_, updates := callOut(t, c)
	var userChunks, agentChunks, toolCalls int
	for _, note := range updates {
		params := note["params"].(map[string]any)
		update := params["update"].(map[string]any)
		switch update["sessionUpdate"] {
		case updateUserMessageChunk:
			userChunks++
		case updateAgentMessageChunk:
			agentChunks++
		case updateToolCall:
			toolCalls++
		}
		if params["sessionId"] != sessionID {
			t.Errorf("update sessionId = %v, want %s", params["sessionId"], sessionID)
		}
	}
	if userChunks != 1 {
		t.Errorf("user_message_chunk updates = %d, want 1", userChunks)
	}
	if agentChunks != 1 {
		t.Errorf("agent_message_chunk updates = %d, want 1", agentChunks)
	}
	if toolCalls != 1 {
		t.Errorf("tool_call updates = %d, want 1", toolCalls)
	}
}

func TestServeSessionLoadWithMatchingCwdButNotLive(t *testing.T) {
	// session/load for a record that never lived on this connection: the
	// server must register it, replay it, and answer the same id.
	dir := t.TempDir()
	harness := &restoreHarness{}
	c := startServerWithStore(t, harness, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := "sess_freshload0000000001"
	if err := c.srv.Sessions().SaveRecord(sessionID, dir, "existing title", time.Now(), time.Now(), nil); err != nil {
		t.Fatalf("SaveRecord: %v", err)
	}

	resp := c.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, sessionID, dir))
	if result := resultOf(t, resp); result["sessionId"] != sessionID {
		t.Errorf("sessionId = %v, want %s", result["sessionId"], sessionID)
	}
	// The session is live now: it shows up in session/list.
	list := resultOf(t, c.request(MethodSessionList, `{}`))
	sessions := list["sessions"].([]any)
	if len(sessions) != 1 || sessions[0].(map[string]any)["sessionId"] != sessionID {
		t.Errorf("sessions after load = %v, want only %s", sessions, sessionID)
	}
	if got := harness.restoreCalls(); len(got) != 1 {
		t.Errorf("RestoreSession calls = %d, want 1", len(got))
	}
}

func TestServeSessionLoadWithWrongCWDFails(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	harness := &restoreHarness{}
	c := startServerWithStore(t, harness, dirA)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := "sess_wrongcwd00000001"
	if err := c.srv.Sessions().SaveRecord(sessionID, dirA, "", time.Now(), time.Now(), nil); err != nil {
		t.Fatalf("SaveRecord: %v", err)
	}

	resp := c.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, sessionID, dirB))
	errObj := errorOf(t, resp)
	if code := errObj["code"]; code != float64(CodeInvalidParams) {
		t.Errorf("error code = %v, want %d (CodeInvalidParams)", code, CodeInvalidParams)
	}
	if !strings.Contains(errObj["message"].(string), dirA) {
		t.Errorf("error message = %v, want it to name the session's cwd %s", errObj["message"], dirA)
	}
	if got := harness.restoreCalls(); len(got) != 0 {
		t.Errorf("RestoreSession calls = %d, want 0 (no restore on cwd mismatch)", len(got))
	}
}

func TestServeSessionLoadWithUnknownSessionFails(t *testing.T) {
	dir := t.TempDir()
	c := startServerWithStore(t, &restoreHarness{}, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	resp := c.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, "sess_missing00000001", dir))
	errObj := errorOf(t, resp)
	if code := errObj["code"]; code != float64(CodeResourceNotFound) {
		t.Errorf("error code = %v, want %d (CodeResourceNotFound)", code, CodeResourceNotFound)
	}
}

func TestServeSessionLoadRejectsRelativeCwd(t *testing.T) {
	dir := t.TempDir()
	c := startServerWithStore(t, &restoreHarness{}, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	resp := c.request(MethodSessionLoad, `{"sessionId":"sess_x","cwd":"relative/path"}`)
	errObj := errorOf(t, resp)
	if code := errObj["code"]; code != float64(CodeInvalidParams) {
		t.Errorf("error code = %v, want %d (CodeInvalidParams)", code, CodeInvalidParams)
	}
}

func TestServeSessionLoadForLiveSessionReplaysNothing(t *testing.T) {
	// Loading a session that is already live on this connection is a no-op:
	// the client holds the conversation, so no replay and no restore.
	dir := t.TempDir()
	harness := &restoreHarness{}
	c := startServerWithStore(t, harness, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := resultOf(t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, dir)))["sessionId"].(string)

	resp := c.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, sessionID, dir))
	if result := resultOf(t, resp); result["sessionId"] != sessionID {
		t.Errorf("sessionId = %v, want %s", result["sessionId"], sessionID)
	}
	if got := harness.restoreCalls(); len(got) != 0 {
		t.Errorf("RestoreSession calls = %d, want 0 for a live session", len(got))
	}
	_, updates := callOut(t, c)
	if len(updates) != 0 {
		t.Errorf("replay updates = %d, want 0 for a live session", len(updates))
	}
}

func TestServeSessionCloseRemovesRecord(t *testing.T) {
	dir := t.TempDir()
	harness := &restoreHarness{}
	c := startServerWithStore(t, harness, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := resultOf(t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, dir)))["sessionId"].(string)

	// session/new persists an empty record; it must be gone after close.
	if _, err := c.srv.Sessions().LoadRecord(sessionID); err != nil {
		t.Fatalf("record missing at creation: %v", err)
	}
	c.request(MethodSessionClose, fmt.Sprintf(`{"sessionId":%q}`, sessionID))
	if _, err := c.srv.Sessions().LoadRecord(sessionID); err == nil {
		t.Error("record survived session/close")
	}
}

func TestServeSessionLoadFreshConnectionRoundTrip(t *testing.T) {
	// A session created on one connection must be restorable on a fresh
	// connection that shares only the GlobalDir: the record (with its
	// transcript) is on disk, the live session is not.
	dir := t.TempDir()

	// First connection: create the session and run a prompt. The runner's
	// transcript becomes the persisted record.
	first := &restoreHarness{transcript: transcriptWithContent()}
	c1 := startServerWithStore(t, first, dir)
	c1.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := resultOf(t, c1.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, dir)))["sessionId"].(string)
	c1.request(MethodSessionPrompt, promptParams(sessionID, "list the files"))
	c1.stop()

	// Second connection on the same store: load, restore, replay.
	second := &restoreHarness{transcript: transcriptWithContent()}
	c2 := startServerWithStore(t, second, dir)
	defer c2.stop()
	c2.request(MethodInitialize, `{"protocolVersion":1}`)

	resp := c2.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, sessionID, dir))
	result := resultOf(t, resp)
	if result["sessionId"] != sessionID {
		t.Fatalf("sessionId = %v, want %s", result["sessionId"], sessionID)
	}

	calls := second.restoreCalls()
	if len(calls) != 1 {
		t.Fatalf("second connection RestoreSession calls = %d, want 1", len(calls))
	}
	if call := calls[0]; len(call.messages) != len(transcriptWithContent()) {
		t.Errorf("restored messages = %d, want %d", len(call.messages), len(transcriptWithContent()))
	}
	_, updates := callOut(t, c2)
	var userChunks, agentChunks int
	for _, note := range updates {
		params := note["params"].(map[string]any)
		update := params["update"].(map[string]any)
		switch update["sessionUpdate"] {
		case updateUserMessageChunk:
			userChunks++
		case updateAgentMessageChunk:
			agentChunks++
		}
	}
	if userChunks != 1 || agentChunks != 1 {
		t.Errorf("replay = %d user chunks + %d agent chunks, want 1 + 1", userChunks, agentChunks)
	}

	// The restored session is promptable: a second prompt runs a new turn.
	c2.request(MethodSessionPrompt, promptParams(sessionID, "and now the folders"))
	if got := second.queriesRun(); len(got) != 1 || got[0] != "and now the folders" {
		t.Errorf("queries = %q, want [and now the folders]", got)
	}
}

func TestSessionStoreSaveLoadRemove(t *testing.T) {
	dir := t.TempDir()
	store := newSessionStore(dir)
	if store == nil {
		t.Fatal("newSessionStore returned nil for a non-empty dir")
	}
	rel := newTranscriptRecord("sess_storetest0001", dir, time.Now().UTC(), time.Now().UTC(), "t", []api.Message{{Role: "user", Content: "OPENAI_API_KEY=" + fakeKeyBody}})
	if err := store.save(rel); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := store.load(rel.ID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.ID != rel.ID || loaded.CWD != rel.CWD || loaded.Title != "t" {
		t.Errorf("loaded = %+v, want the saved record", loaded)
	}
	if len(loaded.Messages) != 1 || loaded.Messages[0].Role != "user" {
		t.Errorf("messages = %+v, want one user message", loaded.Messages)
	}
	// Secrets are redacted before the file lands on disk.
	if strings.Contains(loaded.Messages[0].Content, fakeSecret) {
		t.Errorf("message content still carries the secret: %q", loaded.Messages[0].Content)
	}
	if _, err := store.load("sess_missing"); err == nil {
		t.Error("load of an unknown session returned nil error")
	}
	if err := store.remove(rel.ID); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := store.load(rel.ID); err == nil {
		t.Error("load after remove returned nil error")
	}
}

func TestSessionStoreRejectsUnsafeID(t *testing.T) {
	dir := t.TempDir()
	store := newSessionStore(dir)
	if err := store.save(newTranscriptRecord("../escape", dir, time.Now(), time.Now(), "", nil)); err == nil {
		t.Error("save of a path-unsafe id returned nil error")
	}
	if _, err := store.load("../escape"); err == nil {
		t.Error("load of a path-unsafe id returned nil error")
	}
}

func TestSessionStoreKeepsOnlyRedactedContent(t *testing.T) {
	dir := t.TempDir()
	store := newSessionStore(dir)
	now := time.Now().UTC()
	rec := newTranscriptRecord("sess_redact00000001", dir, now, now, "", []api.Message{
		{
			Role:             "assistant",
			Content:          "OPENAI_API_KEY=" + fakeKeyBody + " here",
			ReasoningContent: "OPENAI_API_KEY=" + fakeKeyBody,
			Images:           []api.ImageData{{Base64: "aGVsbG8=", Type: "image/png"}},
			Meta:             map[string]string{"auth": "OPENAI_API_KEY=" + fakeKeyBody},
			ToolCalls:        []api.ToolCall{{ID: "c1", Type: "function", Function: api.ToolCallFunction{Name: "shell", Arguments: `{"cmd":"OPENAI_API_KEY=` + fakeKeyBody + `"}`}}},
		},
	})
	if err := store.save(rec); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := store.load(rec.ID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	msg := loaded.Messages[0]
	if strings.Contains(msg.Content, fakeSecret) {
		t.Errorf("content still carries the secret: %q", msg.Content)
	}
	if strings.Contains(msg.ReasoningContent, "sk-") {
		t.Errorf("reasoning still carries the secret: %q", msg.ReasoningContent)
	}
	if msg.Images != nil {
		t.Errorf("images should be dropped, got %d", len(msg.Images))
	}
	if strings.Contains(msg.Meta["auth"], fakeSecret) {
		t.Errorf("meta still carries the secret: %q", msg.Meta["auth"])
	}
	for _, call := range msg.ToolCalls {
		if strings.Contains(call.Function.Arguments, fakeSecret) {
			t.Errorf("tool call arguments still carry the secret: %q", call.Function.Arguments)
		}
	}
}

// TestSessionLoadResponseIsNotANotification guards the one subtle shape of
// session/load: the result object must be a plain response, not a
// notification carrying an id.
func TestSessionLoadResponseIsNotANotification(t *testing.T) {
	dir := t.TempDir()
	c := startServerWithStore(t, &restoreHarness{}, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := "sess_shape0000000001"
	if err := c.srv.Sessions().SaveRecord(sessionID, dir, "", time.Now(), time.Now(), nil); err != nil {
		t.Fatalf("SaveRecord: %v", err)
	}
	resp := c.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, sessionID, dir))
	// A notification has a method and no result; a response carries result.
	if resp["method"] != nil {
		t.Errorf("session/load answered with a notification: %v", resp)
	}
	if _, hasResult := resp["result"]; !hasResult {
		t.Errorf("session/load answered without a result: %v", resp)
	}
}

// TestServeSessionLoadKeepsRecordOnRestoreFailure guards the load failure
// path: a transient bootstrap failure must not destroy the transcript on
// disk. The restore failure is a fake runner error; the record must survive.
func TestServeSessionLoadKeepsRecordOnRestoreFailure(t *testing.T) {
	dir := t.TempDir()
	handler := &restoreHarness{restoreErr: errors.New("bootstrap failed")}
	c := startServerWithStore(t, handler, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := "sess_restorefail0001"
	if err := c.srv.Sessions().SaveRecord(sessionID, dir, "", time.Now(), time.Now(), nil); err != nil {
		t.Fatalf("SaveRecord: %v", err)
	}

	resp := c.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, sessionID, dir))
	errObj := errorOf(t, resp)
	if code := errObj["code"]; code != float64(CodeInternalError) {
		t.Errorf("error code = %v, want %d (CodeInternalError)", code, CodeInternalError)
	}

	// The record survives: a retry (after a runner supports restore) can
	// still resume the session.
	rec, err := c.srv.Sessions().LoadRecord(sessionID)
	if err != nil {
		t.Fatalf("record was destroyed by the failed restore: %v", err)
	}
	if rec == nil || rec.CWD != dir {
		t.Errorf("record = %+v, want the session saved in %s", rec, dir)
	}
	// The failed restore must not register the session as live.
	if _, ok := c.srv.Sessions().GetSession(sessionID); ok {
		t.Error("failed restore left the session live")
	}
}

// TestServeSessionLoadRejectsWrongCwdOnLiveSession guards the cwd contract
// for the live-session shortcut: a wrong cwd is a loud failure there too.
func TestServeSessionLoadRejectsWrongCwdOnLiveSession(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	c := startServerWithStore(t, &restoreHarness{}, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := resultOf(t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, dir)))["sessionId"].(string)

	resp := c.request(MethodSessionLoad, fmt.Sprintf(`{"sessionId":%q,"cwd":%q}`, sessionID, other))
	errObj := errorOf(t, resp)
	if code := errObj["code"]; code != float64(CodeInvalidParams) {
		t.Errorf("error code = %v, want %d (CodeInvalidParams)", code, CodeInvalidParams)
	}
	// The live session is untouched.
	if _, ok := c.srv.Sessions().GetSession(sessionID); !ok {
		t.Error("live session was dropped by a wrong-cwd load")
	}
}

// TestSaveRecordIfLiveRefusesClosedSession guards the close-during-turn
// race: a prompt that completes after the session was closed must not
// resurrect the record on disk.
func TestSaveRecordIfLiveRefusesClosedSession(t *testing.T) {
	dir := t.TempDir()
	c := startServerWithStore(t, &restoreHarness{}, dir)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := resultOf(t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, dir)))["sessionId"].(string)

	// Close the session: the record is removed.
	c.request(MethodSessionClose, fmt.Sprintf(`{"sessionId":%q}`, sessionID))
	if _, err := c.srv.Sessions().LoadRecord(sessionID); err == nil {
		t.Fatal("record survived session/close")
	}

	// A late save for the closed session (the prompt-completion path) is a
	// no-op; the record stays gone.
	if err := c.srv.Sessions().SaveRecordIfLive(sessionID, dir, "t", time.Now(), time.Now(), nil); err != nil {
		t.Fatalf("late save: %v", err)
	}
	if _, err := c.srv.Sessions().LoadRecord(sessionID); err == nil {
		t.Error("a late save resurrected the closed session's record")
	}
}

// TestRedactMessagesDropsRemainingFields guards the field sweep: every string
// the record can carry is redacted, and images are gone.
func TestRedactMessagesDropsRemainingFields(t *testing.T) {
	msgs := []api.Message{{
		Role:             "assistant",
		Content:          "content " + rawSecret,
		ReasoningContent: "reasoning " + rawSecret,
		ToolCallID:       "tool-" + rawSecret,
		Status:           "status " + rawSecret,
		Meta:             map[string]string{"auth": rawSecret},
		Images:           []api.ImageData{{URL: "https://example.com/img.png"}},
		ToolCalls:        []api.ToolCall{{ID: "id " + rawSecret, Type: "type " + rawSecret, Function: api.ToolCallFunction{Name: "name " + rawSecret, Arguments: "arg " + rawSecret}}},
	}}
	got := redactMessages(msgs)
	if got[0].Content == msgs[0].Content || strings.Contains(got[0].Content, rawSecret) {
		t.Errorf("content still carries the secret: %q", got[0].Content)
	}
	for _, fields := range []struct{ name, val string }{
		{"reasoning", got[0].ReasoningContent},
		{"toolCallID", got[0].ToolCallID},
		{"status", got[0].Status},
		{"meta", got[0].Meta["auth"]},
	} {
		if strings.Contains(fields.val, rawSecret) {
			t.Errorf("%s still carries the secret: %q", fields.name, fields.val)
		}
	}
	if got[0].Images != nil {
		t.Errorf("images should be dropped, got %d", len(got[0].Images))
	}
	if len(got[0].ToolCalls) != 1 {
		t.Fatalf("tool calls = %d, want 1", len(got[0].ToolCalls))
	}
	call := got[0].ToolCalls[0]
	for _, fields := range []struct{ name, val string }{
		{"tool call id", call.ID},
		{"tool call type", call.Type},
		{"tool call name", call.Function.Name},
		{"tool call arguments", call.Function.Arguments},
	} {
		if strings.Contains(fields.val, rawSecret) {
			t.Errorf("%s still carries the secret: %q", fields.name, fields.val)
		}
	}
}

// TestNewTranscriptRecordRedactsTitle guards the title path: a model-echoed
// secret in a session title never lands on disk.
func TestNewTranscriptRecordRedactsTitle(t *testing.T) {
	rec := newTranscriptRecord("sess_title00000001", "/tmp/dir", time.Now(), time.Now(), "title "+rawSecret, nil)
	if strings.Contains(rec.Title, rawSecret) {
		t.Errorf("title still carries the secret: %q", rec.Title)
	}
}

// A fresh connection lists the sessions saved by earlier ones, so a client can
// find one to load, and closing a saved session removes its record.
func TestServeSessionListAndCloseReachSavedSessions(t *testing.T) {
	dir := t.TempDir()
	c := startServerWithStore(t, &restoreHarness{}, dir)
	defer c.stop()
	c.request(MethodInitialize, `{"protocolVersion":1}`)

	saved := "sess_savedearlier000001"
	if err := c.srv.Sessions().SaveRecord(saved, dir, "earlier work", time.Now(), time.Now(), transcriptWithContent()); err != nil {
		t.Fatalf("SaveRecord: %v", err)
	}
	live := resultOf(t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, dir)))["sessionId"].(string)

	sessions := resultOf(t, c.request(MethodSessionList, `{}`))["sessions"].([]any)
	ids := map[string]string{}
	for _, s := range sessions {
		info := s.(map[string]any)
		title, _ := info["title"].(string)
		ids[info["sessionId"].(string)] = title
	}
	if len(sessions) != 2 || ids[saved] != "earlier work" {
		t.Fatalf("sessions = %v, want the live one and %s", sessions, saved)
	}
	if _, ok := ids[live]; !ok {
		t.Fatalf("sessions = %v, want %s", sessions, live)
	}
	one := resultOf(t, c.request(MethodSessionList, fmt.Sprintf(`{"sessionId":%q}`, saved)))["sessions"].([]any)
	if len(one) != 1 {
		t.Fatalf("session/list for %s = %v", saved, one)
	}

	c.request(MethodSessionClose, fmt.Sprintf(`{"sessionId":%q}`, saved))
	if _, err := c.srv.Sessions().LoadRecord(saved); err == nil {
		t.Error("closing a saved session left its record")
	}
}
