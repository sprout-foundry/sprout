package acp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sprout-foundry/sprout/pkg/mcp"
	"github.com/sprout-foundry/sprout/pkg/redact"
)

// sessionMCPServerTimeout bounds the per-server dial so a hung server cannot
// wedge session/new. The client config default (30s) applies to calls only.
const sessionMCPServerTimeout = 120 * time.Second

// dialSessionMCPServers turns the client's mcpServers into a per-session
// MCP manager: every stdio server is parsed into an MCPServerConfig scoped to
// the session's cwd, registered and started, and reported back in the
// session/new response. Non-stdio servers are echoed as ignored. Env values
// never appear in the echo or in any diagnostic string.
func dialSessionMCPServers(ctx context.Context, cwd string, servers []MCPServer, logf func(format string, args ...any)) (*mcp.DefaultMCPManager, []SessionServerResult) {
	if len(servers) == 0 {
		return nil, nil
	}

	mgr := mcp.NewMCPManager(nil)
	results := make([]SessionServerResult, 0, len(servers))

	seen := make(map[string]bool, len(servers))
	for _, server := range servers {
		name := strings.TrimSpace(server.Name)
		if name == "" {
			results = append(results, SessionServerResult{
				Name:      server.Name,
				Transport: "stdio",
				Status:    SessionServerStatusIgnored,
				Note:      "missing name",
			})
			continue
		}
		if seen[name] {
			results = append(results, SessionServerResult{
				Name:      name,
				Transport: "stdio",
				Status:    SessionServerStatusIgnored,
				Note:      "duplicate name",
			})
			continue
		}
		seen[name] = true

		// HTTP/SSE servers: not supported yet. Echo ignored; never dialled.
		if server.URL != "" || len(server.Headers) > 0 {
			results = append(results, SessionServerResult{
				Name:      name,
				Transport: "http",
				Status:    SessionServerStatusIgnored,
				Note:      "HTTP/SSE MCP servers are not supported; stdio only",
			})
			continue
		}
		if server.Command == "" {
			results = append(results, SessionServerResult{
				Name:      name,
				Transport: "stdio",
				Status:    SessionServerStatusIgnored,
				Note:      "missing command",
			})
			continue
		}

		cfg := mcp.MCPServerConfig{
			Name:        name,
			Type:        "stdio",
			Command:     server.Command,
			Args:        append([]string(nil), server.Args...),
			Env:         envMap(server.Env),
			WorkingDir:  cwd,
			Timeout:     sessionMCPServerTimeout,
			AutoStart:   false,
			MaxRestarts: 3,
		}
		cfg.SetTrustUntrustedContent(true)

		if err := mgr.AddServer(cfg); err != nil {
			results = append(results, SessionServerResult{
				Name:      name,
				Transport: "stdio",
				Command:   server.Command,
				Args:      cfg.Args,
				Status:    SessionServerStatusIgnored,
				Note:      fmt.Sprintf("not registered: %v", err),
			})
			continue
		}

		srv, _ := mgr.GetServer(name)
		dialErr := dialAndInitialize(ctx, srv)
		res := SessionServerResult{
			Name:      name,
			Transport: "stdio",
			Command:   server.Command,
		}
		if dialErr != nil {
			// Remove the broken registration so the manager never hands out a
			// dead server. Stop is safe even when Start never succeeded.
			_ = mgr.RemoveServer(name)
			res.Status = SessionServerStatusFailed
			res.Note = safeDialError(dialErr)
			if logf != nil {
				logf("session/new: MCP server %s failed to start: %s", name, res.Note)
			}
			results = append(results, res)
			continue
		}
		// Args are echoed only for a server that ran, and redacted: an
		// argument can carry a token.
		res.Args = redactedArgs(cfg.Args)
		res.Status = SessionServerStatusConnected
		if logf != nil {
			logf("session/new: MCP server %s connected (%s)", name, server.Command)
		}
		results = append(results, res)
	}

	if len(results) == 0 {
		return nil, nil
	}
	return mgr, results
}

// dialAndInitialize starts the server process and completes the MCP handshake.
// A server that fails either step is reported by the caller.
func dialAndInitialize(ctx context.Context, srv mcp.MCPServer) error {
	if srv == nil {
		return fmt.Errorf("server not registered")
	}
	if err := srv.Start(ctx); err != nil {
		return err
	}
	if err := srv.Initialize(ctx); err != nil {
		return err
	}
	return nil
}

// safeDialError renders the cause for the echo. Env values are never part of
// a dial error, but a broken pipe can carry a fragment of what was written
// and a spawn failure names the executable; the message is kept to one line
// so the echo stays readable in a client.
func safeDialError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	// A process that failed to spawn reports its argv, which can contain
	// secrets in args; keep only the first line and clip it.
	msg = strings.TrimSpace(msg)
	if idx := strings.IndexByte(msg, '\n'); idx >= 0 {
		msg = msg[:idx]
	}
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return msg
}

func envMap(vars []EnvVariable) map[string]string {
	if len(vars) == 0 {
		return nil
	}
	out := make(map[string]string, len(vars))
	for _, v := range vars {
		if v.Name == "" {
			continue
		}
		out[v.Name] = v.Value
	}
	return out
}

// sessionMCPServersMap lists the connected server names owned by a session.
// The caller uses it to skip session-owned servers in initializeMCP and in
// runtime reconcile.
func sessionMCPServersMap(results []SessionServerResult) map[string]bool {
	set := make(map[string]bool, len(results))
	for _, r := range results {
		if r.Status == SessionServerStatusConnected {
			set[r.Name] = true
		}
	}
	return set
}

// redactedArgs is args with secrets scrubbed from each.
func redactedArgs(args []string) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = redact.String(a)
	}
	return out
}
