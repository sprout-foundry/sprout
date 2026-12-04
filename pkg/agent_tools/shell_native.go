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
		// STREAMING MODE: Use pipes for real-time output
		// Use exec.CommandContext to respect context cancellation
		cmd := shellexec.CommandContext(ctx, command)

		if wd := filesystem.ProjectFolderFromContext(ctx); wd != "" {
			cmd.Dir = wd
		} else if wd, err := os.Getwd(); err == nil {
			cmd.Dir = wd
		}

		// Get pipes for stdout and stderr
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return "", fmt.Errorf("get stdout pipe: %w", err)
		}
		stderr, err := cmd.StderrPipe()
		if err != nil {
			return "", fmt.Errorf("get stderr pipe: %w", err)
		}

		// Start the command
		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("start command: %w", err)
		}

		// Buffer to capture output for return value. Must be concurrency-safe:
		// stdout and stderr goroutines write to it simultaneously via io.MultiWriter.
		// Bounded: a streaming command (tail -f, a build log) can produce
		// unbounded output, and only the head and tail are ever returned.
		var outputBuf BoundedCapture

		// Stream stdout and stderr in real-time
		// Use goroutines to handle both concurrently
		var wg sync.WaitGroup
		wg.Add(2)

		// Copy stdout to both terminal and buffer
		go func() {
			defer wg.Done()
			io.Copy(io.MultiWriter(os.Stdout, &outputBuf), stdout)
		}()

		// Copy stderr to both terminal and buffer
		go func() {
			defer wg.Done()
			io.Copy(io.MultiWriter(os.Stderr, &outputBuf), stderr)
		}()

		// Wait for the shell to exit. CommandContext's watcher kills the
		// process on context cancellation; cmd.Wait closes the parent pipe
		// ends when it returns, which unblocks both copy goroutines even if
		// a backgrounded grandchild still holds the child-side ends open.
		waitErr := cmd.Wait()

		// Both copy goroutines must be done before the buffer is read;
		// Wait's pipe close (above) guarantees they finish even when a
		// grandchild inherited the pipes.
		wg.Wait()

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

	if pp != nil {
		// Password-aware path: use pipes + scanner instead of assigning
		// writers directly. The scanner tees output to the same MultiWriter
		// so background adoption captures all output.
		var psErr error
		ps, psErr = newPasswordScanner(cmd, pp, fmt.Sprintf("%s needs your password", command), writer)
		if psErr != nil {
			outputFile.Close()
			os.Remove(outputPath)
			return "", psErr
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
	}

	// Start the process
	if err := cmd.Start(); err != nil {
		outputFile.Close()
		os.Remove(outputPath)
		return "", fmt.Errorf("start command: %w", err)
	}

	// Wait for command completion OR context cancellation
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	// When a password scanner is active, we need to wait for the pipe
	// goroutines to finish draining before we can safely read outputBuf
	// or close the temp file. The goroutines finish when both pipes EOF,
	// which happens when the process exits (waitCh fires) or is killed.
	scannerDone := make(chan struct{})
	if ps != nil {
		go func() {
			ps.Wait()
			close(scannerDone)
		}()
	} else {
		close(scannerDone)
	}

	select {
	case waitErr := <-waitCh:
		// Command completed — wait for scanner goroutines to finish draining.
		// Wait closes the parent pipe ends, which unblocks the scanners even
		// if a backgrounded grandchild holds the child ends open.
		<-scannerDone

		outputFile.Close()
		os.Remove(outputPath) // clean up temp file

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

	case <-ctx.Done():
		if ctx.Err() == context.DeadlineExceeded {
			// Tool deadline hit — promote to background instead of killing.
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
			<-waitCh // reap the zombie
			<-scannerDone
			outputFile.Close()
			os.Remove(outputPath)
			return "", fmt.Errorf("command timed out and background promotion failed: %w", adoptErr)
		}

		// Non-deadline cancellation (user Ctrl+C) — kill the process
		_ = cmd.Process.Kill()
		<-waitCh // reap the zombie
		<-scannerDone
		outputFile.Close()
		os.Remove(outputPath)
		return "", ctx.Err()
	}
}
