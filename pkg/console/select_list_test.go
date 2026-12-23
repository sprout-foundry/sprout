package console

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/term"

	"github.com/sprout-foundry/sprout/pkg/testutil"
	"github.com/stretchr/testify/require"
)

func TestSelectList_NoItems(t *testing.T) {
	s := NewSelectList(SelectListOptions{Items: nil})
	_, ok, err := s.Run(context.Background())
	if ok {
		t.Fatalf("expected ok=false on empty list")
	}
	if err == nil {
		t.Fatalf("expected error on empty list")
	}
}

func TestSelectList_ApplyFilterEmptyKeepsAll(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha"},
			{Label: "bravo"},
			{Label: "charlie"},
		},
	})
	s.applyFilter("")
	if len(s.filtered) != 3 {
		t.Fatalf("filtered=%d want 3", len(s.filtered))
	}
}

func TestSelectList_ApplyFilterSubstring(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "claude-opus", Detail: "anthropic"},
			{Label: "claude-sonnet", Detail: "anthropic"},
			{Label: "gpt-4o", Detail: "openai"},
		},
		Searchable: true,
	})
	s.applyFilter("claude")
	if len(s.filtered) != 2 {
		t.Fatalf("filtered=%d want 2", len(s.filtered))
	}
	s.applyFilter("openai")
	if len(s.filtered) != 1 {
		t.Fatalf("filtered=%d want 1", len(s.filtered))
	}
	s.applyFilter("nothing-matches")
	if len(s.filtered) != 0 {
		t.Fatalf("filtered=%d want 0", len(s.filtered))
	}
}

func TestSelectList_MoveCursorBounds(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
			{Label: "c", Value: "c"},
		},
	})
	s.moveCursor(-5)
	if s.cursor != 0 {
		t.Fatalf("cursor=%d want 0 (lower bound)", s.cursor)
	}
	s.moveCursor(99)
	if s.cursor != 2 {
		t.Fatalf("cursor=%d want 2 (upper bound)", s.cursor)
	}
}

func TestSelectList_Confirm(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
			{Label: "bravo", Value: "B"},
			{Label: "charlie", Value: "C"},
		},
	})
	s.cursor = 1
	val, ok := s.confirm()
	if !ok || val != "B" {
		t.Fatalf("confirm val=%q ok=%v want B/true", val, ok)
	}
}

func TestSelectList_FilterBackspaceUTF8(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items:      []SelectItem{{Label: "test"}},
		Searchable: true,
	})
	s.filter = "café"
	s.filterBackspace()
	if s.filter != "caf" {
		t.Fatalf("after backspace filter=%q want 'caf'", s.filter)
	}
}

func TestRenderSelectRow_ActiveRow(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("CLICOLOR_FORCE", "1")
	row := renderSelectRow("claude-opus-4-7", "anthropic", true, 60, 15)
	if !strings.Contains(row, "claude-opus-4-7") {
		t.Fatalf("row=%q missing label", row)
	}
	if !strings.Contains(row, "anthropic") {
		t.Fatalf("row=%q missing detail", row)
	}
	// Active row uses a filled-arrow prefix (heavier than `→`) so the
	// selection stands out from inactive rows even at a glance.  The escape
	// codes around it differ by color mode; assert on the visible glyph.
	if !strings.Contains(row, "❯") {
		t.Fatalf("active row=%q should contain the filled-arrow indicator", row)
	}
	// And the label itself should be bold-wrapped when color is enabled.
	if !strings.Contains(row, "\x1b[1m") {
		t.Fatalf("active row=%q should bold the label (\\x1b[1m escape)", row)
	}
}

func TestRenderSelectRow_InactiveRow(t *testing.T) {
	row := renderSelectRow("foo", "", false, 60, 3)
	if !strings.HasPrefix(row, "  ") {
		t.Fatalf("inactive row should start with 2 spaces, got %q", row)
	}
}

func TestUTF8Width(t *testing.T) {
	cases := []struct {
		b    byte
		want int
	}{
		{0xC3, 2},
		{0xE2, 3},
		{0xF0, 4},
		{0x41, 1}, // not a lead byte but the default
	}
	for _, c := range cases {
		if got := utf8Width(c.b); got != c.want {
			t.Errorf("utf8Width(0x%02X)=%d want %d", c.b, got, c.want)
		}
	}
}

