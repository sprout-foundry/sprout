package console

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// spinnerFrames is the braille animation cycle used by ActivityIndicator.
// Ten frames at 80ms cadence gives a smooth 12.5 Hz rotation.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

const spinnerCadence = 80 * time.Millisecond

// ActivityIndicator renders a transient single-line spinner that updates on
// a timer. It's designed for the "agent is doing something" gap between user
// submit and visible output, and for showing per-tool progress during tool
// execution.
//
// All output goes to a Writer (default os.Stderr). When the writer is not a
// TTY, all methods are no-ops so piped or redirected output stays clean.
//
// The zero value is unusable — construct via NewActivityIndicator.
type ActivityIndicator struct {
	mu        sync.Mutex
	w         io.Writer
	isTTY     bool
	active    bool
	msg       string
	startedAt time.Time
	stopCh    chan struct{}
	doneCh    chan struct{}

	// Static text mode (SP-056). When isStatic is true, the indicator row
	// shows a fixed line instead of the animated spinner. SetStatic() switches
	// into this mode; ClearStatic() returns to normal.
	isStatic  bool
	staticMsg string

	// Hold state (see hold): while a prompt owns the terminal, Start only
	// records what it would have shown, and Stop cancels that record.
	held     bool
	heldMsg  string
	heldWant bool

	// widthOverride forces a terminal width for testing (0 = auto-detect via
	// term.GetSize on the underlying *os.File, falling back to 80).
	widthOverride int
}

// NewActivityIndicator constructs an indicator that writes to w. If w is
// nil, os.Stderr is used. TTY detection runs against the underlying file
// descriptor; when w is not an *os.File it is treated as not-a-TTY.
func NewActivityIndicator(w io.Writer) *ActivityIndicator {
	if w == nil {
		w = os.Stderr
	}
	isTTY := SupportsCursorControl(w)
	return &ActivityIndicator{
		w:     w,
		isTTY: isTTY,
	}
}

// Start begins rendering the spinner with the given message. If the
// indicator is already active, the message is updated in place and the
// spinner continues from its current frame.
//
// msg should be a single line; embedded newlines and carriage returns are
// stripped to keep the render loop on one row.
func (a *ActivityIndicator) Start(msg string) {
	if a == nil || !a.isTTY {
		return
	}
	a.mu.Lock()
	msg = sanitizeLine(msg)
	if a.held {
		a.heldMsg, a.heldWant = msg, true
		a.mu.Unlock()
		return
	}
	if a.active {
		a.msg = msg
		a.startedAt = time.Now()
		a.mu.Unlock()
		return
	}
	// Clear any lingering static text before starting the spinner.
	a.isStatic = false
	a.staticMsg = ""
	a.active = true
	a.msg = msg
	a.startedAt = time.Now()
	a.stopCh = make(chan struct{})
	a.doneCh = make(chan struct{})
	a.mu.Unlock()

	go a.run()
}

