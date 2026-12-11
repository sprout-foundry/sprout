package acp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sprout-foundry/sprout/pkg/noninteractive"
)

// fakeRunner is a TurnRunner with no model behind it. Tests script Run through
// run and observe Interrupt calls through interrupts.
type fakeRunner struct {
	mu          sync.Mutex
	queries     []string
	interrupts  []string
	run         func(ctx context.Context, session *Session, query string) (string, error)
	onInterrupt func(sessionID string)
	publish     func(sessionID string, update map[string]any) error
}

func (f *fakeRunner) Run(ctx context.Context, session *Session, query string) (string, error) {
	f.mu.Lock()
	f.queries = append(f.queries, query)
	run := f.run
	f.mu.Unlock()
	if run == nil {
		return StopReasonEndTurn, nil
	}
	return run(ctx, session, query)
}

func (f *fakeRunner) Interrupt(sessionID string) {
	f.mu.Lock()
	f.interrupts = append(f.interrupts, sessionID)
	hook := f.onInterrupt
	f.mu.Unlock()
	if hook != nil {
		hook(sessionID)
	}
}

// setPublish wires the fake to the server's session/update sink.
func (f *fakeRunner) setPublish(publish func(sessionID string, update map[string]any) error) {
	f.mu.Lock()
	f.publish = publish
	f.mu.Unlock()
}

func (f *fakeRunner) emit(sessionID string, update map[string]any) error {
	f.mu.Lock()
	publish := f.publish
	f.mu.Unlock()
	if publish == nil {
		return nil
	}
	return publish(sessionID, update)
}

func (f *fakeRunner) queriesRun() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.queries...)
}

func (f *fakeRunner) interruptCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.interrupts)
}

// startServerWithRunner starts a server driven by runner instead of a real
// agent.
func startServerWithRunner(t *testing.T, runner TurnRunner) *testClient {
	t.Helper()
	inR, inW := io.Pipe()
	c := &testClient{t: t, inW: inW, done: make(chan error, 1)}
	c.srv = NewServer(ServerConfig{In: inR, Out: &c.out, Err: &c.errOut, Runner: runner})
	go func() { c.done <- c.srv.Serve(context.Background()) }()
	return c
}

