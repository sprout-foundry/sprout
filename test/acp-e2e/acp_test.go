//go:build unix

// Package acpe2e drives the real `sprout agent --acp --mock-llm` binary over
// stdio and asserts the ACP v1.0 protocol stream: initialize, session/new,
// session/prompt, and the session/update notifications the agent emits.
//
// It is opt-in like the CLI e2e suite (SPROUT_ACP_E2E=1) because it launches
// the binary and drives a real agent loop. The agent's own unit tests cover
// the mapping itself; this driver's one leg — a write tool call producing a
// diff notification — is the whole-path check that a file change reaches the
// client as an update.
package acpe2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	binOnce sync.Once
	binPath string
	binErr  error
)

// sproutBinary builds the binary under test once per run.
func sproutBinary(t *testing.T) string {
	t.Helper()
	if os.Getenv("SPROUT_ACP_E2E") != "1" {
		t.Skip("ACP end-to-end tests are opt-in: SPROUT_ACP_E2E=1")
	}
	if p := os.Getenv("SPROUT_E2E_BIN"); p != "" {
		return p
	}
	binOnce.Do(func() {
		dir, err := os.MkdirTemp("", "sprout-acp-e2e-bin")
		if err != nil {
			binErr = err
			return
		}
		binPath = filepath.Join(dir, "sprout")
		cmd := exec.Command("go", "build", "-tags", "grammar_blobs_external", "-o", binPath, ".") //nolint:gosec // G204: builds this repository
		cmd.Dir = filepath.Join("..", "..")
		if out, err := cmd.CombinedOutput(); err != nil {
			binErr = fmt.Errorf("go build: %w\n%s", err, out)
		}
	})
	if binErr != nil {
		t.Fatal(binErr)
	}
	return binPath
}

// acpSession is one running ACP server under test.
type acpSession struct {
	t       *testing.T
	cmd     *exec.Cmd
	in      io.WriteCloser
	msgs    *bufio.Reader
	next    int
	updates []map[string]any
}