// Update changes the spinner's message without restarting it. No-op if the
// indicator is not currently active.
func (a *ActivityIndicator) Update(msg string) {
	if a == nil || !a.isTTY {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.active {
		return
	}
	a.msg = sanitizeLine(msg)
}

// Stop halts the ticker and erases the spinner line. Idempotent — safe to
// call when the indicator is already stopped. When the indicator is already
// fully idle (no spinner, no static text), Stop is a true no-op and writes
// nothing to the terminal, so redundant calls from hot loops (e.g. the
// streaming callback calling Stop on every prose chunk) never clobber the
// current row. Never blocks for more than 500ms — if the render goroutine
// is stuck (e.g., outputMu held by a blocked write on a saturated PTY),
// Stop returns without waiting for it, avoiding a cascade deadlock that
// freezes the entire terminal.
func (a *ActivityIndicator) Stop() {
	if a == nil || !a.isTTY {
		return
	}
	a.mu.Lock()
	a.heldWant = false
	hadStatic := a.isStatic
	if a.isStatic {
		a.isStatic = false
		a.staticMsg = ""
	}
	stoppingActive := a.active
	// When fully idle (no spinner running, no static text), there is
	// nothing on the indicator row to erase. Emitting \r\033[K in this
	// state would clear whatever NOW occupies the row — typically
	// streaming assistant prose, since the streaming callback calls
	// Stop() on every chunk. Returning early prevents the
	// "word-by-word deleting" visual effect.
	if !stoppingActive && !hadStatic {
		a.mu.Unlock()
		return
	}
	if stoppingActive {
		a.active = false
		stopCh := a.stopCh
		doneCh := a.doneCh
		a.mu.Unlock()

		close(stopCh)

		// Wait for the render goroutine to acknowledge stop, but with a timeout.
		// The render goroutine may be stuck on LockOutput() if another goroutine
		// is blocked holding outputMu during a stuck I/O write (PTY buffer full,
		// NFS hang, etc.). Waiting forever here cascades into a full terminal
		// freeze — the subscriber goroutine that called Stop is also the one
		// processing ToolEnd events, so a frozen Stop means no more events are
		// processed and every subsequent tool's spinner spins forever.
		select {
		case <-doneCh:
		case <-time.After(500 * time.Millisecond):
			// Render goroutine is stuck; proceed without it. It will exit on
			// its own once LockOutput unblocks (or the process exits).
		}
	} else {
		a.mu.Unlock()
	}

	// \r returns the cursor to column 0; \033[K clears to end-of-line.
	// The wait is bounded so a stuck terminal write cannot trap Stop. On
	// timeout the clear is skipped: written unlocked, it could land mid
	// footer draw, with the cursor parked on a pinned row.
	if tryLockOutputFor(backgroundLockWait) {
		fmt.Fprint(a.w, "\r\033[K")
		UnlockOutput()
	}
}

// Replace atomically stops the spinner and prints line in its place,
// terminated with a newline. Use this when a transient spinner should
// resolve into a permanent result line (e.g. ✓ tool · 0.3s).
//
// On a non-TTY writer, line is still printed (so non-interactive logs still
// see the resolved result).
func (a *ActivityIndicator) Replace(line string) {
	if a == nil {
		return
	}
	if !a.isTTY {
		_, _ = fmt.Fprintln(a.w, line)
		return
	}
	a.Stop()
	if tryLockOutputFor(backgroundLockWait) {
		defer UnlockOutput()
	}
	fmt.Fprintln(a.w, line)
}

// ReplaceLast is shorthand for ReplaceLastN(line, 1).
func (a *ActivityIndicator) ReplaceLast(line string) {
	a.ReplaceLastN(line, 1)
}

// ReplaceLastN stops the spinner and OVERWRITES the previous N rows
// before printing line. Used by the tool-collapse subscriber to merge
// a series of identical tool-end lines (separated by spinner-frame
// blank rows) into a single "✓ read_file × N (foo.go, bar.go, …)" line
// updated in place.
//
// Caller is responsible for knowing N matches the actual row layout:
//   - n=1: overwrites the immediately preceding row (e.g. a spinner)
//   - n=2: overwrites the prev row + the blank line above it (the
//     pattern emitted between consecutive tool spinners in the CLI's
//     ToolStart path)
//
// Only safe to call when the caller knows those rows belong to this
// indicator — no streaming text or unrelated chrome has written there
// since. On a non-TTY writer this degenerates to a regular Fprintln so
// logs still show each iteration (slightly noisier but never corrupted).
func (a *ActivityIndicator) ReplaceLastN(line string, n int) {
	if a == nil {
		return
	}
	if !a.isTTY {
		fmt.Fprintln(a.w, line)
		return
	}
	a.Stop()
	if n < 1 {
		n = 1
	}
	// Serialize the cursor-positioning writes so they can't interleave
	// with a concurrent footer draw or InputReader render. The wait is
	// bounded to avoid the cascade deadlock (see render/Stop comments).
	if !tryLockOutputFor(backgroundLockWait) {
		// Fallback: print without cursor manipulation. Less pretty but
		// never deadlocks.
		fmt.Fprintln(a.w, line)
		return
	}
	defer UnlockOutput()
	// \033[F moves cursor to start of previous line; \033[K clears from
	// cursor to end of line. Repeat n times to walk up and erase.
	for i := 0; i < n; i++ {
		fmt.Fprint(a.w, "\033[F\033[K")
	}
	fmt.Fprintln(a.w, line)
}

// Elapsed returns how long the current spinner has been running. Returns
// zero if the indicator is not active.
func (a *ActivityIndicator) Elapsed() time.Duration {
	if a == nil {
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.active {
		return 0
	}
	return time.Since(a.startedAt)
}

// IsActive reports whether the spinner is currently rendering.
func (a *ActivityIndicator) IsActive() bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.active
}

// ActiveMessage reports the spinner's current message and whether the
// spinner is active. Used by SuspendIndicatorResumable to snapshot
// pre-suspend state so ResumeIndicatorFromSuspend can restore it.
func (a *ActivityIndicator) ActiveMessage() (string, bool) {
	if a == nil {
		return "", false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.msg, a.active
}

// IsTTY reports whether the indicator's writer is a TTY.
func (a *ActivityIndicator) IsTTY() bool {
	if a == nil {
		return false
	}
	return a.isTTY
}

// SetStatic pins a non-animated line to the indicator row. It stops any
// running spinner and replaces it with static text. The text updates in
// place on subsequent calls until ClearStatic is used. No-op when not a TTY.
func (a *ActivityIndicator) SetStatic(line string) {
	if a == nil || !a.isTTY {
		return
	}
	a.mu.Lock()
	// Stop spinner goroutine if active (same pattern as Stop()).
	if a.active {
		a.active = false
		stopCh := a.stopCh
		doneCh := a.doneCh
		a.mu.Unlock()
		close(stopCh)
		select {
		case <-doneCh:
		case <-time.After(500 * time.Millisecond):
		}
		a.mu.Lock()
	}
	a.isStatic = true
	a.staticMsg = line
	a.mu.Unlock()

	// Render static line (same pattern as render, but no spinner/elapsed).
	// Truncate to terminal width so a long static line doesn't wrap to a
	// second physical row (same wrap bug as the spinner).
	if tryLockOutputFor(backgroundLockWait) {
		width := a.terminalWidth()
		fmt.Fprint(a.w, "\r\033[K"+truncateLinePreservingANSI(sanitizeLine(line), width))
		UnlockOutput()
	}
}

// ClearStatic removes the static text from the indicator row, clearing the line.
// No-op when not a TTY or when no static text is set.
func (a *ActivityIndicator) ClearStatic() {
	if a == nil || !a.isTTY {
		return
	}
	a.mu.Lock()
	if !a.isStatic {
		a.mu.Unlock()
		return
	}
	a.isStatic = false
	a.staticMsg = ""
	a.mu.Unlock()

	if tryLockOutputFor(backgroundLockWait) {
		fmt.Fprint(a.w, "\r\033[K")
		UnlockOutput()
	}
}
