package mcp

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// ServerToolProbe is the outcome of asking one registered server for its
// tool list. It separates "the server is not running" from "the server is
// running but discovery failed" — a distinction GetAllTools erases, since it
// logs per-server list errors and returns partial results. Diagnostics that
// quote this report are how an agent (or a person) learns that a configured,
// running server is serving no tools and why.
type ServerToolProbe struct {
	Name      string `json:"name"`
	Running   bool   `json:"running"`
	AutoStart bool   `json:"auto_start"`
	ToolCount int    `json:"tool_count"`
	// Tools holds up to probeToolNameLimit tool names; when the list is
	// longer, the final entry says how many more exist.
	Tools []string `json:"tools,omitempty"`
	// Error is the tools/list failure for a running server. Empty when
	// discovery succeeded or the server is not running.
	Error string `json:"tools_error,omitempty"`
}

const (
	// probeToolNameLimit keeps a large server's report from dominating the
	// transcript; the count is what matters for diagnosis.
	probeToolNameLimit = 20
	// probeMaxErrorChars bounds a transport error (which can embed a whole
	// HTTP response body) to a diagnosable sentence.
	probeMaxErrorChars = 300
)

// ProbeServerTools asks every server for its tool list, in parallel, and
// returns the reports sorted by server name. Servers are probed as they are:
// a stopped server is reported as stopped, not started, and its tools are
// not queried — starting servers is the manager's job, not the probe's.
func ProbeServerTools(ctx context.Context, servers []MCPServer) []ServerToolProbe {
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	out := make([]ServerToolProbe, 0, len(servers))

	for _, srv := range servers {
		if srv == nil {
			continue
		}
		wg.Add(1)
		go func(s MCPServer) {
			defer wg.Done()
			p := ServerToolProbe{
				Name:      s.GetName(),
				Running:   s.IsRunning(),
				AutoStart: s.GetConfig().AutoStart,
			}
			if p.Running {
				tools, err := s.ListTools(ctx)
				if err != nil {
					p.Error = truncateProbeError(err.Error())
				} else {
					p.ToolCount = len(tools)
					for i, tool := range tools {
						if i == probeToolNameLimit {
							p.Tools = append(p.Tools, fmt.Sprintf("… %d more", len(tools)-probeToolNameLimit))
							break
						}
						p.Tools = append(p.Tools, tool.Name)
					}
				}
			}
			mu.Lock()
			out = append(out, p)
			mu.Unlock()
		}(srv)
	}
	wg.Wait()

	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// truncateProbeError keeps an error string to a diagnosable length.
func truncateProbeError(msg string) string {
	if len(msg) <= probeMaxErrorChars {
		return msg
	}
	return msg[:probeMaxErrorChars] + "…"
}
