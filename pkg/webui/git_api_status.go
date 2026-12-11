//go:build !js

package webui

import (
	"fmt"
	"net/http"
)

// handleAPIGitStatus handles git status requests
func (ws *ReactWebServer) handleAPIGitStatus(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}

	folder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}
	status, err := ws.getGitStatusForProjectFolder(folder)
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_get_git_status", fmt.Sprintf("Failed to get git status: %v", err))
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":     "success",
		"status":      status,
		"files":       getAllGitFiles(status), // Backward compatibility
		"in_git_repo": status.InGitRepo,
	})
}
