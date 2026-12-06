package acp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func newTestPublisher(t *testing.T, buf *safeBuffer, logs *logSink, opts ...PublisherOption) (*Publisher, *Manager, string) {
	t.Helper()
	sessions := NewSessionManager()
	sess, err := sessions.CreateSession(t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	writer := NewWriterWithLogger(buf, logs.logf)
	options := append([]PublisherOption{WithPublisherLogger(logs.logf)}, opts...)
	return NewPublisher(writer, sessions, options...), sessions, sess.ID
}

func TestPublisherDropsWhenBufferFull(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, sessionID := newTestPublisher(t, &buf, logs, WithUpdateBuffer(1))

	update := map[string]any{"sessionUpdate": "agent_message_chunk"}
	if err := pub.PublishUpdate(sessionID, update); err != nil {
		t.Fatalf("first PublishUpdate: %v", err)
	}
	// Run was never started, so nothing drains the single slot.
	err := pub.PublishUpdate(sessionID, update)
	if !errors.Is(err, ErrUpdateDropped) {
		t.Fatalf("second PublishUpdate error = %v, want ErrUpdateDropped", err)
	}
	if got := pub.Dropped(); got != 1 {
		t.Errorf("Dropped() = %d, want 1", got)
	}
	if !logs.contains("buffer full") {
		t.Errorf("drop was not logged to the diagnostics sink: %q", logs.String())
	}
	if buf.String() != "" {
		t.Errorf("dropped update still reached stdout: %q", buf.String())
	}
}

func TestPublisherRejectsMalformedUpdate(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, sessionID := newTestPublisher(t, &buf, logs)

	if err := pub.PublishUpdate(sessionID, map[string]any{}); !errors.Is(err, ErrMalformedUpdate) {
		t.Errorf("empty update error = %v, want ErrMalformedUpdate", err)
	}
	if err := pub.PublishUpdate(sessionID, map[string]any{"sessionUpdate": 7}); !errors.Is(err, ErrMalformedUpdate) {
		t.Errorf("non-string discriminator error = %v, want ErrMalformedUpdate", err)
	}
	if pub.Dropped() != 0 {
		t.Errorf("malformed updates were counted as drops")
	}
}

func TestPublisherRejectsPublishAfterShutdown(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, sessionID := newTestPublisher(t, &buf, logs)
	pub.Shutdown()

	err := pub.PublishUpdate(sessionID, map[string]any{"sessionUpdate": "agent_message_chunk"})
	if !errors.Is(err, ErrPublisherClosed) {
		t.Fatalf("error = %v, want ErrPublisherClosed", err)
	}
	if buf.String() != "" {
		t.Errorf("update reached stdout after shutdown: %q", buf.String())
	}
}

func TestPublisherRejectsUnknownSession(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, _ := newTestPublisher(t, &buf, logs)

	err := pub.PublishUpdate("sess_missing", map[string]any{"sessionUpdate": "agent_message_chunk"})
	if !errors.Is(err, ErrUnknownSession) {
		t.Fatalf("error = %v, want ErrUnknownSession", err)
	}
	if buf.String() != "" {
		t.Errorf("update for an unknown session reached stdout: %q", buf.String())
	}
}

func TestPublisherFlushesOnShutdown(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, sessionID := newTestPublisher(t, &buf, logs, WithUpdateBuffer(4))

	// Queued before the drain goroutine exists: Shutdown must still deliver them.
	for i := 0; i < 2; i++ {
		if err := pub.PublishUpdate(sessionID, map[string]any{
			"sessionUpdate": "agent_message_chunk",
			"content":       map[string]any{"type": "text", "text": fmt.Sprintf("chunk %d", i)},
		}); err != nil {
			t.Fatalf("PublishUpdate: %v", err)
		}
	}

	pub.Start(context.Background())
	pub.Shutdown()

	msgs := decodeLines(t, buf.String())
	if len(msgs) != 2 {
		t.Fatalf("got %d notifications, want 2: %s", len(msgs), buf.String())
	}
	for i, msg := range msgs {
		if msg["method"] != NotificationSessionUpdate {
			t.Errorf("message %d method = %v, want %s", i, msg["method"], NotificationSessionUpdate)
		}
		params, ok := msg["params"].(map[string]any)
		if !ok {
			t.Fatalf("message %d has no params object", i)
		}
		if params["sessionId"] != sessionID {
			t.Errorf("message %d sessionId = %v, want %s", i, params["sessionId"], sessionID)
		}
		update, ok := params["update"].(map[string]any)
		if !ok || update["sessionUpdate"] != "agent_message_chunk" {
			t.Errorf("message %d update = %v, want an agent_message_chunk", i, params["update"])
		}
	}
}

func TestPublisherConcurrentPublish(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, sessionID := newTestPublisher(t, &buf, logs, WithUpdateBuffer(512))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pub.Start(ctx)

	const writers = 8
	const perWriter = 25
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				if err := pub.PublishUpdate(sessionID, map[string]any{
					"sessionUpdate": "agent_message_chunk",
					"worker":        worker,
				}); err != nil {
					t.Errorf("PublishUpdate: %v", err)
					return
				}
			}
		}(w)
	}
	wg.Wait()
	pub.Shutdown()

	if got := pub.Dropped(); got != 0 {
		t.Errorf("Dropped() = %d, want 0 with a 512-deep buffer", got)
	}
	msgs := decodeLines(t, buf.String())
	if len(msgs) != writers*perWriter {
		t.Fatalf("got %d notifications, want %d", len(msgs), writers*perWriter)
	}
}

