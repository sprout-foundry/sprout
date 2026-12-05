package acp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestWriterReaderRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriterWithLogger(&buf, nil)

	sent, err := NewResponse(json.RawMessage(`7`), SessionNewResult{SessionID: "sess_abc"})
	if err != nil {
		t.Fatalf("NewResponse: %v", err)
	}
	if err := w.WriteMessage(sent); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}

	wire := buf.String()
	if strings.Count(wire, "\n") != 1 || !strings.HasSuffix(wire, "\n") {
		t.Fatalf("expected exactly one newline-terminated line, got %q", wire)
	}

	got, err := NewReader(strings.NewReader(wire)).ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if got.JSONRPC != JSONRPCVersion {
		t.Errorf("jsonrpc = %q, want %q", got.JSONRPC, JSONRPCVersion)
	}
	if string(got.ID) != "7" {
		t.Errorf("id = %s, want 7", got.ID)
	}
	if got.Method != "" {
		t.Errorf("method = %q, want empty on a response", got.Method)
	}
	if !got.IsResponse() {
		t.Errorf("IsResponse() = false, want true")
	}
	var result SessionNewResult
	if err := json.Unmarshal(got.Result, &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.SessionID != "sess_abc" {
		t.Errorf("sessionId = %q, want sess_abc", result.SessionID)
	}
}

func TestRoundTripPreservesStringID(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriterWithLogger(&buf, nil)
	msg, err := NewResponse(json.RawMessage(`"client-1"`), struct{}{})
	if err != nil {
		t.Fatalf("NewResponse: %v", err)
	}
	if err := w.WriteMessage(msg); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}
	got, err := NewReader(&buf).ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if string(got.ID) != `"client-1"` {
		t.Errorf("id = %s, want %q", got.ID, `"client-1"`)
	}
}

func TestNotificationRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriterWithLogger(&buf, nil)
	note, err := NewNotification(NotificationSessionUpdate, SessionUpdateParams{
		SessionID: "sess_1",
		Update:    map[string]any{"sessionUpdate": "agent_message_chunk"},
	})
	if err != nil {
		t.Fatalf("NewNotification: %v", err)
	}
	if err := w.WriteMessage(note); err != nil {
		t.Fatalf("WriteMessage: %v", err)
	}

	got, err := NewReader(&buf).ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if got.Method != NotificationSessionUpdate {
		t.Errorf("method = %q, want %q", got.Method, NotificationSessionUpdate)
	}
	if !got.IsNotification() {
		t.Errorf("IsNotification() = false, want true")
	}
	if got.IsResponse() {
		t.Errorf("IsResponse() = true for a notification")
	}
	var params SessionUpdateParams
	if err := json.Unmarshal(got.Params, &params); err != nil {
		t.Fatalf("decode params: %v", err)
	}
	if params.SessionID != "sess_1" {
		t.Errorf("sessionId = %q, want sess_1", params.SessionID)
	}
}

func TestWriterRejectsEmbeddedNewline(t *testing.T) {
	var buf bytes.Buffer
	var logs []string
	w := NewWriterWithLogger(&buf, func(format string, args ...any) {
		logs = append(logs, format)
	})
	err := w.WriteLine([]byte("{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":\"a\nb\"}"))
	if err == nil {
		t.Fatal("expected an error for an embedded newline")
	}
	if buf.Len() != 0 {
		t.Errorf("wrote %q despite the framing error", buf.String())
	}
	if len(logs) == 0 {
		t.Error("framing error was not logged")
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("pipe closed") }

func TestWriterReportsWriteFailure(t *testing.T) {
	var logs []string
	w := NewWriterWithLogger(failingWriter{}, func(format string, args ...any) {
		logs = append(logs, format)
	})
	msg, err := NewResponse(json.RawMessage(`1`), struct{}{})
	if err != nil {
		t.Fatalf("NewResponse: %v", err)
	}
	if err := w.WriteMessage(msg); err == nil {
		t.Fatal("expected the write failure to be returned")
	}
	if len(logs) == 0 {
		t.Error("write failure was not logged")
	}
}

func TestReaderSkipsBlankLines(t *testing.T) {
	in := "\n\n" + `{"jsonrpc":"2.0","id":1,"method":"initialize"}` + "\n\n"
	r := NewReader(strings.NewReader(in))
	msg, err := r.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if msg.Method != MethodInitialize {
		t.Errorf("method = %q, want %q", msg.Method, MethodInitialize)
	}
	if _, err := r.ReadMessage(); !errors.Is(err, io.EOF) {
		t.Errorf("second read error = %v, want io.EOF", err)
	}
}

func TestReaderParseError(t *testing.T) {
	cases := map[string]string{
		"not json":        "{not json}",
		"missing version": `{"id":1,"method":"initialize"}`,
		"wrong version":   `{"jsonrpc":"1.0","id":1,"method":"initialize"}`,
	}
	for name, line := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := NewReader(strings.NewReader(line + "\n")).ReadMessage()
			var parseErr *ParseError
			if !errors.As(err, &parseErr) {
				t.Fatalf("error = %v, want *ParseError", err)
			}
		})
	}
}

func TestReaderEOF(t *testing.T) {
	if _, err := NewReader(strings.NewReader("")).ReadMessage(); !errors.Is(err, io.EOF) {
		t.Fatalf("error = %v, want io.EOF", err)
	}
}

func TestErrorResponseUsesNullID(t *testing.T) {
	msg := NewErrorResponse(nil, CodeParseError, "Parse error", nil)
	line, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !bytes.Contains(line, []byte(`"id":null`)) {
		t.Errorf("encoded error response = %s, want a null id", line)
	}
	if bytes.Contains(line, []byte(`"result"`)) {
		t.Errorf("encoded error response = %s, must not carry a result", line)
	}
	if msg.Error == nil || msg.Error.Code != CodeParseError {
		t.Errorf("error = %+v, want code %d", msg.Error, CodeParseError)
	}
}

func TestPendingCorrelation(t *testing.T) {
	pending := NewPending()
	ch, err := pending.Register(json.RawMessage(`42`))
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if _, err := pending.Register(json.RawMessage(`42`)); !errors.Is(err, ErrDuplicateRequestID) {
		t.Fatalf("duplicate Register error = %v, want ErrDuplicateRequestID", err)
	}

	if pending.Resolve(&Message{ID: json.RawMessage(`99`)}) {
		t.Error("Resolve returned true for an unknown id")
	}
	if !pending.Resolve(&Message{ID: json.RawMessage(`42`), Result: json.RawMessage(`{}`)}) {
		t.Fatal("Resolve returned false for a pending id")
	}
	got := <-ch
	if string(got.ID) != "42" {
		t.Errorf("resolved id = %s, want 42", got.ID)
	}

	pending.Forget(json.RawMessage(`42`))
	if pending.Resolve(&Message{ID: json.RawMessage(`42`)}) {
		t.Error("Resolve returned true after Forget")
	}
}