func TestSelectList_DismissOnAnyKey_PrintableChar(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
			{Label: "bravo", Value: "B"},
		},
		DismissOnAnyKey: true,
		Searchable:      false,
	})
	var buf [8]byte
	buf[0] = 'h' // 0x68, printable ASCII
	done, val, ok := s.processKey('h', 1, buf[:])
	if !done {
		t.Fatalf("expected done=true on printable key with DismissOnAnyKey")
	}
	if val != "" {
		t.Fatalf("expected empty value on dismiss, got %q", val)
	}
	if ok {
		t.Fatalf("expected ok=false on dismiss")
	}
	// The dismissed key should be captured so callers can forward it.
	if got := s.DismissKey(); got != "h" {
		t.Fatalf("DismissKey()=%q want \"h\"", got)
	}
}

// A fast burst (typing ahead, pasting) arrives in one read; everything
// printable in that read must be forwarded, not just its first byte.
func TestSelectList_DismissOnAnyKey_ForwardsBurst(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items:           []SelectItem{{Label: "alpha", Value: "A"}},
		DismissOnAnyKey: true,
	})
	var buf [8]byte
	n := copy(buf[:], "/nosuchc")
	done, _, _ := s.processKey(buf[0], n, buf[:])
	if !done {
		t.Fatalf("expected done=true on printable burst")
	}
	if got := s.DismissKey(); got != "/nosuchc" {
		t.Fatalf("DismissKey()=%q want %q", got, "/nosuchc")
	}
}

func TestPrintableRun(t *testing.T) {
	cases := map[string]string{
		"abc":    "abc",
		"ab\rcd": "ab",
		"héllo":  "héllo",
		"\x1b[A": "",
		"x\xc3":  "x",
	}
	for in, want := range cases {
		if got := printableRun([]byte(in)); got != want {
			t.Errorf("printableRun(%q)=%q want %q", in, got, want)
		}
	}
}

func TestSelectList_DismissOnAnyKey_UTF8LeadByte(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
		},
		DismissOnAnyKey: true,
		Searchable:      false,
	})
	// 'á' is U+00E1, encoded as 0xC3 0xA1 in UTF-8.
	var buf [8]byte
	buf[0] = 0xC3
	buf[1] = 0xA1
	done, val, ok := s.processKey(0xC3, 2, buf[:])
	if !done {
		t.Fatalf("expected done=true on UTF-8 lead byte with DismissOnAnyKey")
	}
	if val != "" {
		t.Fatalf("expected empty value on dismiss, got %q", val)
	}
	if ok {
		t.Fatalf("expected ok=false on dismiss")
	}
	if got := s.DismissKey(); got != "á" {
		t.Fatalf("DismissKey()=%q want \"á\"", got)
	}
}

func TestSelectList_DismissOnAnyKey_DoesNotAffectSearchable(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "hello", Value: "H"},
			{Label: "world", Value: "W"},
		},
		DismissOnAnyKey: true,
		Searchable:      true, // Searchable takes precedence
	})
	var buf [8]byte
	buf[0] = 'h'
	done, _, _ := s.processKey('h', 1, buf[:])
	if done {
		t.Fatalf("expected done=false when Searchable=true (should filter, not dismiss)")
	}
	// Verify it filtered instead of dismissing
	if s.filter != "h" {
		t.Fatalf("expected filter='h', got %q", s.filter)
	}
	if len(s.filtered) != 1 || s.filtered[0] != 0 {
		t.Fatalf("expected 1 filtered item (hello), got %d", len(s.filtered))
	}
}

func TestSelectList_DismissOnAnyKey_EnterStillWorks(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
			{Label: "bravo", Value: "B"},
		},
		DismissOnAnyKey: true,
	})
	var buf [8]byte
	buf[0] = 0x0D // Enter
	done, val, ok := s.processKey(0x0D, 1, buf[:])
	if !done {
		t.Fatalf("expected done=true on Enter")
	}
	if !ok {
		t.Fatalf("expected ok=true on Enter confirm")
	}
	if val != "A" {
		t.Fatalf("expected value='A' (first item), got %q", val)
	}
}

