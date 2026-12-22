package console

// activity_indicator_render.go — the rendering layer of the activity
// indicator: the spinner goroutine (run), the line renderer (render),
// terminal width probing, and line sanitization. Split out of
// activity_indicator.go.
import (
	"fmt"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

func (a *ActivityIndicator) run() {
	// Capture channels at spawn time. If Stop times out and Start creates new
	// channels before this goroutine exits, accessing a.stopCh/a.doneCh via
	// the struct would race with the new goroutine and double-close doneCh.
	stopCh := a.stopCh
	doneCh := a.doneCh

	ticker := time.NewTicker(spinnerCadence)
	defer ticker.Stop()
	defer close(doneCh)

	// Render the first frame immediately so the user sees something within
	// 0ms rather than waiting for the first tick.
	a.render(0)
	frame := 1

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			a.render(frame)
			frame = (frame + 1) % len(spinnerFrames)
		}
	}
}

func (a *ActivityIndicator) render(frame int) {
	a.mu.Lock()
	if !a.active {
		a.mu.Unlock()
		return
	}
	msg := a.msg
	elapsed := time.Since(a.startedAt)
	a.mu.Unlock()
	// Serialize against InputReader render, status footer draw, and other
	// console chrome. Use TryLock instead of blocking Lock to avoid the
	// cascade deadlock: if another goroutine is holding outputMu during a
	// blocked I/O write (PTY buffer full, NFS hang), blocking here would
	// trap the render goroutine so Stop()'s doneCh never fires, which in
	// turn freezes the event subscriber (which calls Stop from ToolEnd).
	// Skipping a single frame is harmless; the spinner resumes next tick.
	if !TryLockOutput() {
		return
	}
	_, _ = fmt.Fprint(a.w, "\r\033[K"+spinnerLine(spinnerFrames[frame], msg, elapsed, a.terminalWidth()))
	UnlockOutput()
}

// spinnerLine lays out one spinner row so it fits within width: a long
// message wrapped to a second physical row would leave stale frames behind,
// since \r only returns to the start of the bottom row.
func spinnerLine(frame, msg string, elapsed time.Duration, width int) string {
	if lead, label, ok := strings.Cut(msg, toolRowSlot); ok {
		return toolRowLine(frame, lead, label, elapsed, width)
	}
	suffix := fmt.Sprintf(" (%.1fs)", elapsed.Seconds())
	const overhead = 2 // spinner frame + space
	switch {
	case width >= overhead+displayWidth(suffix)+1:
		return frame + " " + truncateLinePreservingANSI(msg, width-overhead-displayWidth(suffix)) + suffix
	case width >= overhead+1:
		return frame + " " + truncateLinePreservingANSI(msg, width-overhead)
	default:
		return frame
	}
}

// toolRowSlot marks where the spinner goes in a ToolRow message.
const toolRowSlot = "\x1f"

// ToolRow builds a spinner message laid out like the tool's end line: lead,
// then the spinner in the column the end line's glyph takes, then label and
// a dim " · 1.2s" duration. Completion then swaps only the glyph and the
// duration.
func ToolRow(lead, label string) string {
	return lead + toolRowSlot + label
}

func toolRowLine(frame, lead, label string, elapsed time.Duration, width int) string {
	head := lead + frame + " "
	suffix := fmt.Sprintf(" %s· %.1fs%s", Esc(ColorDim), elapsed.Seconds(), Esc(ColorReset))
	switch budget := width - displayWidth(head); {
	case budget >= displayWidth(suffix)+1:
		return head + truncateLinePreservingANSI(label, budget-displayWidth(suffix)) + suffix
	case budget >= 1:
		return head + truncateLinePreservingANSI(label, budget)
	default:
		return truncateLinePreservingANSI(head, width)
	}
}

// terminalWidth returns the column count to budget the rendered line against.
// It uses widthOverride when set (mainly for tests), otherwise queries the
// underlying *os.File's fd via term.GetSize, falling back to 80 when the
// writer isn't a *os.File or the size can't be determined.
func (a *ActivityIndicator) terminalWidth() int {
	if a.widthOverride > 0 {
		return a.widthOverride
	}
	if f, ok := a.w.(*os.File); ok {
		if w, _, err := term.GetSize(int(f.Fd())); err == nil && w > 0 {
			return w
		}
	}
	return 80
}

// sanitizeLine strips newlines and carriage returns so the spinner always
// renders on a single row.
func sanitizeLine(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '\n' || r == '\r' {
			continue
		}
		out = append(out, r)
	}
	return string(out)
}
