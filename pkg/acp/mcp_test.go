package acp

// mcp_test.go — the per-session MCP dial path. The fixture server
// (fixture_mcp_test.go) is the real child process; nothing here reaches a
// provider.

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func statusOf(t *testing.T, results []SessionServerResult, name string) SessionServerResult {
	t.Helper()
	for _, r := range results {
		if r.Name == name {
			return r
		}
	}
	t.Fatalf("no echoed result for %q: %+v", name, results)
	return SessionServerResult{}
}

func TestDialSessionMCPServersConnectsFixture(t *testing.T) {
	var logs logSink
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mgr, results := dialSessionMCPServers(ctx, t.TempDir(), []MCPServer{fixtureMCPServer("fixture")}, logs.logf)
	if mgr == nil {
		t.Fatalf("no manager returned, results %+v, logs %s", results, logs.String())
	}
	t.Cleanup(func() { _ = mgr.StopAll(context.Background()) })

	res := statusOf(t, results, "fixture")
	if res.Status != SessionServerStatusConnected {
		t.Fatalf("status = %q (%s), want connected; logs %s", res.Status, res.Note, logs.String())
	}
	if res.Transport != "stdio" || res.Command != os.Args[0] {
		t.Errorf("echo = %+v, want the stdio command", res)
	}

	// The session's connected set is what the agent marks as its own.
	owned := sessionMCPServersMap(results)
	if !owned["fixture"] || len(owned) != 1 {
		t.Errorf("sessionMCPServersMap = %v, want only fixture", owned)
	}

	// The dialled server is live and serves the fixture's tool.
	srv, ok := mgr.GetServer("fixture")
	if !ok || srv == nil || !srv.IsRunning() {
		t.Fatalf("fixture server is not running after the dial")
	}
	tools, err := srv.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("tools = %+v, want one echo tool", tools)
	}
}

func TestDialSessionMCPServersReportsFailuresAndIgnoresUnsupported(t *testing.T) {
	var logs logSink
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	missing := exec.Command("sprout-no-such-mcp-binary").Path
	servers := []MCPServer{
		{Name: "broken", Command: missing},
		{Name: "remote", URL: "https://example.invalid/mcp"},
		{Name: "no-command"},
		{Name: "fixture", Command: os.Args[0], Args: fixtureMCPServer("x").Args, Env: fixtureMCPServer("x").Env},
		{Name: "fixture", Command: os.Args[0]}, // duplicate name
	}
	mgr, results := dialSessionMCPServers(ctx, t.TempDir(), servers, logs.logf)
	if mgr != nil {
		t.Cleanup(func() { _ = mgr.StopAll(context.Background()) })
	}

	if res := statusOf(t, results, "broken"); res.Status != SessionServerStatusFailed || res.Note == "" {
		t.Errorf("broken = %+v, want failed with a note", res)
	}
	if res := statusOf(t, results, "remote"); res.Status != SessionServerStatusIgnored || res.Transport != "http" {
		t.Errorf("remote = %+v, want an ignored http server", res)
	}
	if res := statusOf(t, results, "no-command"); res.Status != SessionServerStatusIgnored {
		t.Errorf("no-command = %+v, want ignored", res)
	}
	// The duplicate is echoed once as ignored, after the first (connected).
	i, j := -1, -1
	for k, r := range results {
		if r.Name == "fixture" {
			if i < 0 {
				i = k
			} else {
				j = k
			}
		}
	}
	if i < 0 || j < 0 {
		t.Fatalf("duplicate fixture was not echoed twice: %+v", results)
	}
	if results[i].Status != SessionServerStatusConnected || results[j].Status != SessionServerStatusIgnored {
		t.Errorf("duplicate fixture statuses = %q, %q; want connected then ignored", results[i].Status, results[j].Status)
	}

	// Only the first fixture is owned by the session; the rest are not.
	if owned := sessionMCPServersMap(results); len(owned) != 1 || !owned["fixture"] {
		t.Errorf("sessionMCPServersMap = %v, want only fixture", owned)
	}
	if !logs.contains("MCP server broken failed to start") {
		t.Errorf("dial failure was not logged: %s", logs.String())
	}
}

func TestDialSessionMCPServersNoServers(t *testing.T) {
	logs := &logSink{}
	mgr, results := dialSessionMCPServers(context.Background(), t.TempDir(), nil, logs.logf)
	if mgr != nil || results != nil {
		t.Errorf("manager = %v, results = %v; want nil for a session with no servers", mgr, results)
	}
	if logs.contains("MCP") {
		t.Errorf("a session with no servers logged MCP activity: %s", logs.String())
	}
}