func TestSelectList_DismissOnAnyKey_ArrowsStillWork(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
			{Label: "bravo", Value: "B"},
			{Label: "charlie", Value: "C"},
		},
		DismissOnAnyKey: true,
	})
	// Simulate Down arrow: ESC [ B — pass the full 3-byte CSI sequence
	// so handleEscape dispatches directly without reading from stdin.
	csiDown := []byte{0x1B, '[', 'B'}
	done, _, _ := s.processKey(0x1B, 3, csiDown)
	if done {
		t.Fatalf("expected done=false on arrow key")
	}
	if s.cursor != 1 {
		t.Fatalf("expected cursor=1 after Down, got %d", s.cursor)
	}

	// Now press Enter to confirm — should select the second item.
	var buf [8]byte
	buf[0] = 0x0D
	done, val, ok := s.processKey(0x0D, 1, buf[:])
	if !done || !ok {
		t.Fatalf("expected done=true, ok=true on Enter after arrow")
	}
	if val != "B" {
		t.Fatalf("expected value='B' (second item), got %q", val)
	}
}

func TestSelectList_DismissOff_PrintableNoOp(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{{Label: "x", Value: "X"}},
	})
	var buf [8]byte
	buf[0] = 'q'
	done, _, _ := s.processKey('q', 1, buf[:])
	if done {
		t.Fatal("expected done=false (printable char should be ignored without DismissOnAnyKey)")
	}
}

// DismissKey must stay empty when the picker exits via Enter (confirm)
// or Esc (cancel) — those aren't "start fresh by typing" gestures.
func TestSelectList_DismissKey_EmptyOnEnterAndCancel(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
			{Label: "bravo", Value: "B"},
		},
		DismissOnAnyKey: true,
	})
	// Enter → confirm, no dismiss key.
	var buf [8]byte
	buf[0] = 0x0D
	done, val, ok := s.processKey(0x0D, 1, buf[:])
	if !done || !ok || val != "A" {
		t.Fatalf("Enter should confirm A, got val=%q ok=%v done=%v", val, ok, done)
	}
	if got := s.DismissKey(); got != "" {
		t.Fatalf("DismissKey()=%q want \"\" after Enter", got)
	}

	// Ctrl+C → cancel, no dismiss key.
	buf[0] = 0x03
	done, _, ok = s.processKey(0x03, 1, buf[:])
	if !done || ok {
		t.Fatalf("Ctrl+C should cancel, got done=%v ok=%v", done, ok)
	}
	if got := s.DismissKey(); got != "" {
		t.Fatalf("DismissKey()=%q want \"\" after Ctrl+C", got)
	}
}

// Backspace/DEL must dismiss but NOT be recorded — forwarding a
// backspace into the REPL input buffer would delete a phantom char.
func TestSelectList_DismissKey_BackspaceNotRecorded(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
		},
		DismissOnAnyKey: true,
	})
	var buf [8]byte
	buf[0] = 0x7F // DEL
	done, _, _ := s.processKey(0x7F, 1, buf[:])
	if !done {
		t.Fatal("expected done=true on DEL with DismissOnAnyKey")
	}
	if got := s.DismissKey(); got != "" {
		t.Fatalf("DismissKey()=%q want \"\" (backspace should not be forwarded)", got)
	}
}

// --- SP-106 Phase 3: Mouse wheel scroll tests ---

func TestSelectList_DispatchMouseWheelUp(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
			{Label: "c", Value: "c"},
		},
	})
	s.cursor = 2 // start at bottom
	s.dispatchMouseWheel(MouseEventWheelUp)
	if s.cursor != 1 {
		t.Fatalf("cursor=%d want 1 after wheel up", s.cursor)
	}
}

func TestSelectList_DispatchMouseWheelDown(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
			{Label: "c", Value: "c"},
		},
	})
	s.cursor = 0 // start at top
	s.dispatchMouseWheel(MouseEventWheelDown)
	if s.cursor != 1 {
		t.Fatalf("cursor=%d want 1 after wheel down", s.cursor)
	}
}

func TestSelectList_DispatchMouseWheelUpClamped(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
		},
	})
	s.cursor = 0
	s.dispatchMouseWheel(MouseEventWheelUp)
	if s.cursor != 0 {
		t.Fatalf("cursor=%d want 0 (clamped at top)", s.cursor)
	}
}

