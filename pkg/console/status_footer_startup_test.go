package console

import (
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/testutil/vtscreen"
)

// startFooterOver starts a footer over an emulated terminal that already shows
// the given shell lines, the cursor on the row below them, as a terminal
// reports it to the startup probe.
func startFooterOver(t *testing.T, cols, rows int, shell []string) (*StatusFooter, *vtscreen.Screen) {
	t.Helper()
	ResetTranscriptMirror()
	t.Cleanup(ResetTranscriptMirror)
	scr := vtscreen.New(cols, rows)
	for _, l := range shell {
		_, _ = scr.WriteString(l + "\r\n")
	}
	row, col := scr.Cursor()

	oldFlavor, oldCursor := probeOverride, cursorProbeOverride
	probeOverride = func() bool { return false }
	cursorProbeOverride = func() (screenCell, bool) { return screenCell{row: row, col: col}, true }
	t.Cleanup(func() { probeOverride, cursorProbeOverride = oldFlavor, oldCursor; resetFlavorCache() })

	f := &StatusFooter{
		w:           scr,
		isTTY:       true,
		fd:          -1,
		steerCursor: -1,
		source:      &stubSource{model: "stub", limit: 128000, workdir: "/work"},
	}
	SetGeometryForTest(f, cols, rows)
	RegisterGlobalStatusFooter(f)
	t.Cleanup(func() { RegisterGlobalStatusFooter(nil) })
	f.Start()
	t.Cleanup(f.Stop)
	return f, scr
}

// The session's first lines follow the shell's directly: no band of blank
// rows between them on screen, and so none left behind in scrollback.
func TestStartJoinsExistingLinesToTheTranscript(t *testing.T) {
	_, scr := startFooterOver(t, 80, 24, []string{"$ sprout", "Web UI available"})
	WriteTranscriptTo(scr, "BANNER\n")

	lines := strings.Split(scr.AllText(), "\n")
	at := func(s string) int {
		for i, l := range lines {
			if strings.Contains(l, s) {
				return i
			}
		}
		t.Fatalf("%q missing:\n%s", s, scr.Dump())
		return -1
	}
	shell, web, banner := at("$ sprout"), at("Web UI available"), at("BANNER")
	if web != shell+1 || banner != web+1 {
		t.Fatalf("blank rows between the shell's lines and the session's (rows %d, %d, %d):\n%s",
			shell, web, banner, scr.Dump())
	}
	if !scr.CursorInRegion() {
		t.Fatalf("cursor left outside the scroll region:\n%s", scr.Dump())
	}
}

// A terminal already full to its last row: the footer's rows must not be
// drawn over the shell's last lines.
func TestStartOnAFullScreenKeepsTheLastLines(t *testing.T) {
	var shell []string
	for i := range 24 {
		shell = append(shell, "SHELL-"+string(rune('A'+i)))
	}
	_, scr := startFooterOver(t, 80, 24, shell)
	WriteTranscriptTo(scr, "BANNER\n")

	all := scr.AllText()
	for _, l := range shell {
		if !strings.Contains(all, l) {
			t.Fatalf("%s was drawn over by the footer:\n%s", l, scr.Dump())
		}
	}
	lines := strings.Split(all, "\n")
	for i, l := range lines {
		if strings.Contains(l, "BANNER") && !strings.Contains(lines[i-1], "SHELL-X") {
			t.Fatalf("the banner does not follow the shell's last line:\n%s", scr.Dump())
		}
	}
}

// The startup probe learns where the cursor stands from the same round trip
// that fingerprints the terminal.
func TestProbeTerminalReadsTheCursor(t *testing.T) {
	if !canReadTTYReply {
		t.Skip("no TTY reply reader on this platform")
	}
	master, slave := openRawPty(t)
	go func() {
		buf := make([]byte, 64)
		var seen string
		for {
			n, err := master.Read(buf)
			if err != nil || n == 0 {
				return
			}
			seen += string(buf[:n])
			if strings.Contains(seen, "\033[6n") && strings.Contains(seen, "\033[>c") {
				_, _ = master.Write([]byte("\033[5;7R\033[>41;380;0c"))
				return
			}
		}
	}()
	termux, cursor := probeTerminal(slave.Fd(), slave)
	if termux {
		t.Error("an xterm DA2 reply was taken for Termux")
	}
	if cursor == nil || *cursor != (screenCell{row: 5, col: 7}) {
		t.Fatalf("cursor = %+v, want row 5 col 7", cursor)
	}
}

func TestParseCursorReport(t *testing.T) {
	for reply, want := range map[string]*screenCell{
		"\033[12;1R\033[>0;10;1c": {row: 12, col: 1},
		"typed\033[3;40R":         {row: 3, col: 40},
		"\033[>41;320;0c":         nil,
		"\033[0;1R":               nil,
	} {
		got := parseCursorReport(reply)
		if (got == nil) != (want == nil) || got != nil && *got != *want {
			t.Errorf("parseCursorReport(%q) = %+v, want %+v", reply, got, want)
		}
	}
}
