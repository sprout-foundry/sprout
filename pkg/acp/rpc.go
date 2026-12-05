// Package acp implements the agent side of the Agent Client Protocol (ACP v1)
// over stdio.
//
// stdout is the protocol channel: nothing but newline-delimited JSON-RPC 2.0
// messages may be written there. Diagnostics go to stderr.
package acp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
)

// JSONRPCVersion is the only JSON-RPC version ACP uses.
const JSONRPCVersion = "2.0"

// maxMessageBytes bounds a single inbound line. ACP messages are one line of
// JSON; anything larger than this is a broken client, not a prompt.
const maxMessageBytes = 8 << 20

// Error is a JSON-RPC 2.0 error object.
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("json-rpc error %d: %s", e.Code, e.Message)
}

// Message is any JSON-RPC envelope: request, notification, response, or error.
//
// ID is kept raw so the id the client sent (number or string) is echoed back
// byte-for-byte; ACP clients reject a response whose id changed type.
type Message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *Error          `json:"error,omitempty"`
}

// Request is the request view of a Message.
type Request struct {
	ID     json.RawMessage
	Method string
	Params json.RawMessage
}

// AsRequest returns the request view of m.
func (m *Message) AsRequest() Request {
	return Request{ID: m.ID, Method: m.Method, Params: m.Params}
}

// IsResponse reports whether m answers an earlier outbound request.
func (m *Message) IsResponse() bool {
	return m.Method == "" && (m.Result != nil || m.Error != nil)
}

// IsNotification reports whether m is a notification (a method call with no id).
func (m *Message) IsNotification() bool {
	return m.Method != "" && len(m.ID) == 0
}

// ParseError reports a line that was not a JSON-RPC message. The id of the
// offending line is unknown, so the caller must answer with a null id.
type ParseError struct {
	Err error
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("parse JSON-RPC message: %v", e.Err)
}

func (e *ParseError) Unwrap() error { return e.Err }

// Reader decodes newline-delimited JSON-RPC messages.
type Reader struct {
	scanner *bufio.Scanner
}

// NewReader reads one message per line from r.
func NewReader(r io.Reader) *Reader {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), maxMessageBytes)
	return &Reader{scanner: sc}
}

// ReadMessage returns the next message. Blank lines are skipped: they carry no
// JSON-RPC meaning and some clients emit them between messages. Invalid JSON
// yields a *ParseError; a closed stream yields io.EOF.
func (r *Reader) ReadMessage() (*Message, error) {
	for r.scanner.Scan() {
		line := bytes.TrimSpace(r.scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var msg Message
		if err := json.Unmarshal(line, &msg); err != nil {
			return nil, &ParseError{Err: err}
		}
		if msg.JSONRPC != JSONRPCVersion {
			return nil, &ParseError{Err: fmt.Errorf("unsupported jsonrpc version %q", msg.JSONRPC)}
		}
		return &msg, nil
	}
	if err := r.scanner.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			// The scanner cannot resynchronise after an oversized line, so this
			// is fatal rather than a per-message parse error.
			return nil, fmt.Errorf("message exceeds %d bytes: %w", maxMessageBytes, err)
		}
		return nil, err
	}
	return nil, io.EOF
}

// Writer serialises outbound messages onto the protocol stream. Writes are
// mutex-protected so notification publishers and request handlers can share
// one stdout.
type Writer struct {
	mu   sync.Mutex
	w    io.Writer
	logf func(format string, args ...any)
}

// NewWriter writes messages to w and reports write failures on stderr.
func NewWriter(w io.Writer) *Writer {
	return NewWriterWithLogger(w, func(format string, args ...any) {
		_, _ = fmt.Fprintf(os.Stderr, "acp: "+format+"\n", args...)
	})
}

// NewWriterWithLogger is NewWriter with a caller-supplied diagnostics sink.
func NewWriterWithLogger(w io.Writer, logf func(format string, args ...any)) *Writer {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Writer{w: w, logf: logf}
}

// WriteMessage encodes msg as one line and writes it.
//
// A failure is returned and also logged: the publisher goroutine has no caller
// to return it to, and a silent write failure would strand the client.
func (w *Writer) WriteMessage(msg *Message) error {
	if msg.JSONRPC == "" {
		msg.JSONRPC = JSONRPCVersion
	}
	line, err := json.Marshal(msg)
	if err != nil {
		w.logf("encode message: %v", err)
		return fmt.Errorf("encode message: %w", err)
	}
	return w.WriteLine(line)
}

// WriteLine writes already-encoded JSON as one newline-terminated line.
func (w *Writer) WriteLine(line []byte) error {
	if bytes.ContainsAny(line, "\n\r") {
		err := errors.New("message contains an embedded newline")
		w.logf("%v", err)
		return err
	}
	buf := make([]byte, 0, len(line)+1)
	buf = append(buf, line...)
	buf = append(buf, '\n')

	w.mu.Lock()
	defer w.mu.Unlock()
	if _, err := w.w.Write(buf); err != nil {
		w.logf("write to protocol stream: %v", err)
		return fmt.Errorf("write to protocol stream: %w", err)
	}
	return nil
}

// NewResponse builds a success response for id.
func NewResponse(id json.RawMessage, result any) (*Message, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("encode result: %w", err)
	}
	return &Message{JSONRPC: JSONRPCVersion, ID: responseID(id), Result: raw}, nil
}

// NewErrorResponse builds an error response for id. A nil id encodes as null,
// which is what JSON-RPC requires when the request could not be parsed.
func NewErrorResponse(id json.RawMessage, code int, message string, data any) *Message {
	return &Message{
		JSONRPC: JSONRPCVersion,
		ID:      responseID(id),
		Error:   &Error{Code: code, Message: message, Data: data},
	}
}

// NewNotification builds a notification (a method call with no id).
func NewNotification(method string, params any) (*Message, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode %s params: %w", method, err)
	}
	return &Message{JSONRPC: JSONRPCVersion, Method: method, Params: raw}, nil
}

func responseID(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return json.RawMessage("null")
	}
	return id
}

// Pending correlates outbound requests with the responses that answer them.
type Pending struct {
	mu      sync.Mutex
	waiters map[string]chan *Message
}

// NewPending returns an empty correlation table.
func NewPending() *Pending {
	return &Pending{waiters: make(map[string]chan *Message)}
}

// ErrDuplicateRequestID is returned when an id is already in flight.
var ErrDuplicateRequestID = errors.New("acp: request id already pending")

// Register reserves a buffered channel for the response to id. The channel
// receives exactly one message; Resolve drops it if nobody is waiting.
func (p *Pending) Register(id json.RawMessage) (<-chan *Message, error) {
	key := string(id)
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, exists := p.waiters[key]; exists {
		return nil, fmt.Errorf("%w: %s", ErrDuplicateRequestID, key)
	}
	ch := make(chan *Message, 1)
	p.waiters[key] = ch
	return ch, nil
}

// Forget drops the waiter for id, if any.
func (p *Pending) Forget(id json.RawMessage) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.waiters, string(id))
}

// Resolve hands msg to the waiter for its id and reports whether one existed.
func (p *Pending) Resolve(msg *Message) bool {
	key := string(msg.ID)
	p.mu.Lock()
	ch, ok := p.waiters[key]
	if ok {
		delete(p.waiters, key)
	}
	p.mu.Unlock()
	if !ok {
		return false
	}
	ch <- msg
	return true
}