func TestSelectList_DispatchMouseWheelDownClamped(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
		},
	})
	s.cursor = 1
	s.dispatchMouseWheel(MouseEventWheelDown)
	if s.cursor != 1 {
		t.Fatalf("cursor=%d want 1 (clamped at bottom)", s.cursor)
	}
}

func TestSelectList_DispatchMouseEvent_WheelUpPayload(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
			{Label: "c", Value: "c"},
		},
	})
	s.cursor = 2
	// SGR payload: button=64 (wheel up), col=10, row=5 → "64;10;5M"
	s.dispatchMouseEvent("64;10;5M")
	if s.cursor != 1 {
		t.Fatalf("cursor=%d want 1 after wheel-up payload", s.cursor)
	}
}

func TestSelectList_DispatchMouseEvent_WheelDownPayload(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
			{Label: "c", Value: "c"},
		},
	})
	s.cursor = 0
	// SGR payload: button=65 (wheel down), col=10, row=5 → "65;10;5M"
	s.dispatchMouseEvent("65;10;5M")
	if s.cursor != 1 {
		t.Fatalf("cursor=%d want 1 after wheel-down payload", s.cursor)
	}
}

func TestSelectList_DispatchMouseEvent_LeftRightNoOp(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
		},
	})
	s.cursor = 1
	// Wheel left (button=66) and wheel right (button=67) are no-ops.
	s.dispatchMouseEvent("66;10;5M")
	if s.cursor != 1 {
		t.Fatalf("cursor=%d want 1 (wheel left should be no-op)", s.cursor)
	}
	s.dispatchMouseEvent("67;10;5M")
	if s.cursor != 1 {
		t.Fatalf("cursor=%d want 1 (wheel right should be no-op)", s.cursor)
	}
}

func TestSelectList_DispatchMouseEvent_InvalidPayload(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "a", Value: "a"},
		},
	})
	s.cursor = 0
	// Malformed payloads should not panic.
	s.dispatchMouseEvent("garbage")
	s.dispatchMouseEvent("abc;10;5M")
	s.dispatchMouseEvent("")
	if s.cursor != 0 {
		t.Fatalf("cursor=%d want 0 (invalid payloads should be no-op)", s.cursor)
	}
}

// --- SP-106 Phase 3: mouse tracking enable/disable emission tests ---

// TestSelectList_EnableMouseTrackingEmitsSequences verifies that in a
// TTY context enabling mouse tracking emits the SGR sequence followed
// by the VT200 sequence, byte-for-byte.
func TestSelectList_EnableMouseTrackingEmitsSequences(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{{Label: "a", Value: "a"}},
	})
	s.isTTY = true
	var buf bytes.Buffer
	s.testOut = &buf

	s.enableMouseTracking()

	// SGR only: VT200 would capture the wheel and take the terminal's
	// scrollback away while the picker is open.
	want := MouseTrackingSGR
	if got := buf.String(); got != want {
		t.Fatalf("emitted=%q want %q", got, want)
	}
	if strings.Contains(buf.String(), MouseTrackingVT200) {
		t.Fatalf("picker must not enable VT200 (it captures the wheel): %q", buf.String())
	}
}

// TestSelectList_DisableMouseTrackingEmitsSequences verifies the
// disable path emits exactly the inverse sequence.
func TestSelectList_DisableMouseTrackingEmitsSequences(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{{Label: "a", Value: "a"}},
	})
	s.isTTY = true
	var buf bytes.Buffer
	s.testOut = &buf

	s.disableMouseTracking()

	if got := buf.String(); got != MouseTrackingDisable {
		t.Fatalf("emitted=%q want %q", got, MouseTrackingDisable)
	}
}

// TestSelectList_MouseTrackingNoopOnNonTTY verifies that when stdin is
// not a TTY neither enable nor disable emits anything.
func TestSelectList_MouseTrackingNoopOnNonTTY(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{{Label: "a", Value: "a"}},
	})
	// isTTY stays false (the real test environment is non-TTY).
	var buf bytes.Buffer
	s.testOut = &buf

	s.enableMouseTracking()
	s.disableMouseTracking()

	if got := buf.String(); got != "" {
		t.Fatalf("non-TTY should emit nothing, got %q", got)
	}
}