func TestPublisherStopsOnContextCancel(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, sessionID := newTestPublisher(t, &buf, logs, WithUpdateBuffer(4))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pub.Start(ctx)

	if err := pub.PublishUpdate(sessionID, map[string]any{"sessionUpdate": "agent_message_chunk"}); err != nil {
		t.Fatalf("PublishUpdate: %v", err)
	}

	// Shutdown waits for the drain goroutine; if the cancelled context did not
	// stop it, this blocks and the test fails on its own deadline.
	done := make(chan struct{})
	go func() {
		pub.Shutdown()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not return after the publisher context was cancelled")
	}
}

func TestPublisherSyncWaitsForQueue(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, sessionID := newTestPublisher(t, &buf, logs, WithUpdateBuffer(8))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pub.Start(ctx)
	defer pub.Shutdown()

	for i := 0; i < 5; i++ {
		if err := pub.PublishUpdate(sessionID, map[string]any{
			"sessionUpdate": "agent_message_chunk",
			"content":       map[string]any{"type": "text", "text": fmt.Sprintf("chunk %d", i)},
		}); err != nil {
			t.Fatalf("PublishUpdate: %v", err)
		}
	}
	pub.Sync()

	msgs := decodeLines(t, buf.String())
	if len(msgs) != 5 {
		t.Fatalf("got %d notifications after Sync, want 5", len(msgs))
	}
}

func TestPublisherSyncWhenNotStarted(t *testing.T) {
	var buf safeBuffer
	logs := &logSink{}
	pub, _, sessionID := newTestPublisher(t, &buf, logs, WithUpdateBuffer(4))

	for i := 0; i < 2; i++ {
		if err := pub.PublishUpdate(sessionID, map[string]any{
			"sessionUpdate": "agent_message_chunk",
			"content":       map[string]any{"type": "text", "text": fmt.Sprintf("chunk %d", i)},
		}); err != nil {
			t.Fatalf("PublishUpdate: %v", err)
		}
	}
	pub.Sync()

	msgs := decodeLines(t, buf.String())
	if len(msgs) != 2 {
		t.Fatalf("got %d notifications after Sync without Start, want 2", len(msgs))
	}
}

// A burst that must not lose an update (a replayed history) waits for room:
// every update is written, with or without a running drain.
func TestPublishUpdateWaitLosesNothing(t *testing.T) {
	for _, started := range []bool{false, true} {
		var buf safeBuffer
		logs := &logSink{}
		pub, _, sessionID := newTestPublisher(t, &buf, logs, WithUpdateBuffer(2))
		if started {
			pub.Start(context.Background())
		}
		const n = 50
		for i := 0; i < n; i++ {
			if err := pub.PublishUpdateWait(sessionID, map[string]any{"sessionUpdate": "agent_message_chunk", "i": i}); err != nil {
				t.Fatalf("started=%v: PublishUpdateWait %d: %v", started, i, err)
			}
		}
		pub.Sync()
		pub.Shutdown()
		if got := len(decodeLines(t, buf.String())); got != n {
			t.Errorf("started=%v: wrote %d updates, want %d", started, got, n)
		}
		if pub.Dropped() != 0 {
			t.Errorf("started=%v: dropped %d", started, pub.Dropped())
		}
	}
}