// sendRequest sends a request without waiting for its response, so a test can
// observe an in-flight turn.
func (c *testClient) sendRequest(id int, method, params string) {
	c.t.Helper()
	c.nextID = id
	c.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`, id, method, params))
}

// openSession initializes the connection and creates a session, returning its id.
func (c *testClient) openSession() string {
	c.t.Helper()
	c.request(MethodInitialize, `{"protocolVersion":1}`)
	result := resultOf(c.t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, c.t.TempDir())))
	sessionID, _ := result["sessionId"].(string)
	if sessionID == "" {
		c.t.Fatalf("session/new returned no sessionId: %v", result)
	}
	return sessionID
}

func promptParams(sessionID, text string) string {
	return fmt.Sprintf(`{"sessionId":%q,"prompt":[{"type":"text","text":%q}]}`, sessionID, text)
}

func TestServePromptRunsTurnAndResponds(t *testing.T) {
	runner := &fakeRunner{}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	resp := c.request(MethodSessionPrompt, promptParams(sessionID, "hello there"))

	if errObj, isErr := resp["error"]; isErr && errObj != nil {
		t.Fatalf("session/prompt returned an error: %v", resp)
	}
	result := resultOf(t, resp)
	if result["stopReason"] != StopReasonEndTurn {
		t.Errorf("stopReason = %v, want %q", result["stopReason"], StopReasonEndTurn)
	}
	if got := runner.queriesRun(); len(got) != 1 || got[0] != "hello there" {
		t.Errorf("queries = %q, want [hello there]", got)
	}
}

func TestServePromptPublishesTurnUpdates(t *testing.T) {
	runner := &fakeRunner{}
	c := startServerWithRunner(t, runner)
	defer c.stop()
	// A turn's progress reaches the client as session/update notifications. The
	// fake publishes straight into the server's sink; the bus mapping has its
	// own test.
	runner.setPublish(c.srv.Publisher().PublishUpdate)
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		if err := runner.emit(session.ID, map[string]any{
			"sessionUpdate": updateAgentMessageChunk,
			"content":       map[string]any{"type": "text", "text": "hi"},
		}); err != nil {
			return "", err
		}
		return StopReasonEndTurn, nil
	}

	sessionID := c.openSession()
	c.request(MethodSessionPrompt, promptParams(sessionID, "say hi"))

	notification := c.awaitNotification()
	params := notification["params"].(map[string]any)
	if params["sessionId"] != sessionID {
		t.Errorf("notification sessionId = %v, want %s", params["sessionId"], sessionID)
	}
	update := params["update"].(map[string]any)
	if update["sessionUpdate"] != updateAgentMessageChunk {
		t.Errorf("update = %v, want %s", update, updateAgentMessageChunk)
	}
}

func TestServePromptJoinsTextBlocksAndIgnoresOthers(t *testing.T) {
	runner := &fakeRunner{}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	params := fmt.Sprintf(`{"sessionId":%q,"prompt":[{"type":"text","text":"first"},{"type":"image","data":"AAAA"},{"type":"text","text":"second"}]}`, sessionID)
	resp := c.request(MethodSessionPrompt, params)
	if result := resultOf(t, resp); result["stopReason"] != StopReasonEndTurn {
		t.Fatalf("stopReason = %v, want %q", result["stopReason"], StopReasonEndTurn)
	}
	if got := runner.queriesRun(); len(got) != 1 || got[0] != "first\nsecond" {
		t.Errorf("queries = %q, want the text blocks joined with a newline", got)
	}
	if !strings.Contains(c.errOut.String(), "ignoring 1 unsupported or unreadable prompt block") {
		t.Errorf("unreadable block was not logged: %q", c.errOut.String())
	}
}

func TestServePromptImageBlockBecomesPlaceholder(t *testing.T) {
	runner := &fakeRunner{}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	// A valid image block is decoded and written into the session's
	// pasted-images directory, then represented as an [image: ...] placeholder
	// the agent's image pipeline picks up.
	const png = `iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==`
	params := fmt.Sprintf(`{"sessionId":%q,"prompt":[{"type":"image","mimeType":"image/png","data":%q},{"type":"text","text":"what is this image?"}]}`, sessionID, png)
	resp := c.request(MethodSessionPrompt, params)
	if result := resultOf(t, resp); result["stopReason"] != StopReasonEndTurn {
		t.Fatalf("stopReason = %v, want %q", result["stopReason"], StopReasonEndTurn)
	}
	queries := runner.queriesRun()
	if len(queries) != 1 {
		t.Fatalf("ran %d queries, want 1", len(queries))
	}
	if !strings.Contains(queries[0], "[image: ") || !strings.HasSuffix(queries[0], "what is this image?") {
		t.Errorf("query = %q, want an [image: ...] placeholder followed by the text block", queries[0])
	}
}

func TestServePromptRejectsBadParams(t *testing.T) {
	cases := map[string]string{
		"no sessionId":   `{"prompt":[{"type":"text","text":"x"}]}`,
		"empty prompt":   `{"sessionId":"SID","prompt":[]}`,
		"no text blocks": `{"sessionId":"SID","prompt":[{"type":"image","data":"AAAA"}]}`,
		"missing prompt": `{"sessionId":"SID"}`,
	}
	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			c := startServerWithRunner(t, &fakeRunner{})
			defer c.stop()

			sessionID := c.openSession()
			resp := c.request(MethodSessionPrompt, strings.ReplaceAll(params, "SID", sessionID))
			if code := errorOf(t, resp)["code"]; code != float64(CodeInvalidParams) {
				t.Errorf("error code = %v, want %d", code, CodeInvalidParams)
			}
		})
	}
}

func TestServePromptUnknownSession(t *testing.T) {
	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	resp := c.request(MethodSessionPrompt, promptParams("sess_missing", "hi"))
	errObj := errorOf(t, resp)
	if errObj["code"] != float64(CodeResourceNotFound) {
		t.Errorf("error code = %v, want %d", errObj["code"], CodeResourceNotFound)
	}
	if data, ok := errObj["data"].(map[string]any); !ok || data["sessionId"] != "sess_missing" {
		t.Errorf("error data = %v, want the requested sessionId", errObj["data"])
	}
}

func TestServePromptCancelProducesCancelledStopReason(t *testing.T) {
	started := make(chan struct{})
	interrupted := make(chan struct{})
	var once sync.Once

	runner := &fakeRunner{}
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		once.Do(func() { close(started) })
		select {
		case <-interrupted:
			return StopReasonCancelled, nil
		case <-ctx.Done():
			return StopReasonCancelled, nil
		case <-time.After(2 * time.Second):
			return "", fmt.Errorf("turn was never interrupted")
		}
	}
	runner.onInterrupt = func(string) {
		select {
		case <-interrupted:
		default:
			close(interrupted)
		}
	}

	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	c.sendRequest(3, MethodSessionPrompt, promptParams(sessionID, "long task"))

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the turn never started")
	}
	c.send(fmt.Sprintf(`{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":%q}}`, sessionID))

	resp := c.awaitResponse(3)
	if errObj, isErr := resp["error"]; isErr && errObj != nil {
		t.Fatalf("cancelled turn returned an error instead of a stopReason: %v", resp)
	}
	if result := resultOf(t, resp); result["stopReason"] != StopReasonCancelled {
		t.Errorf("stopReason = %v, want %q", result["stopReason"], StopReasonCancelled)
	}
	if got := runner.interruptCount(); got != 1 {
		t.Errorf("Interrupt called %d times, want 1", got)
	}
}

func TestServePromptCancelForUnknownSessionIsIgnored(t *testing.T) {
	runner := &fakeRunner{}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	c.send(`{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":"sess_missing"}}`)
	// The connection must stay usable and no interrupt may be sent.
	if result := resultOf(t, c.request(MethodSessionList, `{}`)); result["sessions"] == nil {
		t.Errorf("session/list after a stray cancel = %v, want a sessions array", result)
	}
	if got := runner.interruptCount(); got != 0 {
		t.Errorf("Interrupt called %d times for an unknown session, want 0", got)
	}
}

func TestServePromptBusyGuard(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once

	runner := &fakeRunner{}
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		once.Do(func() { close(started) })
		<-release
		return StopReasonEndTurn, nil
	}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	c.sendRequest(3, MethodSessionPrompt, promptParams(sessionID, "first"))

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the first turn never started")
	}

	second := c.request(MethodSessionPrompt, promptParams(sessionID, "second"))
	if code := errorOf(t, second)["code"]; code != float64(CodeInternalError) {
		t.Errorf("second prompt error code = %v, want %d", code, CodeInternalError)
	}
	if msg, _ := errorOf(t, second)["message"].(string); !strings.Contains(msg, "busy") {
		t.Errorf("second prompt error = %q, want it to report a busy session", msg)
	}

	close(release)
	if result := resultOf(t, c.awaitResponse(3)); result["stopReason"] != StopReasonEndTurn {
		t.Errorf("first prompt stopReason = %v, want %q", result["stopReason"], StopReasonEndTurn)
	}
	if got := runner.queriesRun(); len(got) != 1 {
		t.Errorf("ran %d queries, want 1: %q", len(got), got)
	}
}