// TestSelectList_MouseTrackingWritesToCustomWriter verifies the test
// seam routes sequences to testOut rather than os.Stderr.
func TestSelectList_MouseTrackingWritesToCustomWriter(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{{Label: "a", Value: "a"}},
	})
	s.isTTY = true
	var buf bytes.Buffer
	s.testOut = &buf

	s.enableMouseTracking()
	s.disableMouseTracking()

	// The seam should have captured both the enable and disable bytes.
	want := MouseTrackingSGR + MouseTrackingDisable
	if got := buf.String(); got != want {
		t.Fatalf("captured=%q want %q", got, want)
	}
}

// TestSelectList_MouseOutDefaultsToStderr verifies the production path:
// when testOut is nil, mouse-tracking sequences go to os.Stderr (the
// destination the interactive TTY run loop has always used).
func TestSelectList_MouseOutDefaultsToStderr(t *testing.T) {
	s := NewSelectList(SelectListOptions{Items: []SelectItem{{Label: "a", Value: "a"}}})
	if got := s.mouseOut(); got != io.Writer(os.Stderr) {
		t.Fatalf("mouseOut()=%v want os.Stderr when testOut is nil", got)
	}
}

// Under `go test` stdin is not a terminal, so NewSelectList naturally
// takes the fallback path. An idle pipe reader used to block
// runFallback forever; cancelling the ctx must return the same
// ("", false, nil) the TTY path returns for Esc/cancel.
func TestSelectListRunFallbackHonorsContext(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
			{Label: "bravo", Value: "B"},
		},
	})
	if s.isTTY {
		t.Skip("test environment has TTY stdin; fallback path not exercised")
	}
	// Inject a pipe that never delivers a line: without ctx support
	// the fallback would block in ReadString until this test times out.
	// Closing the writer on cleanup lets the fallback's parked reader
	// goroutine unblock (EOF) instead of leaking for the binary's life.
	pipe, pipeWriter := io.Pipe()
	t.Cleanup(func() { _ = pipeWriter.Close() })
	s.fallbackReader = pipe

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	var (
		val string
		ok  bool
		err error
	)
	go func() {
		defer close(done)
		val, ok, err = s.Run(ctx)
	}()

	// Let the fallback render and block on its read, then cancel.
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
	if val != "" || ok || err != nil {
		t.Fatalf("Run = (%q, %v, %v) want (\"\", false, nil)", val, ok, err)
	}
}

// A shared bufio.Reader (FallbackReader) must keep one buffer across the
// picker and its follow-up reads: lines queued behind the menu choice stay
// available to the next reader instead of vanishing into the picker's
// private buffer.
func TestSelectListRunFallbackSharedReaderPreservesQueuedInput(t *testing.T) {
	if term.IsTerminal(int(os.Stdin.Fd())) {
		t.Skip("test environment has TTY stdin; fallback path not exercised")
	}
	shared := bufio.NewReader(strings.NewReader("2\nfirst-after-menu\nsecond-after-menu\n"))
	s := NewSelectList(SelectListOptions{
		Items: []SelectItem{
			{Label: "alpha", Value: "A"},
			{Label: "bravo", Value: "B"},
		},
		FallbackReader: shared,
	})
	val, ok, err := s.Run(context.Background())
	if err != nil || !ok {
		t.Fatalf("Run = (%q, %v, %v)", val, ok, err)
	}
	if val != "B" {
		t.Fatalf("picked %q, want B", val)
	}
	next, err := shared.ReadString('\n')
	if err != nil {
		t.Fatalf("follow-up read from shared reader: %v", err)
	}
	if strings.TrimSpace(next) != "first-after-menu" {
		t.Fatalf("follow-up read got %q; the picker must not consume input queued behind its choice", next)
	}
}

func TestClampWalkBack(t *testing.T) {
	cases := []struct {
		prev, rows, want int
	}{
		{0, 24, 0},
		{5, 24, 5},
		{5, 3, 2},
		{5, 1, 0},
		{5, 0, 0},
		{5, -1, 0},
		{2, 24, 2},
		{1, 1, 0},
		{-3, 24, 0},
	}
	for _, c := range cases {
		if got := clampWalkBack(c.prev, c.rows); got != c.want {
			t.Errorf("clampWalkBack(%d, %d) = %d, want %d", c.prev, c.rows, got, c.want)
		}
	}
}

