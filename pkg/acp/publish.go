package acp

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// ErrUpdateDropped is returned when a `session/update` notification was
// discarded because the publisher buffer was full.
var ErrUpdateDropped = errors.New("acp: session update dropped: publisher buffer full")

// ErrMalformedUpdate is returned for an update object without a
// `sessionUpdate` discriminator; clients cannot interpret such a notification.
var ErrMalformedUpdate = errors.New("acp: update is missing the sessionUpdate discriminator")

// ErrPublisherClosed is returned once the connection has stopped draining.
var ErrPublisherClosed = errors.New("acp: publisher is closed")

// defaultUpdateBuffer is generous on purpose: dropping is the last resort, and
// a turn can emit many small chunks between drains.
const defaultUpdateBuffer = 256

// updateEnvelope is one queued notification. Barriers carry no params: the
// drain closes their cue once everything enqueued before them has been
// written, which is what lets the turn layer flush updates before answering.
type updateEnvelope struct {
	params  SessionUpdateParams
	barrier chan struct{}
}

// Publisher turns session activity into `session/update` notifications. It is
// safe to call from any goroutine and never blocks the caller.
type Publisher struct {
	writer   *Writer
	sessions *Manager
	updates  chan updateEnvelope
	done     chan struct{}
	finished chan struct{}
	mu       sync.Mutex
	started  bool
	closed   sync.Once
	dropped  atomic.Uint64
	logf     func(format string, args ...any)
}

// PublisherOption configures a Publisher.
type PublisherOption func(*Publisher)

// WithUpdateBuffer sets the queue depth. Tests use a small depth to exercise
// the full-buffer path.
func WithUpdateBuffer(n int) PublisherOption {
	return func(p *Publisher) {
		if n > 0 {
			p.updates = make(chan updateEnvelope, n)
		}
	}
}

// WithPublisherLogger sets the diagnostics sink (stderr in production).
func WithPublisherLogger(logf func(format string, args ...any)) PublisherOption {
	return func(p *Publisher) {
		if logf != nil {
			p.logf = logf
		}
	}
}

