//go:build !js

package tools

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"github.com/sprout-foundry/sprout/pkg/filesystem"
	"github.com/sprout-foundry/sprout/pkg/utils/shellexec"
)

// shellWaitDelay bounds how long cmd.Wait returns after the shell process
// exits when a backgrounded grandchild inherits the output pipes and holds
// them open. Without a bound, the tool call would wait until the grandchild
// exits — a `cmd &` would block the call for the grandchild's entire
// lifetime. A short bound (2s) keeps the call returning in seconds while
// still giving well-behaved commands enough time to flush before the pipe
// closes.
const shellWaitDelay = 2 * time.Second

// manualPipes is a pair of stdout/stderr pipes for the password-scanner
// path. The child's write ends are wired directly as cmd.Stdout/cmd.Stderr
// *os.File values (not os/exec-owned StdoutPipe), so the parent write ends
// stay open until the shell exits and the parent read ends can be closed
// later if a backgrounded grandchild holds the child ends open — the two
// levers the password path needs to drain every byte the shell wrote
// without the os/exec anti-pattern.
type manualPipes struct {
	stdoutR *os.File
	stdoutW *os.File
	stderrR *os.File
	stderrW *os.File
}

// startManualPipes creates the four ends of the stdout/stderr pipes.
func startManualPipes() (*manualPipes, error) {
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("create stdout pipe: %w", err)
	}
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		_ = stdoutR.Close()
		_ = stdoutW.Close()
		return nil, fmt.Errorf("create stderr pipe: %w", err)
	}
	return &manualPipes{
		stdoutR: stdoutR,
		stdoutW: stdoutW,
		stderrR: stderrR,
		stderrW: stderrW,
	}, nil
}

// syncBuffer is a bytes.Buffer guarded by a Mutex. It backs the early-output
// snapshot in runShellCommandAdoptable, where the cmd's stdout/stderr pipe
// goroutines keep Write()ing concurrently with the main goroutine's String()
// read on the background-promotion path (cmd.Wait() has not returned yet), so
// a plain bytes.Buffer would race.
//
// The buffer is bounded: it retains at most captureHeadBytes + captureTailBytes
// and counts the rest. A promoted command keeps writing into it long after the
// tool call returned, so an unbounded buffer would grow with the command's
// entire output — the very allocation this bound exists to prevent.
type syncBuffer struct {
	mu sync.Mutex
	c  BoundedCapture
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.c.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.c.String()
}

// extractExitCode extracts the exit code from an error, if it's an exit error.
// Returns 0 if the error is nil or not an exit error.
func extractExitCode(err error) int {
	if err == nil {
		return 0
	}
	if exitError, ok := err.(*exec.ExitError); ok {
		if status, ok := exitError.Sys().(syscall.WaitStatus); ok {
			if status.Signaled() {
				// Shell convention: signal deaths report 128+N. The raw
				// -1 that ExitStatus() returns for signal kills reads as
				// "unknown" in wakeup notifications and can't be
				// distinguished from "not yet exited".
				return 128 + int(status.Signal())
			}
			return status.ExitStatus()
		}
	}
	return 0
}