// handleResize sets the flag even when the output lock is contended,
// and repaintIfResized consumes it. Exercises the flag handoff without
// needing a real SIGWINCH.
func TestSelectListResizeFlagHandoff(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Title: "test",
		Items: []SelectItem{
			{Label: "a", Value: "a"},
			{Label: "b", Value: "b"},
		},
	})

	// With the output lock held (simulating a busy read loop), the
	// callback must only flag — no draw attempt, no deadlock.
	LockOutput()
	s.handleResize(80)
	UnlockOutput()

	s.mu.Lock()
	flagged := s.resized
	s.mu.Unlock()
	if !flagged {
		t.Fatal("handleResize did not set the resized flag while output lock was held")
	}
	// The idle-tick consumer clears the flag. The render it triggers
	// writes ANSI to stderr; harmless in tests (non-TTY rows clamp to 0).
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.repaintIfResized()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("repaintIfResized deadlocked")
	}

	s.mu.Lock()
	flagged = s.resized
	s.mu.Unlock()
	if flagged {
		t.Error("repaintIfResized did not consume the resized flag")
	}
}

func TestRowsOnScreen_CountsRewrappedRows(t *testing.T) {
	widths := []int{100, 100, 40}
	if got := rowsOnScreen(widths, 120); got != 3 {
		t.Fatalf("no rewrap at 120 cols: got %d rows, want 3", got)
	}
	if got := rowsOnScreen(widths, 80); got != 5 {
		t.Fatalf("100-wide rows rewrap onto 2 rows at 80 cols: got %d, want 5", got)
	}
}

func TestRenderSelectRow_CappedWidth(t *testing.T) {
	row := renderSelectRow("Tell me about this codebase", "3h ago", false, min(200, maxSelectRowWidth), 27)
	if w := displayWidth(row); w != maxSelectRowWidth {
		t.Fatalf("row width = %d, want %d", w, maxSelectRowWidth)
	}
}

func TestRenderAnchoredLocked_EndsOnRegionBottom(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Title: "Recent sessions",
		Items: []SelectItem{{Label: "one", Value: "1"}, {Label: "two", Value: "2"}},
	})
	out := testutil.CaptureStdoutAndStderr(t, func() { s.renderAnchoredLocked(20, 80) })
	// Title + two items + hint = 4 rows, so drawing starts at row 16 and the
	// cursor finishes on row 20, the region's last row.
	if !strings.HasPrefix(out, "\x1b[16;1H") {
		t.Fatalf("anchored redraw should start at row 16, got %q", out)
	}
	if got := len(s.renderedWidths); got != 3 {
		t.Fatalf("tracked %d frame rows, want 3 (title is tracked separately)", got)
	}
}

func TestSelectList_BackgroundLinePrintsAboveFrame(t *testing.T) {
	s := NewSelectList(SelectListOptions{
		Title: "Recent sessions",
		Items: []SelectItem{{Label: "one", Value: "1"}},
	})
	out := testutil.CaptureStdoutAndStderr(t, func() {
		s.printFrameLocked(s.frameLines(80))
		s.printExternalLocked("daemon started")
	})
	after := out[strings.LastIndex(out, "daemon started"):]
	if !strings.Contains(after, "Recent sessions") || !strings.Contains(after, "one") {
		t.Fatalf("the frame should be redrawn below the background line, got %q", after)
	}
}

// Details start in one column after the longest label, and a narrow row
// truncates the detail, never the label.
func TestRenderSelectRow_DetailColumnAndNarrowRow(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	a := renderSelectRow("PostgreSQL", "Relational, already used by billing", false, 100, 10)
	b := renderSelectRow("Redis", "Fast, in-memory", false, 100, 10)
	require.Equal(t, strings.Index(a, "Relational"), strings.Index(b, "Fast"))
	require.Equal(t, 14, strings.Index(a, "Relational"), "detail sits two cells after the label column")

	row := renderSelectRow("PostgreSQL", "Relational, already used by the billing service", false, 40, 10)
	require.Contains(t, row, "PostgreSQL")
	require.Contains(t, row, "…")
	require.Equal(t, 40, displayWidth(row))

	require.Equal(t, "  PostgreSQL", renderSelectRow("PostgreSQL", "Relational", false, 18, 10),
		"no room for a readable detail: drop it rather than squeeze it")
}