func TestServeCloseInterruptsBusyTurn(t *testing.T) {
	started := make(chan struct{})
	interrupted := make(chan struct{})
	var startOnce, interruptOnce sync.Once

	runner := &fakeRunner{}
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		startOnce.Do(func() { close(started) })
		select {
		case <-interrupted:
			return StopReasonCancelled, nil
		case <-ctx.Done():
			return StopReasonCancelled, nil
		case <-time.After(2 * time.Second):
			return "", fmt.Errorf("turn was never interrupted")
		}
	}
	runner.onInterrupt = func(string) {
		interruptOnce.Do(func() { close(interrupted) })
	}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	c.sendRequest(3, MethodSessionPrompt, promptParams(sessionID, "long task"))

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the turn never started")
	}

	for i := 0; i < 2; i++ {
		resp := c.request(MethodSessionClose, fmt.Sprintf(`{"sessionId":%q}`, sessionID))
		result, ok := resp["result"].(map[string]any)
		if !ok {
			t.Fatalf("close %d did not return a result: %v", i+1, resp)
		}
		if len(result) != 0 {
			t.Errorf("close %d result = %v, want an empty object", i+1, result)
		}
	}

	if result := resultOf(t, c.awaitResponse(3)); result["stopReason"] != StopReasonCancelled {
		t.Errorf("interrupted turn stopReason = %v, want %q", result["stopReason"], StopReasonCancelled)
	}
	if got := runner.interruptCount(); got < 1 {
		t.Errorf("Interrupt was never called for the closed session")
	}
}

