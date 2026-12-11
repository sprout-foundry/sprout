//go:build !js

package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/events"
)

// WorktreeInfo contains information about a git worktree
type WorktreeInfo struct {
	Path         string `json:"path"`
	Branch       string `json:"branch"`
	IsMain       bool   `json:"is_main"`
	IsCurrent    bool   `json:"is_current"`
	ParentPath   string `json:"parent_path,omitempty"`
	ParentBranch string `json:"parent_branch,omitempty"`
}

// handleAPIGitWorktrees handles git worktree listing requests
func (ws *ReactWebServer) handleAPIGitWorktrees(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) {
		return
	}

	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}

	// Return an empty success response when the project folder isn't a git repository
	checkCmd := ws.gitCommandForProjectFolder(projectFolder, "rev-parse", "--git-dir")
	if err := checkCmd.Run(); err != nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"message":   "not_git_repo",
			"worktrees": []WorktreeInfo{},
			"current":   "",
		})
		return
	}

	// Get current branch
	currentBranch, err := gitOutputStringForProjectFolder(ws, projectFolder, "branch", "--show-current")
	if err != nil {
		currentBranch = ""
	}

	// Get all worktrees using git worktree list
	// Format: worktree path | branch branch-name (HEAD detached at abc123...)
	worktreesOutput, err := gitOutputStringForProjectFolder(ws, projectFolder, "worktree", "list", "--porcelain")
	if err != nil {
		// git stderr echoes the project folder; echo nothing back.
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_list_worktrees", "Failed to list worktrees")
		return
	}

	worktrees := ws.parseWorktreeListOutput(worktreesOutput, strings.TrimSpace(currentBranch), projectFolder)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":   "success",
		"worktrees": worktrees,
		"current":   currentBranch,
	})
}

// parseWorktreeListOutput parses the output of `git worktree list --porcelain`
// Output format:
// worktree /path/to/worktree
// HEAD abc123def456...
// branch refs/heads/feature-xyz
// root /path/to/repo/.git
func (ws *ReactWebServer) parseWorktreeListOutput(output, currentBranch, projectFolder string) []WorktreeInfo {
	if output == "" {
		return []WorktreeInfo{}
	}

	lines := strings.Split(output, "\n")
	var worktrees []WorktreeInfo
	var currentWorktree WorktreeInfo

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if line == "" {
			if !currentWorktree.IsZero() {
				worktrees = append(worktrees, currentWorktree)
				currentWorktree = WorktreeInfo{}
			}
			continue
		}

		parts := strings.SplitN(line, " ", 2)
		if len(parts) != 2 {
			continue
		}

		key := parts[0]
		value := parts[1]

		switch key {
		case "worktree":
			if !currentWorktree.IsZero() {
				worktrees = append(worktrees, currentWorktree)
			}
			currentWorktree = WorktreeInfo{Path: filepath.FromSlash(value)}
		case "HEAD":
			// HEAD <hash> (detached) or HEAD <hash>
			// We don't need the hash for our purposes
		case "branch":
			// branch refs/heads/<branch-name>
			if strings.HasPrefix(value, "refs/heads/") {
				currentWorktree.Branch = strings.TrimPrefix(value, "refs/heads/")
			}
		}
	}

	// Don't forget the last worktree
	if !currentWorktree.IsZero() {
		worktrees = append(worktrees, currentWorktree)
	}

	// git always lists the main (primary) worktree first — mark it regardless
	// of which project folder the server is currently rooted in.
	var mainWorktree *WorktreeInfo
	if len(worktrees) > 0 {
		mainWorktree = &worktrees[0]
		mainWorktree.IsMain = true
	}

	// Mark whichever worktree matches the active project folder as current.
	for i := range worktrees {
		if sameWorktreePath(worktrees[i].Path, projectFolder) {
			worktrees[i].IsCurrent = true
			break
		}
	}

	// Set parent info for all non-main worktrees
	if mainWorktree != nil {
		for i := range worktrees {
			wt := &worktrees[i]
			if wt.Path != mainWorktree.Path {
				wt.ParentPath = mainWorktree.Path
				wt.ParentBranch = mainWorktree.Branch
			}
		}
	}

	return worktrees
}