// runShellCommand is the native (os/exec) implementation of shell command
// execution. The js/wasm variant in shell_js.go routes through wasmshell.
func runShellCommand(ctx context.Context, command string, streamOutput bool) (string, error) {
	if streamOutput {
		// STREAMING MODE: Stream output to the terminal and capture it for
		// the return value. Assign io.Writers directly (rather than
		// StdoutPipe + caller-owned copy goroutines) so os/exec owns the
		// copy and can bound it on exit: Wait closes the pipes only after
		// the copy goroutines finish or WaitDelay expires, so bytes
		// buffered in the kernel pipe are not discarded when a shell
		// exits while a backgrounded grandchild still holds the pipes open.
		cmd := shellexec.CommandContext(ctx, command)

		if wd := filesystem.ProjectFolderFromContext(ctx); wd != "" {
			cmd.Dir = wd
		} else if wd, err := os.Getwd(); err == nil {
			cmd.Dir = wd
		}

		// Buffer to capture output for return value. Must be concurrency-safe:
		// os/exec's copy goroutines write to it concurrently. Bounded: a
		// streaming command (tail -f, a build log) can produce unbounded
		// output, and only the head and tail are ever returned.
		var outputBuf BoundedCapture
		cmd.Stdout = io.MultiWriter(os.Stdout, &outputBuf)
		cmd.Stderr = io.MultiWriter(os.Stderr, &outputBuf)

		// A backgrounded grandchild holds the child's pipes open after the
		// shell exits; WaitDelay bounds the wait so the call returns once
		// the shell exits instead of blocking for the grandchild's lifetime.
		cmd.WaitDelay = shellWaitDelay

		waitErr := cmd.Run()

		// Get the exit code for status reporting
		exitCode := extractExitCode(waitErr)

		// Build the final output with status header
		finalOutput := buildShellOutputWithStatus(outputBuf.String(), command, exitCode, waitErr)

		// Shell tool execution is always successful as long as we can run the command
		// Non-zero exit codes are normal command outcomes, not tool failures
		// The output includes the command's stderr and exit status information
		return finalOutput, nil
	}

	// SILENT MODE: Capture output without streaming (for LLM tool calls)
	// The adoptable path handles both background-on-timeout (BPM) AND
	// password-prompt detection (when a PasswordPrompter is in context).
	// This is a single unified path — no ordering issue between the two
	// checks. When no BPM is available, fall through to the password-aware
	// or standard CombinedOutput path.
	if bpm := BackgroundProcessManagerFromContext(ctx); bpm != nil {
		return runShellCommandAdoptable(ctx, command, bpm)
	}

	// No BPM available — use password-aware path if a prompter is present,
	// otherwise fall back to a bounded capture.
	if pp := PasswordPrompterFromContext(ctx); pp != nil {
		return runShellCommandWithPasswordSupport(ctx, command, pp)
	}

	// Fallback: no BPM available, use standard CommandContext (kills on cancel)
	cmd := shellexec.CommandContext(ctx, command)

	if wd := filesystem.ProjectFolderFromContext(ctx); wd != "" {
		cmd.Dir = wd
	} else if wd, err := os.Getwd(); err == nil {
		cmd.Dir = wd
	}

	// A backgrounded grandchild inherits the output file and could hold it
	// open forever; WaitDelay bounds the wait so the tool call returns once
	// the shell exits.
	cmd.WaitDelay = shellWaitDelay

	// Capture combined stdout and stderr through a bounded buffer. This path
	// has no promotion and no timeout of its own, so a command that writes
	// faster than it is killed can produce arbitrarily much output; keeping
	// only the head and tail bounds the allocation regardless.
	var output BoundedCapture
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()

	// Get the exit code for status reporting
	exitCode := extractExitCode(err)

	// Build the final output with status header
	finalOutput := buildShellOutputWithStatus(output.String(), command, exitCode, err)

	return finalOutput, nil
}