// start launches the binary in an isolated home and project folder.
func start(t *testing.T, replies ...string) *acpSession {
	t.Helper()
	bin := sproutBinary(t)
	home := t.TempDir()
	work := t.TempDir()
	cmd := exec.Command(bin, "agent", "--acp", "--mock-llm", "--no-connection-check", "--no-daemon") //nolint:gosec // G204: the binary under test
	cmd.Dir = work
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"XDG_STATE_HOME="+filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME="+filepath.Join(home, ".cache"),
		// The OS keychain under a temp HOME has no login keychain; macOS
		// answers a lookup with a "Keychain Not Found" dialog.
		"SPROUT_CREDENTIAL_BACKEND=file",
		"SPROUT_CONFIG="+filepath.Join(home, ".sprout"),
		"SPROUT_NO_UPDATE_CHECK=1",
		"SPROUT_DAEMON_AGENT=0",
		"SPROUT_MOCK_LLM_QUEUE="+strings.Join(replies, "\n---MOCK-LIGHTWEIGHT-TURN---\n"),
		"TERM=xterm-256color",
		"NO_COLOR=1",
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sprout agent --acp: %v", err)
	}
	s := &acpSession{t: t, cmd: cmd, in: stdin, msgs: bufio.NewReader(stdout)}
	t.Cleanup(func() {
		_ = s.in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return s
}

// call sends a request and returns its response, recording every
// session/update notification that arrived while waiting.
func (s *acpSession) call(method, params string) map[string]any {
	s.t.Helper()
	s.next++
	id := s.next
	line := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`, id, method, params)
	if _, err := fmt.Fprintln(s.in, line); err != nil {
		s.t.Fatalf("send %s: %v", method, err)
	}
	deadline := time.Now().Add(90 * time.Second)
	for {
		msg, err := s.readMessage()
		if err != nil {
			s.t.Fatalf("read response to %s: %v", method, err)
		}
		if msg["method"] == "session/update" {
			if params, _ := msg["params"].(map[string]any); params != nil {
				if update, _ := params["update"].(map[string]any); update != nil {
					s.updates = append(s.updates, update)
				}
			}
			continue
		}
		if msg["id"] == float64(id) {
			return msg
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("timed out waiting for the answer to %s: %v", method, msg)
		}
	}
}

// readMessage returns the next protocol message, skipping blank lines.
func (s *acpSession) readMessage() (map[string]any, error) {
	for {
		raw, err := s.msgs.ReadBytes('\n')
		if err != nil {
			return nil, err
		}
		line := strings.TrimSpace(string(raw))
		if line == "" {
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return nil, fmt.Errorf("stdout line %q: %w", line, err)
		}
		return msg, nil
	}
}

// toolCall is a queued mock reply that calls one tool, in the fenced JSON
// form the agent loop's fallback parser recovers.
func toolCall(prose, name, argsJSON string) string {
	esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(argsJSON)
	return prose + "\n```json\n{\"tool_calls\":[{\"type\":\"function\",\"function\":{\"name\":\"" + name + "\",\"arguments\":\"" + esc + "\"}}]}\n```"
}

func resultOf(t *testing.T, msg map[string]any) map[string]any {
	t.Helper()
	result, _ := msg["result"].(map[string]any)
	if result == nil {
		t.Fatalf("message has no result: %v", msg)
	}
	return result
}

// The ACP driver's diff leg: a real turn with a real write tool call drives a
// file change, and the resulting diff notification reaches the client.
func TestACP_DiffUpdateEmittedForFileWrite(t *testing.T) {
	target := "diff-leg-target.txt"
	s := start(t,
		toolCall("Writing a file.", "write_file", `{"path":"`+target+`","content":"hello from the ACP diff leg"}`),
		"Done.",
	)

	if result := resultOf(t, s.call("initialize", `{"protocolVersion":1}`)); result["protocolVersion"] == nil {
		t.Fatalf("initialize returned no result: %v", result)
	}
	sessionRes := resultOf(t, s.call("session/new", fmt.Sprintf(`{"cwd":%q}`, s.cmd.Dir)))
	sessionID, _ := sessionRes["sessionId"].(string)
	if sessionID == "" {
		t.Fatalf("session/new returned no sessionId: %v", sessionRes)
	}
	promptRes := s.call("session/prompt", fmt.Sprintf(`{"sessionId":%q,"prompt":[{"type":"text","text":"write a file"}]}`, sessionID))
	if errObj, ok := promptRes["error"].(map[string]any); ok {
		t.Fatalf("session/prompt returned an error: %v", errObj)
	}
	result := resultOf(t, promptRes)
	if result["stopReason"] != "end_turn" {
		t.Fatalf("stopReason = %v, want end_turn (prompt result: %v)", result["stopReason"], promptRes)
	}

	// The file actually landed on disk.
	if _, err := os.Stat(filepath.Join(s.cmd.Dir, target)); err != nil {
		t.Fatalf("write_file did not create %s: %v", target, err)
	}

	// The client saw the change as a diff notification, with the path and action.
	var diff map[string]any
	for _, upd := range s.updates {
		if upd["sessionUpdate"] == "diff" {
			diff = upd
			break
		}
	}
	if diff == nil {
		t.Fatalf("client never saw a diff session/update.\nseen updates: %v", s.updates)
	}
	if diff["action"] != "write" {
		t.Errorf("diff action = %v, want write", diff["action"])
	}
	p, _ := diff["path"].(string)
	if !strings.Contains(p, target) {
		t.Errorf("diff path = %v, want it to contain %q", diff["path"], target)
	}
}

// The ACP driver's plan leg: a real turn with a real todo_write tool call
// drives a todo_update event, and the client sees it as a plan update with
// one entry per item.
func TestACP_PlanUpdateEmittedForTodoWrite(t *testing.T) {
	target := `[{"content":"write the tests","status":"in_progress","priority":"high"},{"content":"verify","status":"pending"}]`
	s := start(t,
		toolCall("Writing the plan.", "todo_write", `{"todos":`+target+`}`),
		"Done.",
	)

	if result := resultOf(t, s.call("initialize", `{"protocolVersion":1}`)); result["protocolVersion"] == nil {
		t.Fatalf("initialize returned no result: %v", result)
	}
	sessionRes := resultOf(t, s.call("session/new", fmt.Sprintf(`{"cwd":%q}`, s.cmd.Dir)))
	sessionID, _ := sessionRes["sessionId"].(string)
	if sessionID == "" {
		t.Fatalf("session/new returned no sessionId: %v", sessionRes)
	}
	promptRes := s.call("session/prompt", fmt.Sprintf(`{"sessionId":%q,"prompt":[{"type":"text","text":"write a plan"}]}`, sessionID))
	if errObj, ok := promptRes["error"].(map[string]any); ok {
		t.Fatalf("session/prompt returned an error: %v", errObj)
	}
	result := resultOf(t, promptRes)
	if result["stopReason"] != "end_turn" {
		t.Fatalf("stopReason = %v, want end_turn (prompt result: %v)", result["stopReason"], promptRes)
	}

	// The client saw the todo list as a plan update.
	var plan map[string]any
	for _, upd := range s.updates {
		if upd["sessionUpdate"] == "plan" {
			plan = upd
			break
		}
	}
	if plan == nil {
		t.Fatalf("client never saw a plan session/update.\nseen updates: %v", s.updates)
	}
	entries, _ := plan["entries"].([]any)
	if len(entries) != 2 {
		t.Fatalf("plan entries = %v, want 2 entries", plan["entries"])
	}
	first, _ := entries[0].(map[string]any)
	if first["content"] != "write the tests" || first["status"] != "in_progress" || first["priority"] != "high" {
		t.Errorf("plan entry 0 = %v, want write the tests / in_progress / high", first)
	}
	second, _ := entries[1].(map[string]any)
	if second["content"] != "verify" || second["status"] != "pending" {
		t.Errorf("plan entry 1 = %v, want verify / pending", second)
	}
}