// handleAPIGitWorktreeCreate handles creating a new worktree
func (ws *ReactWebServer) handleAPIGitWorktreeCreate(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxQueryBodyBytes)
	var req struct {
		Path    string `json:"path"`
		Branch  string `json:"branch"`
		BaseRef string `json:"base_ref,omitempty"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_json", "Invalid JSON")
		return
	}

	req.Path = strings.TrimSpace(req.Path)
	req.Branch = strings.TrimSpace(req.Branch)

	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "path_required", "Path is required")
		return
	}
	if req.Branch == "" {
		writeJSONErr(w, http.StatusBadRequest, "branch_name_required", "Branch name is required")
		return
	}

	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}

	// Resolve path relative to the WORKSPACE ROOT (the UI documents
	// "../feature-x" as sibling-of-repo). filepathAbsEval resolved against
	// the daemon's process CWD, so a daemon started in $HOME rejected or
	// misplaced every relative worktree path.
	absPath, err := filepathAbsEvalFrom(req.Path, projectFolder)
	if err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_worktree_path", fmt.Sprintf("Invalid worktree path: %s", strings.TrimSpace(req.Path)))
		return
	}

	// Boundary: daemon root OR the project folder's parent directory (git's
	// conventional sibling-worktree location, which ../ paths target and
	// which the checkout handler already trusts via git worktree list).
	ws.mutex.RLock()
	daemonRoot := ws.daemonRoot
	ws.mutex.RUnlock()
	if !worktreePathAllowed(absPath, daemonRoot, projectFolder) {
		writeJSONErr(w, http.StatusBadRequest, "path_outside_project_folder", "Worktree path must stay within the project folder or sit beside it (../)")
		return
	}

	// Validate branch name
	validateCmd := ws.gitCommandForProjectFolder(projectFolder, "check-ref-format", "--branch", req.Branch)
	if output, err := validateCmd.CombinedOutput(); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_branch_name", fmt.Sprintf("Invalid branch name: %s", strings.TrimSpace(string(output))))
		return
	}

	// Build the git worktree add command
	args := []string{"worktree", "add"}
	if req.BaseRef != "" {
		args = append(args, "-b", req.Branch, absPath, req.BaseRef)
	} else {
		args = append(args, "-b", req.Branch, absPath)
	}

	cmd := ws.gitCommandForProjectFolder(projectFolder, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		outputStr := string(output)
		if strings.Contains(outputStr, "already exists") {
			writeJSON(w, http.StatusConflict, map[string]interface{}{
				"error": fmt.Sprintf("Branch '%s' already exists", req.Branch),
				"code":  "branch_exists",
			})
			return
		}
		// git stderr echoes the absolute worktree path; echo only the client path.
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_create_worktree", fmt.Sprintf("Failed to create worktree: %s", strings.TrimSpace(req.Path)))
		return
	}

	ws.publishClientEvent(ws.resolveClientID(r), events.EventTypeFileChanged, userFileChanged("", "git_worktree_create", absPath))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Worktree created successfully",
		"path":    absPath,
		"branch":  req.Branch,
		"output":  strings.TrimSpace(string(output)),
	})
}

// handleAPIGitWorktreeRemove handles removing an existing worktree
func (ws *ReactWebServer) handleAPIGitWorktreeRemove(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxQueryBodyBytes)
	var req struct {
		Path string `json:"path"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_json", "Invalid JSON")
		return
	}

	req.Path = strings.TrimSpace(req.Path)
	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "path_required", "Path is required")
		return
	}

	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}

	// Resolve relative to the project folder (see the create handler).
	absPath, err := filepathAbsEvalFrom(req.Path, projectFolder)
	if err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_worktree_path", fmt.Sprintf("Invalid worktree path: %s", strings.TrimSpace(req.Path)))
		return
	}

	// Prevent removing the current worktree
	if absPath == projectFolder {
		writeJSONErr(w, http.StatusBadRequest, "cannot_remove_current_worktree", "Cannot remove the current worktree")
		return
	}

	ws.mutex.RLock()
	daemonRoot := ws.daemonRoot
	ws.mutex.RUnlock()
	if !worktreePathAllowed(absPath, daemonRoot, projectFolder) {
		writeJSONErr(w, http.StatusBadRequest, "path_outside_project_folder", "Worktree path must stay within the project folder or sit beside it (../)")
		return
	}

	cmd := ws.gitCommandForProjectFolder(projectFolder, "worktree", "remove", "--force", absPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		// git stderr echoes the absolute worktree path; echo only the client path.
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_remove_worktree", fmt.Sprintf("Failed to remove worktree: %s", strings.TrimSpace(req.Path)))
		return
	}

	// Prune now that the worktree is gone so a stale .git/worktrees/<name>
	// registration can't make a later `worktree add` to the same path fail
	// with "already exists". Mirrors the subagent-isolation cleanup path.
	if pruneCmd := ws.gitCommandForProjectFolder(projectFolder, "worktree", "prune"); pruneCmd != nil {
		_ = pruneCmd.Run()
	}

	ws.publishClientEvent(ws.resolveClientID(r), events.EventTypeFileChanged, userFileChanged("", "git_worktree_remove", absPath))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message": "Worktree removed successfully",
		"path":    absPath,
		"output":  strings.TrimSpace(string(output)),
	})
}

