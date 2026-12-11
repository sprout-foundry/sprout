package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestProbeServerTools_ReportsRunningStoppedAndErrors(t *testing.T) {
	healthy := newMockMCPServer("healthy")
	healthy.running = true
	healthy.tools = []MCPTool{{Name: "tool1"}, {Name: "tool2"}}

	broken := newMockMCPServer("broken")
	broken.running = true
	broken.listToolsErr = errors.New("connection refused")

	stopped := newMockMCPServer("stopped")

	probes := ProbeServerTools(context.Background(), []MCPServer{stopped, broken, healthy})
	if len(probes) != 3 {
		t.Fatalf("expected 3 probes, got %d", len(probes))
	}

	// Sorted by name.
	if probes[0].Name != "broken" || probes[1].Name != "healthy" || probes[2].Name != "stopped" {
		t.Fatalf("unexpected order: %s", []string{probes[0].Name, probes[1].Name, probes[2].Name})
	}

	if probes[0].Error == "" || !strings.Contains(probes[0].Error, "connection refused") {
		t.Errorf("broken server's error not reported: %+v", probes[0])
	}
	if probes[0].ToolCount != 0 {
		t.Errorf("broken server should report 0 tools, got %d", probes[0].ToolCount)
	}
	if probes[1].ToolCount != 2 || len(probes[1].Tools) != 2 {
		t.Errorf("healthy server tools not reported: %+v", probes[1])
	}
	if probes[2].Running {
		t.Error("stopped server reported as running")
	}
	if probes[2].Error != "" {
		t.Errorf("stopped server should have no tools error (not probed), got %q", probes[2].Error)
	}
}

func TestProbeServerTools_TruncatesLongToolLists(t *testing.T) {
	big := newMockMCPServer("big")
	big.running = true
	for i := 0; i < 30; i++ {
		big.tools = append(big.tools, MCPTool{Name: strings.Repeat("t", 1) + string(rune('a'+i%26)) + "_" + string(rune('0'+i%10))})
	}

	probes := ProbeServerTools(context.Background(), []MCPServer{big})
	p := probes[0]
	if p.ToolCount != 30 {
		t.Errorf("ToolCount should be the true count, got %d", p.ToolCount)
	}
	if len(p.Tools) != probeToolNameLimit+1 {
		t.Errorf("names should be capped at %d plus the overflow marker, got %d", probeToolNameLimit, len(p.Tools))
	}
	last := p.Tools[len(p.Tools)-1]
	if !strings.Contains(last, "more") {
		t.Errorf("expected an overflow marker as the last entry, got %q", last)
	}
}

func TestProbeServerTools_TruncatesLongErrors(t *testing.T) {
	noisy := newMockMCPServer("noisy")
	noisy.running = true
	noisy.listToolsErr = errors.New(strings.Repeat("x", 1000))

	probes := ProbeServerTools(context.Background(), []MCPServer{noisy})
	got := probes[0].Error
	if !strings.HasSuffix(got, "…") {
		t.Errorf("truncated error should end with the ellipsis marker, got %q", got)
	}
	if !strings.HasPrefix(got, strings.Repeat("x", probeMaxErrorChars)) {
		t.Errorf("truncated error should carry the first %d chars, got %d chars", probeMaxErrorChars, len(got))
	}
}
