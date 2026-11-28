//go:build !js

package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIQuery_ToolsNamingNothingKnownIsRefused(t *testing.T) {
	ws := setupProjectFolderGateTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/query?chat_id=default",
		strings.NewReader(`{"query":"run the tests","tools":["no_such_tool"]}`))
	req.Header.Set(webClientIDHeader, testConcurrentClientID)
	rec := httptest.NewRecorder()
	ws.handleAPIQuery(rec, req)

	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "no_known_tools") {
		t.Fatalf("got %d %s, want 400 no_known_tools", rec.Code, rec.Body.String())
	}
	if ws.chatQueryStatus(testConcurrentClientID, "default") {
		t.Fatal("a refused query must not leave the chat running")
	}
}

func TestHealth_ListsQueryTools(t *testing.T) {
	ws := setupProjectFolderGateTestServer(t)
	mux := ws.setupRoutes(t.Context())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	var body struct {
		Features []string `json:"features"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, f := range body.Features {
		if f == "query_tools" {
			return
		}
	}
	t.Fatalf("features %v, want query_tools", body.Features)
}