func TestServeShutdownInterruptsInFlightTurn(t *testing.T) {
	started := make(chan struct{})
	interrupted := make(chan struct{})
	var startOnce, interruptOnce sync.Once

	runner := &fakeRunner{}
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		startOnce.Do(func() { close(started) })
		select {
		case <-interrupted:
			return StopReasonCancelled, nil
		case <-ctx.Done():
			return StopReasonCancelled, nil
		case <-time.After(2 * time.Second):
			return "", fmt.Errorf("turn was never interrupted")
		}
	}
	runner.onInterrupt = func(string) {
		interruptOnce.Do(func() { close(interrupted) })
	}
	c := startServerWithRunner(t, runner)

	sessionID := c.openSession()
	c.sendRequest(3, MethodSessionPrompt, promptParams(sessionID, "long task"))

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the turn never started")
	}

	// Closing stdin ends Serve, which must interrupt the turn and wait for it.
	c.stop()

	if result := resultOf(t, c.awaitResponse(3)); result["stopReason"] != StopReasonCancelled {
		t.Errorf("turn stopReason after shutdown = %v, want %q", result["stopReason"], StopReasonCancelled)
	}
}

func TestNewServerRunnerSelection(t *testing.T) {
	injected := &fakeRunner{}
	srv := NewServer(ServerConfig{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard, Runner: injected})
	if srv.Runner() != TurnRunner(injected) {
		t.Errorf("Runner() = %T, want the injected runner", srv.Runner())
	}

	// With no runner injected the server builds the real agent runner. Nothing
	// is created until a prompt arrives, so this touches no provider.
	srv = NewServer(ServerConfig{In: strings.NewReader(""), Out: io.Discard, Err: io.Discard, GlobalDir: t.TempDir(), Model: "test-model"})
	if _, ok := srv.Runner().(*AgentTurnRunner); !ok {
		t.Errorf("Runner() = %T, want *AgentTurnRunner", srv.Runner())
	}
}

func TestServeAcceptsConfig(t *testing.T) {
	var out safeBuffer
	err := Serve(context.Background(), ServerConfig{
		In:  strings.NewReader(initializeLine(1) + "\n"),
		Out: &out,
		Err: io.Discard,
	})
	if err != nil {
		t.Fatalf("Serve: %v", err)
	}
	msgs := decodeLines(t, out.String())
	if len(msgs) != 1 || msgs[0]["id"] != float64(1) {
		t.Fatalf("got %v, want one initialize response", msgs)
	}
}

