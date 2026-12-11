package acp

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestServeSessionLifecycle(t *testing.T) {
	dir := t.TempDir()
	msgs, errOut := serveLines(t,
		initializeLine(1),
		fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"session/new","params":{"cwd":%q,"mcpServers":[{"name":"filesystem","command":"/usr/bin/mcp-fs","args":[],"env":[]}]}}`, dir),
		`{"jsonrpc":"2.0","id":3,"method":"session/list","params":{}}`,
		`{"jsonrpc":"2.0","id":4,"method":"session/close","params":{"sessionId":"sess_absent"}}`,
	)
	if len(msgs) != 4 {
		t.Fatalf("got %d messages, want 4: %v", len(msgs), msgs)
	}

	sessionID, _ := resultOf(t, msgs[1])["sessionId"].(string)
	if !strings.HasPrefix(sessionID, "sess_") {
		t.Fatalf("sessionId = %q, want a sess_ id", sessionID)
	}
	// The bogus server is dialled and fails; session/new still succeeds and
	// echoes the outcome.
	if !strings.Contains(errOut, "MCP server filesystem failed to start") {
		t.Errorf("dial failure was not logged: %q", errOut)
	}
	echoed, ok := resultOf(t, msgs[1])["mcpServers"].([]any)
	if !ok || len(echoed) != 1 {
		t.Fatalf("mcpServers = %v, want one echoed entry", resultOf(t, msgs[1])["mcpServers"])
	}
	echo := echoed[0].(map[string]any)
	if echo["name"] != "filesystem" || echo["status"] != string(SessionServerStatusFailed) {
		t.Errorf("echoed server = %v, want filesystem with status failed", echo)
	}

	listResult := resultOf(t, msgs[2])
	sessions, ok := listResult["sessions"].([]any)
	if !ok || len(sessions) != 1 {
		t.Fatalf("sessions = %v, want one entry", listResult["sessions"])
	}
	entry := sessions[0].(map[string]any)
	if entry["sessionId"] != sessionID || entry["cwd"] != dir {
		t.Errorf("session entry = %v, want id %s and cwd %s", entry, sessionID, dir)
	}
	if _, hasTitle := entry["title"]; hasTitle {
		t.Errorf("session entry = %v, want no title until one is generated", entry)
	}
	if _, hasUpdated := entry["updatedAt"].(string); !hasUpdated {
		t.Errorf("session entry = %v, want an updatedAt timestamp", entry)
	}
	if _, hasCursor := listResult["nextCursor"]; hasCursor {
		t.Error("session/list returned a nextCursor although it does not paginate")
	}

	closeResult, ok := msgs[3]["result"].(map[string]any)
	if !ok || len(closeResult) != 0 {
		t.Errorf("session/close result = %v, want an empty object", msgs[3])
	}
}

func TestServeSessionCloseIsIdempotent(t *testing.T) {
	c := startServer(t)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := resultOf(t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, t.TempDir())))["sessionId"].(string)

	for i := 0; i < 2; i++ {
		resp := c.request(MethodSessionClose, fmt.Sprintf(`{"sessionId":%q}`, sessionID))
		result, ok := resp["result"].(map[string]any)
		if !ok {
			t.Fatalf("close %d did not return a result: %v", i+1, resp)
		}
		if len(result) != 0 {
			t.Errorf("close %d result = %v, want an empty object", i+1, result)
		}
	}

	if sessions := resultOf(t, c.request(MethodSessionList, `{}`))["sessions"].([]any); len(sessions) != 0 {
		t.Errorf("sessions = %v, want empty after close", sessions)
	}
}

func TestServeSessionListFiltersByCWDAndSession(t *testing.T) {
	c := startServer(t)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	dirA := t.TempDir()
	dirB := t.TempDir()
	idA := resultOf(t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, dirA)))["sessionId"].(string)
	c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, dirB))

	all := resultOf(t, c.request(MethodSessionList, `{}`))["sessions"].([]any)
	if len(all) != 2 {
		t.Fatalf("got %d sessions, want 2", len(all))
	}

	filtered := resultOf(t, c.request(MethodSessionList, fmt.Sprintf(`{"cwd":%q}`, dirA)))["sessions"].([]any)
	if len(filtered) != 1 || filtered[0].(map[string]any)["sessionId"] != idA {
		t.Errorf("cwd filter returned %v, want only %s", filtered, idA)
	}

	single := resultOf(t, c.request(MethodSessionList, fmt.Sprintf(`{"sessionId":%q}`, idA)))["sessions"].([]any)
	if len(single) != 1 || single[0].(map[string]any)["sessionId"] != idA {
		t.Errorf("sessionId filter returned %v, want only %s", single, idA)
	}
}

func TestServePublishesUpdates(t *testing.T) {
	c := startServer(t)
	defer c.stop()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	sessionID := resultOf(t, c.request(MethodSessionNew, fmt.Sprintf(`{"cwd":%q}`, t.TempDir())))["sessionId"].(string)

	if err := c.srv.Publisher().PublishUpdate(sessionID, map[string]any{
		"sessionUpdate": "agent_message_chunk",
		"content":       map[string]any{"type": "text", "text": "hello"},
	}); err != nil {
		t.Fatalf("PublishUpdate: %v", err)
	}

	notification := c.awaitNotification()
	if _, hasID := notification["id"]; hasID {
		t.Errorf("notification carries an id: %v", notification)
	}
	params := notification["params"].(map[string]any)
	if params["sessionId"] != sessionID {
		t.Errorf("notification sessionId = %v, want %s", params["sessionId"], sessionID)
	}
	if update := params["update"].(map[string]any); update["sessionUpdate"] != "agent_message_chunk" {
		t.Errorf("notification update = %v, want agent_message_chunk", update)
	}
}

func TestServeConcurrentUpdatesStayWellFormed(t *testing.T) {
	c := startServer(t)
	defer c.stop()

	sess, err := c.srv.Sessions().CreateSession(t.TempDir())
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	const updates = 64
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < updates; i++ {
			if err := c.srv.Publisher().PublishUpdate(sess.ID, map[string]any{
				"sessionUpdate": "agent_message_chunk",
				"index":         i,
			}); err != nil {
				t.Errorf("PublishUpdate: %v", err)
				return
			}
		}
	}()

	c.request(MethodInitialize, `{"protocolVersion":1}`)
	c.request(MethodSessionList, `{}`)
	c.request(MethodSessionClose, `{"sessionId":"sess_absent"}`)
	wg.Wait()
	c.stop()

	msgs := decodeLines(t, c.out.String())
	if len(msgs) != 3+updates {
		t.Fatalf("got %d messages, want 3 responses plus %d updates", len(msgs), updates)
	}
	if got := c.srv.Publisher().Dropped(); got != 0 {
		t.Errorf("Dropped() = %d, want 0", got)
	}
}
