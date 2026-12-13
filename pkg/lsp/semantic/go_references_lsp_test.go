package semantic

import (
	"bufio"
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// The reply is found past the server's notifications and requests, and each
// server request gets an answer so gopls is not left waiting.
func TestAwaitLSPResponseAnswersServerRequests(t *testing.T) {
	var in bytes.Buffer
	w := bufio.NewWriter(&in)
	writeJSONRPC(w, map[string]interface{}{"jsonrpc": "2.0", "method": "window/logMessage", "params": map[string]interface{}{}})
	writeJSONRPC(w, map[string]interface{}{"jsonrpc": "2.0", "id": 7, "method": "window/workDoneProgress/create"})
	writeJSONRPC(w, map[string]interface{}{"jsonrpc": "2.0", "id": 1, "result": "other"})
	writeJSONRPC(w, map[string]interface{}{"jsonrpc": "2.0", "id": 2, "result": []interface{}{
		map[string]interface{}{"uri": "file:///src/use.go", "range": map[string]interface{}{
			"start": map[string]interface{}{"line": 3, "character": 8},
			"end":   map[string]interface{}{"line": 3, "character": 13},
		}},
		map[string]interface{}{"uri": "untitled:x"},
	}})

	var out bytes.Buffer
	resp, err := awaitLSPResponse(bufio.NewReader(&in), bufio.NewWriter(&out), 2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"id":7`) {
		t.Errorf("server request not answered: %q", out.String())
	}
	refs := parseLSPLocations(resp["result"])
	if len(refs) != 1 || refs[0] != (goReference{file: filepath.FromSlash("/src/use.go"), line: 4, start: 9, endCol: 14}) {
		t.Errorf("refs = %+v", refs)
	}
}

func TestAwaitLSPResponseReturnsTheServerError(t *testing.T) {
	var in bytes.Buffer
	writeJSONRPC(bufio.NewWriter(&in), map[string]interface{}{"jsonrpc": "2.0", "id": 2, "error": map[string]interface{}{"message": "no package"}})
	if _, err := awaitLSPResponse(bufio.NewReader(&in), bufio.NewWriter(&bytes.Buffer{}), 2); err == nil || !strings.Contains(err.Error(), "no package") {
		t.Fatalf("err = %v", err)
	}
}

func TestTrimDriveSlash(t *testing.T) {
	if got := trimDriveSlash("/C:/src/a.go"); got != "C:/src/a.go" {
		t.Errorf("got %q", got)
	}
	if got := trimDriveSlash("/src/a.go"); got != "/src/a.go" {
		t.Errorf("got %q", got)
	}
}