// runShellCommandAdoptable executes a command that can be promoted to background
// on timeout. Instead of using CommandContext (which kills on cancel), it uses
// plain exec.Command and manually monitors context cancellation. If the context
// deadline is exceeded, the running process is adopted into the BackgroundProcessManager.
//
// When a PasswordPrompter is provided, the command's stdout/stderr are read
// via pipes with password-prompt detection (sudo, passwd, etc.) instead of
// being assigned directly to an io.Writer. This ensures sudo commands get the
// interactive password prompt regardless of whether a BPM is available.
func runShellCommandAdoptable(ctx context.Context, command string, bpm *BackgroundProcessManager) (string, error) {
	pp := PasswordPrompterFromContext(ctx)

	cmd := shellexec.Command(command) // NOT CommandContext — we control lifecycle

	if wd := filesystem.ProjectFolderFromContext(ctx); wd != "" {
		cmd.Dir = wd
	} else if wd, err := os.Getwd(); err == nil {
		cmd.Dir = wd
	}

	deadline := shellToolDeadline(ctx)

	// Refuse a second copy of a command that is still running here (usually
	// the first copy of this very command, promoted when it hit its
	// deadline and still building). Starting it again is what turns a busy
	// machine into an unresponsive one. The tool result is the message, not
	// an error: nothing failed, and the agent has a running session to wait on.
	//
	// The reservation also covers the command from here until it exits or is
	// promoted, so a background=true call for the same command issued while
	// this run is in flight is refused instead of doubling the load.
	promise, busyID, elapsed, busy := bpm.CommandPromise(command, cmd.Dir)
	if busy {
		return duplicateCommandMessage(busyID, elapsed), nil
	}
	// The reservation is released on every return below except promotion,
	// which claims it as the session that continues the same command.
	claimed := false
	defer func() {
		if !claimed {
			bpm.ReleaseCommandPromise(promise)
		}
	}()

	// Set process group so we can kill the entire group on stop
	setProcessGroup(cmd)

	// Create temp output file for potential background adoption
	outputFile, err := os.CreateTemp("", "sprout-bg-*.output")
	if err != nil {
		return "", fmt.Errorf("create temp output file: %w", err)
	}
	outputPath := outputFile.Name()

	// Write to both the temp file and a mutex-guarded buffer (for the
	// early-output snapshot if we promote to background mid-run, where
	// the cmd's pipe goroutines are still writing concurrently).
	var outputBuf syncBuffer
	writer := io.MultiWriter(outputFile, &outputBuf)

	// Variable to hold the password scanner (nil when no prompter).
	var ps *passwordScanner
	// closePipeWrites closes the parent write ends of the manual pipes.
	// It is a no-op for the non-password path, where the pipes are owned
	// by os/exec.
	var closePipeWrites = func() {}

	if pp != nil {
		// Password-aware path: use manual pipes + scanner instead of
		// assigning writers directly. Manual pipes (not os/exec-owned
		// StdoutPipe) so the parent write ends stay open until the shell
		// has exited — the scanner goroutines read the parent ends and
		// drain every byte the shell wrote, without a Wait that would
		// close the pipes and discard buffered output. The scanner tees
		// output to the same MultiWriter so background adoption captures
		// all output.
		pipes, pipeErr := startManualPipes()
		if pipeErr != nil {
			_ = outputFile.Close()
			_ = os.Remove(outputPath)
			return "", pipeErr
		}
		// Wire the child's stdout/stderr to the parent's manually-created
		// pipes: the parent write ends are closed after the shell exits,
		// so the scanners see EOF and drain every byte the shell wrote.
		cmd.Stdout = pipes.stdoutW
		cmd.Stderr = pipes.stderrW
		var psErr error
		ps, psErr = newPasswordScanner(cmd, pp, fmt.Sprintf("%s needs your password", command), writer, pipes.stdoutR, pipes.stderrR)
		if psErr != nil {
			_ = pipes.stdoutW.Close()
			_ = pipes.stderrW.Close()
			_ = pipes.stdoutR.Close()
			_ = pipes.stderrR.Close()
			outputFile.Close()
			os.Remove(outputPath)
			return "", psErr
		}
		closePipeWrites = func() {
			_ = pipes.stdoutW.Close()
			_ = pipes.stderrW.Close()
		}
	} else {
		// Non-password path: assign writers directly (original behavior).
		cmd.Stdout = writer
		cmd.Stderr = writer
		// WaitDelay bounds how long cmd.Wait returns after the shell process
		// exits when a backgrounded grandchild inherited the pipes and holds
		// them open. The password-scanner path reads its pipes manually, so
		// WaitDelay has no effect there; ps.Wait's EOF-or-error drain
		// covers the same case.
		cmd.WaitDelay = shellWaitDelay
		closePipeWrites = func() {}
	}

	// Start the process
	if err := cmd.Start(); err != nil {
		closePipeWrites()
		if ps != nil {
			ps.ForceClose()
		}
		outputFile.Close()
		os.Remove(outputPath)
		return "", fmt.Errorf("start command: %w", err)
	}

	// Wait for command completion OR context cancellation. The shell's
	// stdout/stderr are manual pipes (not os/exec-owned), so cmd.Wait()
	// does not close them — this is what lets the scanner goroutines
	// drain every byte the shell wrote before we return. The grandchild
	// case (a backgrounded child holding the child ends open) never
	// reaches EOF on the pipes; close the parent write ends when the
	// shell exits and bound the wait with a grace timer so the scanners
	// return even when the grandchild keeps the child ends open.
	waitCh := make(chan error, 1)
	go func() {
		waitErr := cmd.Wait()
		// The child has exited — close the parent write ends so the
		// scanners see EOF and drain the pipe buffers. Done here (not in
		// the caller) so it also fires on the background-promotion path,
		// where the scanners outlive the tool call.
		closePipeWrites()
		waitCh <- waitErr
	}()

	// When a password scanner is active, wait for the pipe goroutines to
	// finish draining before reading outputBuf or closing the temp file.
	// The goroutines finish when both pipes EOF — after the shell exits
	// and the parent write ends are closed, or, if a grandchild inherited
	// the child ends, when the grace timer expires and we close the parent
	// read ends. For the non-password path (writers owned by os/exec)
	// there is no scanner to wait on.
	scannerDone := make(chan struct{})
	if ps != nil {
		go func() {
			ps.Wait()
			close(scannerDone)
		}()
	} else {
		close(scannerDone)
	}

	// drainScanners waits for the scanner goroutines to finish draining,
	// bounded by a grace timer. The scanners finish on EOF after the shell
	// exits and the parent write ends are closed; a backgrounded grandchild
	// that holds the child ends open never reaches EOF, so on timeout we
	// force-close the parent read ends to unblock the scanners. After the
	// drain, the parent ends are closed unconditionally so no fds leak.
	drainScanners := func() {
		if ps == nil {
			return
		}
		timer := time.NewTimer(shellWaitDelay)
		defer timer.Stop()
		select {
		case <-scannerDone:
		case <-timer.C:
			ps.ForceClose()
			<-scannerDone
		}
		ps.ForceClose()
		ps.CloseStdin()
	}

	select {
	case <-ctx.Done():
		if ctx.Err() == context.DeadlineExceeded {
			// Tool deadline hit — promote to background instead of killing.
			// waitCh is handed to AdoptProcess so the background session
			// reuses the same Wait.
			sessionID, adoptErr := bpm.AdoptProcess(cmd, outputPath, command, cmd.Dir, waitCh)
			if adoptErr == nil {
				// The same command is now a running background session.
				bpm.ClaimCommandPromise(promise, sessionID)
				claimed = true
				// Do NOT wait for scannerDone here. The process keeps
				// running after adoption — its pipes stay open and the
				// scanner goroutines remain blocked on reader.Read().
				// They'll exit eventually when the BPM terminates the
				// process. The outputBuf snapshot we have is sufficient
				// for the promotion message.
				return formatBackgroundPromotionMessage(sessionID, command, deadline, outputBuf.String()), nil
			}
			// Adoption failed — close our handle and clean up
			_ = cmd.Process.Kill()
			<-waitCh // reap the zombie; the waitCh goroutine closes the parent write ends
			drainScanners()
			outputFile.Close()
			os.Remove(outputPath)
			return "", fmt.Errorf("command timed out and background promotion failed: %w", adoptErr)
		}

		// Non-deadline cancellation (user Ctrl+C) — kill the process
		_ = cmd.Process.Kill()
		<-waitCh // reap the zombie; the waitCh goroutine closes the parent write ends
		drainScanners()
		outputFile.Close()
		os.Remove(outputPath)
		return "", ctx.Err()
	case waitErr := <-waitCh:
		// Shell exited; the waitCh goroutine already closed the parent
		// write ends so the scanners see EOF. The scanners may still be
		// draining, so wait for them (bounded for the grandchild case)
		// before reading outputBuf.
		drainScanners()

		_ = outputFile.Close()
		_ = os.Remove(outputPath) // clean up temp file

		exitCode := extractExitCode(waitErr)

		output := outputBuf.String()
		if ps != nil {
			// Redact password from captured output.
			if pwd := ps.Password(); pwd != "" {
				output = redactPassword(output, pwd)
			}
		}

		finalOutput := buildShellOutputWithStatus(output, command, exitCode, waitErr)
		return finalOutput, nil
	}
}
