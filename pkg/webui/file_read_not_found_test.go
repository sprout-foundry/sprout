//go:build !js

package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The file API's 404 body must never echo the resolved absolute path: any
// client that can reach the endpoint would otherwise learn the server's
// filesystem layout. The client-supplied path is still named.
func TestHandleFileRead_MissingFileDoesNotLeakAbsolutePath(t *testing.T) {
	root := t.TempDir()
	server := newProjectFolderTestServer(t, root)

	rel := "does-not-exist.txt"
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+rel, nil)
	rec := httptest.NewRecorder()
	server.handleAPIFile(rec, req)

	require.Equal(t, http.StatusNotFound, rec.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "file_not_found", body["code"])
	require.Equal(t, "File not found: "+rel, body["error"])

	// The resolved absolute path (and the project root it lives under) must
	// not appear anywhere in the response, headers included.
	require.NotContains(t, rec.Body.String(), root)
	require.NotContains(t, rec.Body.String(), filepath.Join(root, rel))
	for name, values := range rec.Header() {
		for _, v := range values {
			require.NotContains(t, v, root, "header %s leaks the project root", name)
		}
	}
}

// An absolute request path is echoed as given (the client already knows it)
// but the error must not include additional resolution detail such as the
// "path does not exist: <resolved>" wrapper.
func TestHandleFileRead_MissingFileAbsoluteRequestPathEchoedVerbatim(t *testing.T) {
	root := t.TempDir()
	server := newProjectFolderTestServer(t, root)

	missing := filepath.Join(root, "nested", "missing.txt")
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+missing, nil)
	rec := httptest.NewRecorder()
	server.handleAPIFile(rec, req)

	require.Equal(t, http.StatusNotFound, rec.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "file_not_found", body["code"])
	require.Equal(t, "File not found: "+missing, body["error"])
	require.NotContains(t, body["error"], "path does not exist")
}

// A canonicalize failure (a path component below a regular file) wraps an OS
// error containing the resolved path; the 400 body must not echo it.
func TestHandleFileRead_InvalidPathDoesNotLeakAbsolutePath(t *testing.T) {
	root := t.TempDir()
	server := newProjectFolderTestServer(t, root)
	require.NoError(t, os.WriteFile(filepath.Join(root, "plain.txt"), []byte("x"), 0o644))

	rel := filepath.Join("plain.txt", "child")
	req := httptest.NewRequest(http.MethodGet, "/api/file?path="+rel, nil)
	rec := httptest.NewRecorder()
	server.handleAPIFile(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "invalid_file_path", body["code"])
	require.Equal(t, "Invalid file path: "+rel, body["error"])
	require.NotContains(t, rec.Body.String(), root)
}

// The write handler's invalid-path branch shares the same leak surface.
func TestHandleFileWrite_InvalidPathDoesNotLeakAbsolutePath(t *testing.T) {
	root := t.TempDir()
	server := newProjectFolderTestServer(t, root)
	require.NoError(t, os.WriteFile(filepath.Join(root, "plain.txt"), []byte("x"), 0o644))

	rel := filepath.Join("plain.txt", "child")
	req := httptest.NewRequest(http.MethodPost, "/api/file?path="+rel, nil)
	rec := httptest.NewRecorder()
	server.handleAPIFile(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Equal(t, "invalid_file_path", body["code"])
	require.Equal(t, "Invalid file path: "+rel, body["error"])
	require.NotContains(t, rec.Body.String(), root)
}
