package console

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

// AbandonPrompt closes a question the user never answered because its read
// was cancelled or timed out. The read happens in cooked mode, where a line
// typed without Enter waits in the tty's input queue; left there, the next
// reader (the steer box, the REPL prompt) receives it as its own input. The
// prompt row also ends without a newline, so the note moves the cursor to a
// fresh row before the next output lands on it.
func AbandonPrompt(w io.Writer, cause error) {
	abandonPrompt(w, os.Stdin, cause)
}

func abandonPrompt(w io.Writer, in *os.File, cause error) {
	_ = flushTTYInput(int(in.Fd())) //nolint:gosec // G115: fd fits in int
	note := "(no answer — cancelled)"
	if errors.Is(cause, context.DeadlineExceeded) {
		note = "(no answer — timed out)"
	}
	_, _ = fmt.Fprintf(w, "\n%s\n", dimIfColor(note))
}