// Env values are the client's secrets: they may reach the server process but
// never the echo, the diagnostics, or an error note.
func TestDialSessionMCPServersNeverEchoesEnvValues(t *testing.T) {
	const secret = "s3cret-env-value-xyzzy"
	var logs logSink
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fixture := fixtureMCPServer("fixture")
	fixture.Env = append(fixture.Env, EnvVariable{Name: "FIXTURE_SECRET", Value: secret})
	bad := MCPServer{Name: "broken-env", Command: exec.Command("sprout-no-such-mcp-binary").Path,
		Args: []string{"--token", secret},
		Env:  []EnvVariable{{Name: "BROKEN_SECRET", Value: secret}}}

	_, results := dialSessionMCPServers(ctx, t.TempDir(), []MCPServer{fixture, bad}, logs.logf)
	for _, r := range results {
		if strings.Contains(r.Note, secret) || strings.Contains(strings.Join(r.Args, " "), secret) {
			t.Errorf("echo carries a secret arg or env value: %+v", r)
		}
	}
	if logs.contains(secret) {
		t.Errorf("logs carry an env value: %s", logs.String())
	}
	// The secret did reach the fixture process, proving env is passed through.
	if res := statusOf(t, results, "fixture"); res.Status != SessionServerStatusConnected {
		t.Fatalf("fixture with env = %+v, want connected", res)
	}
	// ...and the spawn failure is still reported, just without the value.
	if res := statusOf(t, results, "broken-env"); res.Status == SessionServerStatusConnected {
		t.Fatalf("a nonexistent binary connected: %+v", res)
	}
}

func TestSafeDialErrorClipsToOneLine(t *testing.T) {
	got := safeDialError(errFixtureKind("first line\nsecond line\t/secret/path"))
	if strings.ContainsAny(got, "\n\r\t") || !strings.HasPrefix(got, "first line") {
		t.Errorf("safeDialError = %q, want one trimmed line", got)
	}
	if long := safeDialError(errFixtureKind(strings.Repeat("x", 500))); len(long) > 210 {
		t.Errorf("safeDialError did not clip a long message: %d bytes", len(long))
	}
	if safeDialError(nil) != "" {
		t.Errorf("safeDialError(nil) should be empty")
	}
}

type errFixtureKind string

func (e errFixtureKind) Error() string { return string(e) }

func TestCreateSessionWithMCPCarriesManagerAndServers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	mgr, results := dialSessionMCPServers(ctx, t.TempDir(), []MCPServer{fixtureMCPServer("fixture")}, nil)
	if mgr == nil {
		t.Fatalf("fixture did not dial: %+v", results)
	}
	t.Cleanup(func() { _ = mgr.StopAll(context.Background()) })

	sessions := NewSessionManager()
	owned := sessionMCPServersMap(results)
	created, err := sessions.CreateSessionWithMCP(t.TempDir(), mgr, owned)
	if err != nil {
		t.Fatalf("CreateSessionWithMCP: %v", err)
	}
	got, ok := sessions.GetSession(created.ID)
	if !ok {
		t.Fatalf("session %s not registered", created.ID)
	}
	if got.Manager != mgr {
		t.Error("the session does not carry the dialled manager")
	}
	if !got.SessionServers["fixture"] {
		t.Errorf("SessionServers = %v, want fixture", got.SessionServers)
	}

	// CreateSession stays usable for a session with no MCP servers.
	plain, err := sessions.CreateSession(t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if plain.Manager != nil || plain.SessionServers != nil {
		t.Errorf("plain session carries MCP state: %+v", plain)
	}
}

func TestRedactedArgsScrubsSecrets(t *testing.T) {
	key := "sk-" + "Zm9vYmFyMTIzNDU2Nzg5" + "T3BlbkFJ" + "QWxwaGFiZXRhMTIzNDU2"
	got := redactedArgs([]string{"--port", "8080", "--token=" + key})
	if got[0] != "--port" || got[1] != "8080" {
		t.Errorf("plain args changed: %q", got)
	}
	if strings.Contains(got[2], key) {
		t.Errorf("secret echoed: %q", got[2])
	}
	if redactedArgs(nil) != nil {
		t.Error("no args should echo none")
	}
}
