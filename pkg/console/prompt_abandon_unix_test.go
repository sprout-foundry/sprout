//go:build unix && !js

package console

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/require"
)

func openTestPTY(t *testing.T) (master, slave *os.File) {
	t.Helper()
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("no pty available: %v", err)
	}
	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })
	return master, slave
}

// echoReader collects everything the terminal echoes back to the master.
type echoReader struct {
	mu  sync.Mutex
	buf strings.Builder
}

func startEchoReader(master *os.File) *echoReader {
	e := &echoReader{}
	go func() {
		chunk := make([]byte, 256)
		for {
			n, err := master.Read(chunk)
			e.mu.Lock()
			e.buf.Write(chunk[:n])
			e.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	return e
}

// after returns what was echoed once d has passed.
func (e *echoReader) after(d time.Duration) string {
	time.Sleep(d)
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.buf.String()
}

// A credential prompt cancelled mid-entry returns promptly and restores
// echo — term.ReadPassword blocked in read(2) past the cancel and kept
// taking the keystrokes meant for the REPL.
func TestReadHiddenLineCtx_CancelRestoresEchoAndReturns(t *testing.T) {
	master, slave := openTestPTY(t)
	echo := startEchoReader(master)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := readHiddenLineCtx(ctx, slave)
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("hidden read ignored cancellation")
	}
	_, _ = master.WriteString("visible")
	require.Contains(t, echo.after(150*time.Millisecond), "visible", "echo must be restored")
}

func TestReadHiddenLineCtx_ReadsWithoutEcho(t *testing.T) {
	master, slave := openTestPTY(t)
	echo := startEchoReader(master)
	got := make(chan string, 1)
	go func() {
		s, _ := readHiddenLineCtx(context.Background(), slave)
		got <- s
	}()
	time.Sleep(100 * time.Millisecond) // let echo go off before typing
	_, _ = master.WriteString("s3cret\n")

	select {
	case s := <-got:
		require.Equal(t, "s3cret", s)
	case <-time.After(2 * time.Second):
		t.Fatal("hidden read never returned")
	}
	require.NotContains(t, echo.after(150*time.Millisecond), "s3cret", "the secret was echoed")
}

// An abandoned prompt discards the unfinished line, so the next reader does
// not receive it as its own input, and ends the open prompt row.
func TestAbandonPrompt_DiscardsUnfinishedLine(t *testing.T) {
	master, slave := openTestPTY(t)
	_, _ = master.WriteString("half-typed")
	time.Sleep(50 * time.Millisecond)

	var out strings.Builder
	abandonPrompt(&out, slave, context.DeadlineExceeded)
	require.True(t, strings.HasPrefix(out.String(), "\n"), "the note starts on a fresh row")
	require.Contains(t, out.String(), "timed out")

	_, _ = master.WriteString("next\n")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	line, err := readLineCtx(ctx, int(slave.Fd()), slave) //nolint:gosec // G115: fd fits in int
	require.NoError(t, err)
	require.Equal(t, "next", line, "the abandoned keystrokes leaked into the next read")
}
