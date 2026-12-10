//go:build !js

package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/sprout-foundry/sprout/pkg/events"
)

// The project-folder update 400 must never echo the absolute daemon root (an
// internal path-layout leak). The client-supplied path is still named.
func TestHandleAPIProjectFolderSet_UpdateFailureDoesNotLeakDaemonRoot(t *testing.T) {
	daemonRoot := t.TempDir()
	outside := t.TempDir()

	ws, err := NewReactWebServer(nil, events.NewEventBus(), 0, "127.0.0.1", "", "")
	require.NoError(t, err)
	ws.daemonRoot = daemonRoot

	body := `{"path": ` + jsonQuote(outside) + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/project-folder", strings.NewReader(body))
	rec := httptest.NewRecorder()
	ws.handleAPIProjectFolder(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code, "response: %s", rec.Body.String())

	var resp map[string]interface{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Equal(t, "project_folder_update_failed", resp["code"])

	errMsg, _ := resp["error"].(string)
	require.Contains(t, errMsg, outside, "expected the client-supplied path in the error")
	require.NotContains(t, errMsg, daemonRoot, "error body leaks the daemon root")
	require.NotContains(t, rec.Body.String(), daemonRoot, "response leaks the daemon root")
}

// The rename source-not-found 404 echoes only the client-supplied source path;
// it must not leak the resolved absolute path.
func TestHandleAPIRename_SourceNotFoundDoesNotLeakAbsolutePath(t *testing.T) {
	root := t.TempDir()
	server := newProjectFolderTestServer(t, root)

	oldRel := filepath.Join("does-not-exist", "source.txt")
	body := `{"old_path": ` + jsonQuote(oldRel) + `, "new_path": ` + jsonQuote("new.txt") + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/rename", strings.NewReader(body))
	rec := httptest.NewRecorder()
	server.handleAPIRenameItem(rec, req)

	// The missing source surfaces as a typed 404 (or a client-side 400 if the
	// canonicalize path cannot resolve the relative path); in either case the
	// body must never echo the resolved absolute path.
	require.NotContains(t, rec.Body.String(), root, "response leaks the project root")
	require.NotContains(t, rec.Body.String(), filepath.Join(root, oldRel), "response leaks the resolved path")
}

// The file-read 500 (e.g., a vanished file that stat cannot see but ReadFile
// still attempts) echoes only the client-supplied path.
func TestHandleAPIFile_ReadFileErrorDoesNotLeakAbsolutePath(t *testing.T) {
	root := t.TempDir()
	server := newProjectFolderTestServer(t, root)

	// A file that cannot be opened: mode 000. ReadFile fails with an error
	// that would embed the resolved path; the body must not.
	locked := filepath.Join(root, "locked.txt")
	require.NoError(t, os.WriteFile(locked, []byte("x"), 0o000))
	t.Cleanup(func() {
		require.NoError(t, os.Chmod(locked, 0o600), "restore file mode so the temp dir can be cleaned up")
	})

	req := httptest.NewRequest(http.MethodGet, "/api/file?path=locked.txt", nil)
	rec := httptest.NewRecorder()
	server.handleAPIFile(rec, req)

	// In CI this may or may not fail with permission denied (running as
	// root bypasses mode bits); either way the body must not echo the root.
	require.NotContains(t, rec.Body.String(), root, "response leaks the project root")
	require.NotContains(t, rec.Body.String(), filepath.Join(root, "locked.txt"), "response leaks the resolved path")
}
