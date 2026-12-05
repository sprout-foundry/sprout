package acp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// safeBuffer is an io.Writer that tolerates the publisher goroutine writing
// while the test reads.
type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// logSink records diagnostics without racing the publisher goroutine.
type logSink struct {
	mu    sync.Mutex
	lines []string
}

func (l *logSink) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *logSink) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.lines, "\n")
}

func (l *logSink) contains(substr string) bool {
	return strings.Contains(l.String(), substr)
}

// decodeLines parses every newline-delimited message the server wrote. It is
// also the stdout-purity assertion: a single byte that is not part of a valid
// JSON-RPC 2.0 message fails the test.
func decodeLines(t *testing.T, out string) []map[string]any {
	t.Helper()
	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		return nil
	}
	lines := strings.Split(trimmed, "\n")
	msgs := make([]map[string]any, 0, len(lines))
	for i, line := range lines {
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("stdout line %d is not JSON: %q: %v", i+1, line, err)
		}
		if msg["jsonrpc"] != JSONRPCVersion {
			t.Fatalf("stdout line %d is not JSON-RPC 2.0: %q", i+1, line)
		}
		if msg["method"] == nil && msg["result"] == nil && msg["error"] == nil {
			t.Fatalf("stdout line %d is neither a request, notification, nor response: %q", i+1, line)
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

// serveLines feeds lines to a fresh server and returns what it wrote to stdout
// and stderr.
func serveLines(t *testing.T, lines ...string) ([]map[string]any, string) {
	t.Helper()
	var out, errOut safeBuffer
	srv := NewServer(ServerConfig{In: strings.NewReader(strings.Join(lines, "\n") + "\n"), Out: &out, Err: &errOut})
	if err := srv.Serve(context.Background()); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	return decodeLines(t, out.String()), errOut.String()
}

// testClient drives a running server through an in-memory stdin so tests can
// react to a response (a session id) before sending the next request.
type testClient struct {
	t       *testing.T
	srv     *Server
	inW     *io.PipeWriter
	out     safeBuffer
	errOut  safeBuffer
	done    chan error
	nextID  int
	stopped bool
}

func startServer(t *testing.T) *testClient {
	t.Helper()
	inR, inW := io.Pipe()
	c := &testClient{t: t, inW: inW, done: make(chan error, 1)}
	c.srv = NewServer(ServerConfig{In: inR, Out: &c.out, Err: &c.errOut})
	go func() { c.done <- c.srv.Serve(context.Background()) }()
	return c
}

func (c *testClient) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.inW, line+"\n"); err != nil {
		c.t.Fatalf("write to stdin: %v", err)
	}
}

// request sends a method call with the next id and returns the response.
func (c *testClient) request(method, params string) map[string]any {
	c.t.Helper()
	c.nextID++
	line := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`, c.nextID, method, params)
	c.send(line)
	return c.awaitResponse(c.nextID)
}

func (c *testClient) awaitResponse(id int) map[string]any {
	c.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		for _, msg := range decodeLines(c.t, c.out.String()) {
			if msg["id"] == float64(id) && (msg["result"] != nil || msg["error"] != nil) {
				return msg
			}
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("timed out waiting for the response to id %d: %s", id, c.out.String())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// awaitNotification returns the first `session/update` notification.
func (c *testClient) awaitNotification() map[string]any {
	c.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		for _, msg := range decodeLines(c.t, c.out.String()) {
			if msg["method"] == NotificationSessionUpdate {
				return msg
			}
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("timed out waiting for a session/update notification: %s", c.out.String())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// stop closes stdin and waits for Serve to return. It is idempotent so tests
// can call it explicitly and still defer it.
func (c *testClient) stop() {
	c.t.Helper()
	if c.stopped {
		return
	}
	c.stopped = true
	if err := c.inW.Close(); err != nil {
		c.t.Fatalf("close stdin: %v", err)
	}
	select {
	case err := <-c.done:
		if err != nil {
			c.t.Fatalf("Serve: %v", err)
		}
	case <-time.After(2 * time.Second):
		c.t.Fatal("Serve did not return after stdin closed")
	}
}

func initializeLine(id int) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{"fs":{"readTextFile":true}},"clientInfo":{"name":"zed","title":"Zed","version":"0.200.0"}}}`, id)
}

func resultOf(t *testing.T, msg map[string]any) map[string]any {
	t.Helper()
	result, ok := msg["result"].(map[string]any)
	if !ok {
		t.Fatalf("message has no result object: %v", msg)
	}
	return result
}

func errorOf(t *testing.T, msg map[string]any) map[string]any {
	t.Helper()
	errObj, ok := msg["error"].(map[string]any)
	if !ok {
		t.Fatalf("message has no error object: %v", msg)
	}
	return errObj
}