// handleAPIGitWorktreeCheckout handles switching to a different worktree
func (ws *ReactWebServer) handleAPIGitWorktreeCheckout(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxQueryBodyBytes)
	var req struct {
		Path string `json:"path"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_json", "Invalid JSON")
		return
	}

	req.Path = strings.TrimSpace(req.Path)
	if req.Path == "" {
		writeJSONErr(w, http.StatusBadRequest, "path_required", "Path is required")
		return
	}

	projectFolder, ok := ws.gitFolderForRequest(w, r)
	if !ok {
		return
	}

	// Resolve relative to the project folder (see the create handler).
	absPath, err := filepathAbsEvalFrom(req.Path, projectFolder)
	if err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_worktree_path", fmt.Sprintf("Invalid worktree path: %s", strings.TrimSpace(req.Path)))
		return
	}

	// Check if the path exists and is a valid worktree
	checkCmd := ws.gitCommandForProjectFolder(projectFolder, "worktree", "list", "--porcelain")
	checkOutput, err := checkCmd.CombinedOutput()
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "failed_to_list_worktrees", fmt.Sprintf("Failed to list worktrees: %s", strings.TrimSpace(req.Path)))
		return
	}

	worktreeExists := false
	for _, line := range strings.Split(string(checkOutput), "\n") {
		if strings.HasPrefix(line, "worktree ") {
			path := strings.TrimPrefix(line, "worktree ")
			if sameWorktreePath(path, absPath) {
				worktreeExists = true
				break
			}
		}
	}

	if !worktreeExists {
		writeJSONErr(w, http.StatusBadRequest, "worktree_not_found", "Worktree not found")
		return
	}

	// Switch project folder directly — do NOT call setClientProjectFolder
	// because it nukes all chat sessions. We preserve chat sessions but
	// clear transient state (agent, terminals) like setClientProjectFolder does.
	//
	// The worktree was already validated via git worktree list --porcelain
	// above, so we trust git as the source of truth and do not reject
	// sibling worktrees with an isWithinProjectFolder(daemonRoot) check.
	clientID := ws.resolveClientID(r)
	ws.mutex.Lock()
	ctx := ws.getOrCreateClientContextLocked(clientID)
	// A checkout moves the whole project folder (every chat follows below), so it
	// becomes the project root that chats without a worktree, worktree
	// clears and a recreated context return to. Only the default client
	// moves the server-level root; the remembered per-client selection is
	// what restores other tabs after a reload or eviction.
	ctx.ProjectRoot = absPath
	ws.setClientActiveRootLocked(clientID, ctx, absPath)

	// Update chat session worktree paths: follow the switch for all sessions
	// whose WorktreePath is empty or matches the previous project folder.
	// Do NOT clobber a chat explicitly bound to a different worktree.
	for _, cs := range ctx.ChatSessions {
		cs.mu.Lock()
		if cs.WorktreePath == "" || cs.WorktreePath == projectFolder {
			cs.WorktreePath = absPath
		}
		cs.mu.Unlock()
	}

	// Close terminal sessions before clearing the reference, so active PTY
	// processes in the old project folder are cleaned up rather than leaked.
	if ctx.Terminal != nil {
		ctx.Terminal.CloseAllSessions()
	}
	ctx.Agent = nil
	ctx.Terminal = nil
	ws.mutex.Unlock()

	// Publish event to notify frontend of project folder change
	ws.publishClientEvent(clientID, events.EventTypeProjectFolderChanged, map[string]interface{}{
		"daemon_root":             ws.GetDaemonRoot(),
		"project_folder":          absPath,
		"previous_project_folder": projectFolder,
		"source":                  "checkout",
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":        "Switched to worktree successfully",
		"path":           absPath,
		"project_folder": absPath,
	})
}

// IsZero checks if WorktreeInfo is zero value (for filtering)
func (wt WorktreeInfo) IsZero() bool {
	return wt.Path == ""
}

// worktreePathAllowed reports whether a worktree path is creatable from
// this project folder: inside the daemon root, the project folder itself, or the
// project folder's PARENT directory (git's conventional sibling-worktree
// location — "../feature-x"). The checkout handler already trusts sibling
// worktrees validated by git worktree list; this extends the same trust to
// creation and removal so the ../ form the UI documents actually works.
func worktreePathAllowed(absPath, daemonRoot, projectFolder string) bool {
	if isWithinProjectFolder(absPath, daemonRoot) || absPath == daemonRoot {
		return true
	}
	if projectFolder == "" {
		return false
	}
	parent := filepath.Dir(projectFolder)
	return absPath == parent || isWithinProjectFolder(absPath, parent)
}

// sameWorktreePath reports whether a path from `git worktree list` names
// absPath. Git for Windows prints forward-slash paths whose case may differ
// from the request, so an identity check on the directory backs up the
// string comparison.
func sameWorktreePath(gitPath, absPath string) bool {
	if filepath.Clean(gitPath) == filepath.Clean(absPath) {
		return true
	}
	a, errA := os.Stat(gitPath)
	b, errB := os.Stat(absPath)
	return errA == nil && errB == nil && os.SameFile(a, b)
}
