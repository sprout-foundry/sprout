//go:build !js

package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/sprout-foundry/sprout/pkg/events"
)

// handleAPIGitStage handles staging a file
func (ws *ReactWebServer) handleAPIGitStage(w http.ResponseWriter, r *http.Request) {
	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	// Reject requests when not in a git repository.
	if checkCmd := ws.gitCommandForProjectFolder(projectFolder, "rev-parse", "--git-dir"); checkCmd.Run() != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"message": "not_git_repo",
		})
		return
	}

	var req struct {
		Path string `json:"path"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_json", "Invalid JSON")
		return
	}

	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "path_required", "Path is required")
		return
	}
	req.Path = normalizeGitPath(req.Path)
	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "invalid_path", "Invalid path")
		return
	}

	// Convert absolute paths to project-folder-relative for git operations.
	req.Path = makeGitRelativePath(req.Path, projectFolder)

	status, err := ws.getGitStatusForProjectFolder(projectFolder)
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_validate_path", fmt.Sprintf("Failed to validate path: %v", err))
		return
	}
	if !pathExistsInGitStatus(req.Path, status) {
		writeJSONErr(w, http.StatusBadRequest, "file_not_staged", "File is not part of git changes")
		return
	}

	// Stage the file
	cmd := ws.gitCommandForProjectFolder(projectFolder, "add", "--", req.Path)
	if err := cmd.Run(); err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_stage_file", fmt.Sprintf("Failed to stage file: %v", err))
		return
	}

	ws.publishClientEvent(ws.resolveClientID(r), events.EventTypeFileChanged, userFileChanged(req.Path, "git_stage", ""))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": "File staged successfully",
		"path":    req.Path,
	})
}

// handleAPIGitUnstage handles unstaging a file
func (ws *ReactWebServer) handleAPIGitUnstage(w http.ResponseWriter, r *http.Request) {
	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	// Reject requests when not in a git repository.
	if checkCmd := ws.gitCommandForProjectFolder(projectFolder, "rev-parse", "--git-dir"); checkCmd.Run() != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"message": "not_git_repo",
		})
		return
	}

	var req struct {
		Path string `json:"path"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_json", "Invalid JSON")
		return
	}

	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "path_required", "Path is required")
		return
	}
	req.Path = normalizeGitPath(req.Path)
	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "invalid_path", "Invalid path")
		return
	}

	// Convert absolute paths to project-folder-relative for git operations.
	req.Path = makeGitRelativePath(req.Path, projectFolder)

	status, err := ws.getGitStatusForProjectFolder(projectFolder)
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_validate_path", fmt.Sprintf("Failed to validate path: %v", err))
		return
	}
	if !pathExistsInGitStatus(req.Path, status) {
		writeJSONErr(w, http.StatusBadRequest, "file_not_staged", "File is not part of git changes")
		return
	}

	// Unstage the file
	cmd := ws.gitCommandForProjectFolder(projectFolder, "reset", "HEAD", "--", req.Path)
	if err := cmd.Run(); err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_unstage_file", fmt.Sprintf("Failed to unstage file: %v", err))
		return
	}

	ws.publishClientEvent(ws.resolveClientID(r), events.EventTypeFileChanged, userFileChanged(req.Path, "git_unstage", ""))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": "File unstaged successfully",
		"path":    req.Path,
	})
}

// handleAPIGitDiscard handles discarding changes to a file
func (ws *ReactWebServer) handleAPIGitDiscard(w http.ResponseWriter, r *http.Request) {
	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	// Reject requests when not in a git repository.
	if checkCmd := ws.gitCommandForProjectFolder(projectFolder, "rev-parse", "--git-dir"); checkCmd.Run() != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"message": "not_git_repo",
		})
		return
	}

	var req struct {
		Path string `json:"path"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_json", "Invalid JSON")
		return
	}

	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "path_required", "Path is required")
		return
	}
	req.Path = normalizeGitPath(req.Path)
	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "invalid_path", "Invalid path")
		return
	}

	// Convert absolute paths to project-folder-relative for git operations.
	req.Path = makeGitRelativePath(req.Path, projectFolder)

	status, err := ws.getGitStatusForProjectFolder(projectFolder)
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_validate_path", fmt.Sprintf("Failed to validate path: %v", err))
		return
	}
	if !pathExistsInGitStatus(req.Path, status) {
		writeJSONErr(w, http.StatusBadRequest, "file_not_staged", "File is not part of git changes")
		return
	}

	// "Discard file changes" should leave the file looking like HEAD again —
	// regardless of whether it was modified-only, staged-only, both, deleted,
	// or untracked. The previous `git restore --` covered only the working
	// tree, which silently left staged changes in place and did nothing at
	// all for untracked files (the button looked dead from the UI's
	// perspective). Pick the right git operation per status:
	switch {
	case containsPath(status.Untracked, req.Path):
		// Untracked: nothing to restore from HEAD, so just delete the file.
		// This matches what `git clean -f -- <path>` would do.
		abs := filepath.Join(projectFolder, req.Path)
		if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
			writeJSONErr(w, http.StatusInternalServerError, "failed_to_delete_untracked_file", fmt.Sprintf("Failed to delete untracked file: %v", err))
			return
		}
	default:
		// Modified / staged / deleted / renamed: restore both index and
		// worktree back to HEAD so partial-stage cases also revert fully.
		cmd := ws.gitCommandForProjectFolder(projectFolder, "restore", "--staged", "--worktree", "--", req.Path)
		if err := cmd.Run(); err != nil {
			writeJSONErr(w, http.StatusInternalServerError, "failed_to_discard_changes", fmt.Sprintf("Failed to discard changes: %v", err))
			return
		}
	}

	ws.publishClientEvent(ws.resolveClientID(r), events.EventTypeFileChanged, userFileChanged(req.Path, "git_discard", ""))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Changes discarded successfully",
		"path":    req.Path,
	})
}

// handleAPIGitStageAll handles staging all changes
func (ws *ReactWebServer) handleAPIGitStageAll(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}

	// Reject requests when not in a git repository.
	if checkCmd := ws.gitCommandForProjectFolder(projectFolder, "rev-parse", "--git-dir"); checkCmd.Run() != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"message": "not_git_repo",
		})
		return
	}

	// Stage all changes
	cmd := ws.gitCommandForProjectFolder(projectFolder, "add", "-A")
	if err := cmd.Run(); err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_stage_all", fmt.Sprintf("Failed to stage all: %v", err))
		return
	}

	ws.publishClientEvent(ws.resolveClientID(r), events.EventTypeFileChanged, userFileChanged("", "git_stage_all", ""))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": "All changes staged successfully",
	})
}

// handleAPIGitUnstageAll handles unstaging all changes
func (ws *ReactWebServer) handleAPIGitUnstageAll(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}

	// Reject requests when not in a git repository.
	if checkCmd := ws.gitCommandForProjectFolder(projectFolder, "rev-parse", "--git-dir"); checkCmd.Run() != nil {
		writeJSON(w, http.StatusBadRequest, map[string]interface{}{
			"message": "not_git_repo",
		})
		return
	}

	// Unstage all changes
	cmd := ws.gitCommandForProjectFolder(projectFolder, "reset", "HEAD")
	if err := cmd.Run(); err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_unstage_all", fmt.Sprintf("Failed to unstage all: %v", err))
		return
	}

	ws.publishClientEvent(ws.resolveClientID(r), events.EventTypeFileChanged, userFileChanged("", "git_unstage_all", ""))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": "All changes unstaged successfully",
	})
}
