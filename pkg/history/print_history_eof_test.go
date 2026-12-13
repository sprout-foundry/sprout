package history

import (
	"bufio"
	"strings"
	"testing"
	"time"
)

// setupEOFTestDirs installs a temp changes dir and restores the original
// paths after the test so other tests in the package see the pristine
// global paths.
func setupEOFTestDirs(t *testing.T) string {
	t.Helper()
	oldChanges, oldRevisions := getPathsForTesting()
	t.Cleanup(func() { setPathsForTesting(oldChanges, oldRevisions) })
	changesDir, _ := setupHistoryDirs(t)
	return changesDir
}

// TestPrintRevisionHistory_EOFReturnsCleanly guards the eof-spin regression:
// a reader at EOF must exit the interactive loop instead of spinning on an
// empty read forever.
func TestPrintRevisionHistory_EOFReturnsCleanly(t *testing.T) {
	changesDir := setupEOFTestDirs(t)
	createChangeDir(t, changesDir, "eofhash", "rev-eof", time.Now())

	done := make(chan error, 1)
	go func() {
		done <- PrintRevisionHistoryWithReader(bufio.NewReader(strings.NewReader("")))
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("PrintRevisionHistoryWithReader: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PrintRevisionHistoryWithReader spun forever on EOF stdin")
	}
}

// TestPrintRevisionHistory_ExitInputReturnsCleanly confirms an explicit "x"
// exit still works.
func TestPrintRevisionHistory_ExitInputReturnsCleanly(t *testing.T) {
	changesDir := setupEOFTestDirs(t)
	createChangeDir(t, changesDir, "exit-hash", "rev-exit", time.Now())

	done := make(chan error, 1)
	go func() {
		done <- PrintRevisionHistoryWithReader(bufio.NewReader(strings.NewReader("x\n")))
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("PrintRevisionHistoryWithReader: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PrintRevisionHistoryWithReader did not exit on 'x'")
	}
}

// TestPrintRevisionHistory_FullLineThenEOFReturnsCleanly asserts that a reader
// returning a full line then EOF still terminates.
func TestPrintRevisionHistory_FullLineThenEOFReturnsCleanly(t *testing.T) {
	changesDir := setupEOFTestDirs(t)
	createChangeDir(t, changesDir, "eofline-hash", "rev-eof-line", time.Now())

	done := make(chan error, 1)
	go func() {
		done <- PrintRevisionHistoryWithReader(bufio.NewReader(strings.NewReader("b\n")))
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("PrintRevisionHistoryWithReader: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("PrintRevisionHistoryWithReader spun forever after one line")
	}
}
