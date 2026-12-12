//go:build !js && !windows

package appcheck

import (
	"os"
	"strings"
	"testing"
	"time"
)

// Once the process exits, wait returns with all of its output in the log.
func TestHostProcessWaitReturnsAfterExit(t *testing.T) {
	log := &logSink{}
	p, err := startHostProcess("sh", []string{"-c", "echo ready; echo done >&2"}, t.TempDir(), os.Environ(), log)
	if err != nil {
		t.Fatal(err)
	}
	waited := make(chan struct{})
	go func() {
		p.wait()
		close(waited)
	}()
	select {
	case <-waited:
	case <-time.After(10 * time.Second):
		p.stop(time.Second)
		t.Fatal("wait did not return after the process exited")
	}
	if got := log.String(); !strings.Contains(got, "ready") || !strings.Contains(got, "done") {
		t.Errorf("log = %q", got)
	}
}
