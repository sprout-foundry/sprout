//go:build !js

package tools

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestSyncBuffer_ConcurrentWrites exercises syncBuffer under concurrent
// writers to confirm it is race-free under `go test -race`. A plain
// bytes.Buffer would trip the race detector here. This is the regression
// guard for the streaming-output path in runShellCommand, where stdout and
// stderr goroutines write to the buffer via io.MultiWriter simultaneously.
//
// Run with: go test -race -run TestSyncBuffer_ConcurrentWrites ./pkg/agent_tools/
func TestSyncBuffer_ConcurrentWrites(t *testing.T) {
	const writers = 4
	const writesPerGoroutine = 200

	var buf syncBuffer
	var wg sync.WaitGroup
	wg.Add(writers)

	for i := 0; i < writers; i++ {
		go func() {
			defer wg.Done()
			for j := 0; j < writesPerGoroutine; j++ {
				// io.MultiWriter calls Write on each constituent writer; a
				// non-trivial payload exercises the buffer's internal growth.
				buf.Write([]byte("line of output data that forces buffer growth\n"))
			}
		}()
	}

	wg.Wait()

	// The buffer is bounded, so the full stream is not retained; every
	// write must still be accepted (io.MultiWriter treats a short write
	// as an error) and the buffer must report the true total. This payload
	// stays under the capture limit, so it pins Len() accounting and race
	// safety — truncation is covered by shell_capture_test.go.
	wantBytes := int64(writers * writesPerGoroutine * len("line of output data that forces buffer growth\n"))
	if got := buf.c.Len(); got != wantBytes {
		t.Fatalf("expected %d bytes accepted, got %d", wantBytes, got)
	}
	got := buf.String()
	if !strings.Contains(got, "line of output data that forces buffer growth") {
		t.Fatalf("expected retained output to contain the written lines, got %q", got)
	}
}

// TestRunShellCommand_Streaming_NoRace runs runShellCommand in streaming mode
// with a command that emits to both stdout and stderr concurrently, under the
// race detector. Before the fix, the streaming path used a plain bytes.Buffer
// shared between two goroutines, which is a documented data race.
//
// Run with: go test -race -run TestRunShellCommand_Streaming_NoRace ./pkg/agent_tools/
func TestRunShellCommand_Streaming_NoRace(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping streaming race test in short mode")
	}

	// Emit interleaved bursts to stdout and stderr from backgrounded
	// subshells so both pipes are active simultaneously. The `yes`-style
	// loop with a bounded counter keeps it deterministic and fast.
	cmd := `for i in $(seq 1 50); do echo "stdout $i"; echo "stderr $i" >&2; done`

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	output, err := runShellCommand(ctx, cmd, true)
	if err != nil {
		t.Fatalf("runShellCommand streaming failed: %v", err)
	}

	// Sanity: both streams were captured.
	if !strings.Contains(output, "stdout 1") {
		t.Errorf("expected stdout output captured, got: %s", output)
	}
	if !strings.Contains(output, "stderr 1") {
		t.Errorf("expected stderr output captured, got: %s", output)
	}
	// All 50 lines from each stream should be present (100 total lines).
	if got := strings.Count(output, "stdout "); got != 50 {
		t.Errorf("expected 50 stdout lines, got %d", got)
	}
}

// TestRunShellCommand_Streaming_ConcurrentInvocations runs multiple streaming
// commands concurrently to stress the race detector further. Each call has its
// own output buffer, but the test confirms no shared-state races exist in the
// function itself.
func TestRunShellCommand_Streaming_ConcurrentInvocations(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping concurrent streaming test in short mode")
	}

	const concurrency = 8
	var wg sync.WaitGroup
	wg.Add(concurrency)
	errs := make([]error, concurrency)

	for i := 0; i < concurrency; i++ {
		i := i
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cmd := `for j in $(seq 1 20); do echo "out"; echo "err" >&2; done`
			_, errs[i] = runShellCommand(ctx, cmd, true)
		}()
	}

	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("concurrent streaming call %d failed: %v", i, err)
		}
	}
}

// TestBackgroundedCommand_Adoptable_Returns — a backgrounded command
// (`echo before; sleep 30 &`) must return in seconds with the output printed
// before the background fork: the shell exits immediately and the caller
// must not wait for the grandchild.
func TestBackgroundedCommand_Adoptable_Returns(t *testing.T) {
	bpm := NewBackgroundProcessManager()
	defer bpm.Close()

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(10*time.Second))
	defer cancel()
	ctx = WithBackgroundProcessManager(ctx, bpm)

	start := time.Now()
	output, err := runShellCommandAdoptable(ctx, "echo before; sleep 30 &", bpm)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("runShellCommandAdoptable failed: %v", err)
	}
	if elapsed > 5*time.Second {
		t.Errorf("backgrounded command held the call for %v; expected under 5s", elapsed)
	}
	if !strings.Contains(output, "before") {
		t.Errorf("expected earlier output to be captured, got: %s", output)
	}
}

// TestBackgroundedCommand_Streaming_Returns — the streaming path returns with
// the output printed before the backgrounded grandchild, not after it.
func TestBackgroundedCommand_Streaming_Returns(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	start := time.Now()
	output, err := runShellCommand(ctx, "echo before; sleep 30 &", true)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("runShellCommand streaming failed: %v", err)
	}
	if elapsed > 5*time.Second {
		t.Errorf("backgrounded command held the call for %v; expected under 5s", elapsed)
	}
	if !strings.Contains(output, "before") {
		t.Errorf("expected earlier output to be captured, got: %s", output)
	}
}

// TestForegroundCommand_Returns — a foreground sleep must return after the
// sleep, not immediately, with its exit status.
func TestForegroundCommand_Returns(t *testing.T) {
	bpm := NewBackgroundProcessManager()
	defer bpm.Close()

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(20*time.Second))
	defer cancel()
	ctx = WithBackgroundProcessManager(ctx, bpm)

	start := time.Now()
	output, err := runShellCommandAdoptable(ctx, "sleep 3", bpm)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("runShellCommandAdoptable failed: %v", err)
	}
	if elapsed < 2*time.Second {
		t.Errorf("foreground sleep returned after %v; expected ~3s", elapsed)
	}
	if elapsed > 6*time.Second {
		t.Errorf("foreground sleep returned after %v; expected ~3s", elapsed)
	}
	if !strings.Contains(output, "SUCCESS") {
		t.Errorf("foreground sleep should report SUCCESS: %s", output)
	}
}

// TestStreaming_LargeOutput_NotTruncated is the regression guard for the
// os/exec anti-pattern the review flagged: the streaming path used to call
// cmd.Wait() while its caller-owned io.Copy goroutines were still reading
// the pipe, so Wait closed the parent ends and discarded bytes buffered in
// the kernel pipe (~64KB). Now the path assigns io.Writers directly so
// os/exec owns the copy, and WaitDelay bounds the wait — the returned
// output must contain the tail of a multi-hundred-KB stream.
func TestStreaming_LargeOutput_NotTruncated(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	// ~1.5MB of output; the pre-fix code captured ~64KB from this command.
	output, err := runShellCommand(ctx, "for i in $(seq 1 60000); do echo line$i; done", true)
	if err != nil {
		t.Fatalf("runShellCommand streaming failed: %v", err)
	}
	if !strings.Contains(output, "line60000") {
		t.Errorf("expected tail of stream captured, got last 200 bytes: %s", tailOf(output, 200))
	}
}

func tailOf(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