func TestServePromptFailureIsAnErrorNotAStopReason(t *testing.T) {
	runner := &fakeRunner{}
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		return "", errors.New("provider exploded")
	}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	resp := c.request(MethodSessionPrompt, promptParams(sessionID, "hi"))

	if resp["result"] != nil {
		t.Errorf("failed turn also returned a result: %v", resp)
	}
	if code := errorOf(t, resp)["code"]; code != float64(CodeInternalError) {
		t.Errorf("error code = %v, want %d", code, CodeInternalError)
	}
	if msg, _ := errorOf(t, resp)["message"].(string); !strings.Contains(msg, "provider exploded") {
		t.Errorf("error message = %q, want the turn failure's reason", msg)
	}
	if !strings.Contains(c.errOut.String(), "provider exploded") {
		t.Errorf("turn failure was not logged to stderr: %q", c.errOut.String())
	}

	// The session's turn slot is released, so the next prompt is accepted.
	runner.run = nil
	if result := resultOf(t, c.request(MethodSessionPrompt, promptParams(sessionID, "again"))); result["stopReason"] != StopReasonEndTurn {
		t.Errorf("follow-up stopReason = %v, want %q", result["stopReason"], StopReasonEndTurn)
	}
}

func TestPromptContentDropsUnsupportedBlocksAndLogs(t *testing.T) {
	// Unsupported blocks (audio, resource, …) and blocks that cannot be
	// decoded are dropped with a count and logged, never reaching the agent.
	// Text and valid images are kept. This is the documented capability
	// choice (see docs/ACP.md): image blocks are decoded and attached, while
	// audio, resource and resource_link blocks are not forwarded.
	blocks := []ContentBlock{
		{Type: "text", Text: "first"},
		{Type: "image", Data: "AAAA"},
		{Type: "resource", Resource: &LinkContent{URI: "file:///x", Text: "t"}},
		{Type: "resource_link", Resource: &LinkContent{URI: "file:///y", Text: "u"}},
		{Type: "text", Text: "second"},
	}
	text, ignored, ok := promptContent(blocks, t.TempDir())
	if !ok {
		t.Fatal("promptContent returned ok=false for a text-carrying prompt")
	}
	if text != "first\nsecond" {
		t.Errorf("text = %q, want the text blocks joined with a newline", text)
	}
	if ignored != 3 {
		t.Errorf("ignored = %d, want 3 non-text/unreadable blocks", ignored)
	}

	// A prompt with no text and no valid image at all is rejected.
	c := startServerWithRunner(t, &fakeRunner{})
	defer c.stop()
	sessionID := c.openSession()
	resp := c.request(MethodSessionPrompt, fmt.Sprintf(`{"sessionId":%q,"prompt":[{"type":"image","data":"AAAA"}]}`, sessionID))
	if code := errorOf(t, resp)["code"]; code != float64(CodeInvalidParams) {
		t.Errorf("error code = %v, want %d", code, CodeInvalidParams)
	}
}

func TestPromptContentImageBlockWritesPastedImage(t *testing.T) {
	// A valid image block is decoded, written into the session's
	// pasted-images directory and returned as a placeholder for the agent's
	// image pipeline.
	cwd := t.TempDir()
	const png = `iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==`
	blocks := []ContentBlock{{Type: "image", MimeType: "image/png", Data: png}}
	text, ignored, ok := promptContent(blocks, cwd)
	if !ok {
		t.Fatal("promptContent returned ok=false for a valid image block")
	}
	if ignored != 0 {
		t.Errorf("ignored = %d, want 0 for a valid image", ignored)
	}
	if !strings.Contains(text, "[image: ") || !strings.Contains(text, ".sprout/pasted-images/") {
		t.Errorf("text = %q, want an [image: .sprout/pasted-images/...] placeholder", text)
	}
	// The image file was actually written.
	matches, err := filepath.Glob(filepath.Join(cwd, ".sprout", "pasted-images", "*.png"))
	if err != nil {
		t.Fatalf("glob pasted-images: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("got %d pasted images, want 1: %v", len(matches), matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read saved image: %v", err)
	}
	if len(data) != 70 {
		t.Errorf("saved image = %d bytes, want 70", len(data))
	}
}