// NewPublisher returns a publisher that writes through w for sessions owned by
// sessions. Call Start to drain the queue.
func NewPublisher(w *Writer, sessions *Manager, opts ...PublisherOption) *Publisher {
	p := &Publisher{
		writer:   w,
		sessions: sessions,
		updates:  make(chan updateEnvelope, defaultUpdateBuffer),
		done:     make(chan struct{}),
		finished: make(chan struct{}),
		logf:     func(string, ...any) {},
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// PublishUpdate queues a `session/update` notification for sessionID.
//
// The send is non-blocking: a full buffer drops the notification and is
// reported through ErrUpdateDropped rather than stalling the caller. Callers
// that cannot tolerate a gap should watch Dropped.
func (p *Publisher) PublishUpdate(sessionID string, update map[string]any) error {
	params, err := p.checkUpdate(sessionID, update)
	if err != nil {
		return err
	}
	select {
	case p.updates <- updateEnvelope{params: params}:
		return nil
	default:
		p.dropped.Add(1)
		p.logf("dropping session/update %q for %s: publisher buffer full", update["sessionUpdate"], sessionID)
		return ErrUpdateDropped
	}
}

// PublishUpdateWait queues like PublishUpdate but waits for room instead of
// dropping, for a burst none of which may be lost (a session's replayed
// history). Without a running drain it writes the queue itself to make room.
func (p *Publisher) PublishUpdateWait(sessionID string, update map[string]any) error {
	params, err := p.checkUpdate(sessionID, update)
	if err != nil {
		return err
	}
	env := updateEnvelope{params: params}
	for {
		select {
		case p.updates <- env:
			return nil
		case <-p.done:
			return ErrPublisherClosed
		default:
		}
		p.mu.Lock()
		started := p.started
		p.mu.Unlock()
		if !started {
			p.flush()
			continue
		}
		select {
		case p.updates <- env:
			return nil
		case <-p.done:
			return ErrPublisherClosed
		}
	}
}

// checkUpdate validates an update and builds its notification params.
func (p *Publisher) checkUpdate(sessionID string, update map[string]any) (SessionUpdateParams, error) {
	select {
	case <-p.done:
		return SessionUpdateParams{}, ErrPublisherClosed
	default:
	}
	if _, ok := p.sessions.GetSession(sessionID); !ok {
		return SessionUpdateParams{}, fmt.Errorf("%w: %s", ErrUnknownSession, sessionID)
	}
	if disc, _ := update["sessionUpdate"].(string); disc == "" {
		return SessionUpdateParams{}, ErrMalformedUpdate
	}
	return SessionUpdateParams{SessionID: sessionID, Update: update}, nil
}

// Sync blocks until every update queued before the call has been written. The
// turn layer calls it before answering the prompt, so a client never sees the
// result ahead of the updates that belong to it. It returns immediately once
// the publisher is closed (shutdown), and it never returns before Shutdown
// can drain the queue: a full buffer blocks the send and is released the
// instant the drain makes room.
func (p *Publisher) Sync() {
	p.mu.Lock()
	started := p.started
	p.mu.Unlock()
	if !started {
		// No drain is running to close the barrier; write the queue
		// directly instead of waiting forever.
		p.flush()
		return
	}
	barrier := make(chan struct{})
	select {
	case p.updates <- updateEnvelope{barrier: barrier}:
	case <-p.done:
		return
	}
	select {
	case <-barrier:
	case <-p.done:
	}
}

// Start launches the drain goroutine. It returns immediately, and after it
// returns Shutdown is guaranteed to wait for the drain to finish.
func (p *Publisher) Start(ctx context.Context) {
	p.mu.Lock()
	if p.started {
		p.mu.Unlock()
		return
	}
	p.started = true
	p.mu.Unlock()
	go p.drain(ctx)
}

// drain writes queued notifications until ctx is cancelled or Shutdown is
// called, then flushes what is left. Every write goes through the Writer
// mutex, so notifications never interleave with a response.
func (p *Publisher) drain(ctx context.Context) {
	defer close(p.finished)
	for {
		select {
		case env := <-p.updates:
			if env.barrier != nil {
				close(env.barrier)
				continue
			}
			p.write(env.params)
		case <-p.done:
			p.flush()
			return
		case <-ctx.Done():
			p.flush()
			return
		}
	}
}

// Shutdown stops the drain goroutine and writes anything already queued. The
// wait is bounded: a wedged stdout write must not hang the exit path.
func (p *Publisher) Shutdown() {
	p.closed.Do(func() { close(p.done) })
	p.mu.Lock()
	started := p.started
	p.mu.Unlock()
	if !started {
		p.flush()
		return
	}
	select {
	case <-p.finished:
	case <-time.After(2 * time.Second):
		p.logf("publisher: drain did not finish within 2s; abandoning")
	}
}

// Dropped reports how many notifications were discarded for a full buffer.
func (p *Publisher) Dropped() uint64 {
	return p.dropped.Load()
}

// flush drains the queue without blocking, so notifications already queued
// when the connection closes still reach the client.
func (p *Publisher) flush() {
	for {
		select {
		case env := <-p.updates:
			if env.barrier != nil {
				close(env.barrier)
				continue
			}
			p.write(env.params)
		default:
			return
		}
	}
}

func (p *Publisher) write(params SessionUpdateParams) {
	msg, err := NewNotification(NotificationSessionUpdate, params)
	if err != nil {
		p.logf("encode session/update: %v", err)
		return
	}
	if err := p.writer.WriteMessage(msg); err != nil {
		// stdout is gone; further notifications would fail the same way.
		// Trip the closed path so the drain exits and Sync/Shutdown don't hang.
		p.logf("writing session/update: %v", err)
		p.closed.Do(func() { close(p.done) })
		return
	}
}