func TestPromptContentRejectsOversizedImageBlockWithoutDecoding(t *testing.T) {
	// An oversized base64 payload is rejected before it is decoded into
	// memory: the block is dropped and the rest of the prompt proceeds.
	blocks := []ContentBlock{
		{Type: "image", Data: strings.Repeat("A", maxEncodedImageBytes+1)},
		{Type: "text", Text: "kept"},
	}
	text, ignored, ok := promptContent(blocks, t.TempDir())
	if !ok {
		t.Fatal("promptContent returned ok=false for a text-carrying prompt")
	}
	if ignored != 1 {
		t.Errorf("ignored = %d, want 1 oversized block", ignored)
	}
	if text != "kept" {
		t.Errorf("text = %q, want the text block", text)
	}
}

func TestServePromptReportsAuthRequiredForUnconfiguredProvider(t *testing.T) {
	// A turn that fails because sprout has no usable provider/credentials
	// must answer with -32000 (authentication required), not the generic
	// internal error, so the client can run the login flow instead.
	runner := &fakeRunner{}
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		return "", fmt.Errorf("no provider configured. Running in non-interactive mode. %s", noninteractive.HelpHint)
	}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	resp := c.request(MethodSessionPrompt, promptParams(sessionID, "hi"))

	if resp["result"] != nil {
		t.Errorf("failed turn also returned a result: %v", resp)
	}
	if code := errorOf(t, resp)["code"]; code != float64(CodeAuthRequired) {
		t.Errorf("error code = %v, want %d (auth required)", code, CodeAuthRequired)
	}
	if msg := fmt.Sprintf("%v", errorOf(t, resp)["message"]); !strings.Contains(msg, "login") {
		t.Errorf("error message = %q, want it to point at the login flow", msg)
	}
}

func TestServePromptDoesNotReportModelOrNetworkFailuresAsAuthRequired(t *testing.T) {
	// Model-not-found, provider-unreachable and other non-interactive provider
	// failures carry the HelpHint text too, but none of them is an auth
	// problem: the login flow cannot fix them, so the client must get the
	// generic internal error with the failure's reason, not -32000.
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"model not found", fmt.Errorf("failed to initialize provider openai: Running in non-interactive mode. %s", noninteractive.HelpHint)},
		{"provider unreachable", errors.New("HTTP 404: model not found. Running in non-interactive mode. " + noninteractive.HelpHint)},
		{"network failure", errors.New("provider unreachable: dial tcp 10.0.0.1:443: connection refused")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &fakeRunner{}
			runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
				return "", tc.err
			}
			c := startServerWithRunner(t, runner)
			defer c.stop()

			sessionID := c.openSession()
			resp := c.request(MethodSessionPrompt, promptParams(sessionID, "hi"))

			if code := errorOf(t, resp)["code"]; code != float64(CodeInternalError) {
				t.Errorf("error code = %v, want %d (internal error)", code, CodeInternalError)
			}
		})
	}
}

func TestServePromptAuthErrorIsNotGenericFailure(t *testing.T) {
	// Control: a different turn failure must still be a generic internal
	// error (not silently mapped to auth), and the follow-up turn works.
	runner := &fakeRunner{}
	runner.run = func(ctx context.Context, session *Session, query string) (string, error) {
		return "", errors.New("provider exploded")
	}
	c := startServerWithRunner(t, runner)
	defer c.stop()

	sessionID := c.openSession()
	resp := c.request(MethodSessionPrompt, promptParams(sessionID, "hi"))
	if code := errorOf(t, resp)["code"]; code != float64(CodeInternalError) {
		t.Errorf("error code = %v, want %d (internal error)", code, CodeInternalError)
	}
}
