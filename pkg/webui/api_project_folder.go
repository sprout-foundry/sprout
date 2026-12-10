//go:build !js

package webui

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/events"
)

var (
	projectsCache     []ProjectInfo
	projectsCacheTime time.Time
	projectsCacheRoot string
	projectsCacheMu   sync.RWMutex
)

// cachedProjectsIn returns the discovered projects under root, reusing a
// recent scan when one is available.
//
// The scan reads every non-hidden directory under root to depth 2, which on a
// home directory is both slow and privacy-prompt-inducing. A single page load
// calls GET /api/project-folder from ~10 places (useAppInitialization, useProjectFolder,
// ProjectFolderBar, useFileIndex, lspClientService, …); without this the walk ran
// once per call.
// The cache holds the raw scan only. Callers that decorate the list (e.g.
// prepending the daemon root) must do so on the returned copy, or the
// decoration leaks into the next reader.
func cachedProjectsIn(root string) (projects []ProjectInfo, wasCached bool) {
	projectsCacheMu.RLock()
	if projectsCacheRoot == root && time.Since(projectsCacheTime) < projectsCacheTTL {
		cached := projectsCache
		projectsCacheMu.RUnlock()
		return cached, true
	}
	projectsCacheMu.RUnlock()

	projects = FindProjectsInDirectory(root, 2)

	projectsCacheMu.Lock()
	projectsCache = projects
	projectsCacheRoot = root
	projectsCacheTime = time.Now()
	projectsCacheMu.Unlock()

	return projects, false
}

// buildAPIStats gathers the server-statistics payload for the client the
// request belongs to. Both the plain /api/stats handler and the Huma
// operation build the response through this helper so the two paths cannot
// drift. r is the originating request (never nil in either path).
func (ws *ReactWebServer) buildAPIStats(r *http.Request) map[string]interface{} {
	clientID := ws.resolveClientID(r)
	chatID := ws.resolveChatID(r, clientID)
	// Ensure the client context exists before gathering stats and build the
	// response under the lock — getOrCreateClientContextLocked may mutate the
	// map, and the subsequent read must observe a consistent snapshot.
	ws.mutex.Lock()
	ws.getOrCreateClientContextLocked(clientID)
	stats := ws.gatherStatsForClientIDLocked(clientID)
	// Add chat session info to the stats response
	if ctx := ws.clientContexts[clientID]; ctx != nil {
		stats["active_chat_id"] = ctx.getActiveChatID()
		stats["chat_session_count"] = len(ctx.ChatSessions)
		if cs := ctx.getChatSession(chatID); cs != nil {
			cs.mu.Lock()
			stats["chat_id"] = chatID
			stats["is_processing"] = cs.ActiveQuery
			if cs.ActiveQuery && cs.CurrentQuery != "" {
				stats["chat_current_query"] = cs.CurrentQuery
			}
			cs.mu.Unlock()
		}
	}
	ws.mutex.Unlock()

	// If the locked function didn't find an agent (clientCtx.Agent was nil),
	// use one bound to the client's default chat — outside the lock, since
	// peekClientAgent acquires ws.mutex itself. Stats never build an agent
	// (see gatherStatsForClientID); the config fallback below names the
	// provider and model until one exists.
	if stats["provider"] == "" && clientID != "" {
		if agentInst := ws.peekClientAgent(clientID); agentInst != nil {
			populateAgentStats(stats, agentInst)
		}
	}

	// Fill provider/model from user config when no agent exists yet, so
	// the frontend doesn't flash "no provider" — outside ws.mutex because
	// configuration.Load does disk I/O and would extend the exclusive-lock
	// window on every /api/stats poll.
	if stats["provider"] == "" {
		if cfg, cfgErr := configuration.Load(); cfgErr == nil && cfg != nil {
			if p := strings.TrimSpace(cfg.LastUsedProvider); p != "" && p != "editor" {
				stats["provider"] = p
				stats["model"] = cfg.GetModelForProvider(p)
			}
		}
	}

	return stats
}

// handleAPIProjectFolder handles API requests for reading and updating the active project folder.
func (ws *ReactWebServer) handleAPIProjectFolder(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		ws.handleAPIProjectFolderGet(w, r)
	case http.MethodPost:
		ws.handleAPIProjectFolderSet(w, r)
	default:
		writeJSONErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	}
}

func (ws *ReactWebServer) handleAPIProjectFolderGet(w http.ResponseWriter, r *http.Request) {
	clientCtx := ws.projectFolderViewForRequest(r)
	projectFolder := clientCtx.ProjectFolder
	isProject, markers := IsProjectDirectory(projectFolder)

	// Home-project-folder gate (SP-130). The two cases are decided by different
	// evidence and must not be mixed:
	//
	//   home     → consent decides, full stop. Project markers are meaningless
	//              here; `.sprout` exists in $HOME on every install because
	//              sprout put it there.
	//   non-home → project markers decide, as before.
	//
	// The old form (`!isProject || (isHome && !consented)`) leaned on $HOME
	// scoring as a project via that `.sprout` marker, so down-weighting the
	// marker would otherwise have kept re-prompting users who had already
	// consented.
	projectFolderIsHome := isHomeProjectFolder(projectFolder)
	homeConsented := hasHomeProjectFolderConsent()
	needsSelection := !isProject
	if projectFolderIsHome {
		needsSelection = !homeConsented
	}

	response := map[string]interface{}{
		"daemon_root":                    ws.GetDaemonRoot(),
		"project_folder":                 projectFolder,
		"is_project":                     isProject,
		"project_markers":                markers,
		"needs_project_folder_selection": needsSelection,
		"recent_project_folders":         GetRecentProjectFolders(),
		"project_folder_is_home":         projectFolderIsHome,
		"home_dir":                       resolveHomeDir(),
	}

	// Suggest nearby projects only when selection is actually needed. Moving
	// this out of the unconditional !isProject path means we no longer perform
	// the recursive home-directory walk on every page load once a real project
	// is selected — that walk was tripping macOS TCC media-library prompts.
	if needsSelection {
		suggested, _ := cachedProjectsIn(ws.GetDaemonRoot())
		response["suggested_projects"] = suggested
	}

	if clientCtx.SSHHostAlias != "" {
		sshContext := map[string]interface{}{
			"host_alias":  clientCtx.SSHHostAlias,
			"session_key": clientCtx.SSHSessionKey,
			"is_remote":   true,
			"launch_mode": "ssh",
		}
		if clientCtx.SSHLauncherURL != "" {
			sshContext["launcher_url"] = clientCtx.SSHLauncherURL
		}
		if clientCtx.SSHHomePath != "" {
			sshContext["home_path"] = clientCtx.SSHHomePath
		}
		response["ssh_context"] = sshContext
	}
	writeJSON(w, http.StatusOK, response)
}

func (ws *ReactWebServer) handleAPIProjectFolderSet(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxQueryBodyBytes)

	var req struct {
		Path        string `json:"path"`
		ConsentHome bool   `json:"consent_home"`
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

	clientID := ws.resolveClientID(r)

	// When running behind the SSH proxy, the frontend sends the locally-resolved
	// absolute path. We need to store the remote path format instead so that
	// relative path resolution (like for pasted images) works correctly on the
	// remote backend.
	//
	// The SSH session already has the remote project folder path (e.g., "$HOME/project").
	// We use that directly instead of the locally-resolved absolute path.
	if req.Path != "" && ws.isSSHProxyRequest(r) {
		session := ws.getSSHSessionForProxyRequest(r)
		if session != nil && session.RemoteProjectFolderPath != "" {
			// Use the remote project folder path directly - it's what the remote
			// backend needs for correct relative path resolution
			req.Path = session.RemoteProjectFolderPath
		}
	}

	// Home-project-folder consent gate (SP-130): selecting the home directory as
	// the project folder is an intentional, high-blast-radius choice (the agent
	// gains access to all files under ~). Require explicit consent on the
	// request and persist it so it is not re-prompted on every launch.
	//
	// Skipped for SSH proxy requests — the remote home is not the local home,
	// and SSH project folders are explicitly selected via the remote picker.
	// Canonicalize the path before checking so that ~ / $HOME / relative
	// paths are resolved to their real target (otherwise a raw "~" bypasses
	// this gate and only gets caught by the defense-in-depth check in
	// setClientProjectFolder, which returns a generic error instead of the
	// structured consent error the frontend expects).
	//
	// Consent is recorded BEFORE the active-query check below. The gate UI
	// dismisses on consent alone (GET computes needs_workspace_selection
	// from the consent file, not from the project folder state), and the modal
	// blocks every other control — if a query were stuck active, rejecting
	// here would leave the user trapped behind an undismissable overlay
	// with no way to record the very consent they just granted.
	if !ws.isSSHProxyRequest(r) {
		if canonicalPath, cerr := filepathAbsEval(req.Path); cerr == nil {
			if isHomeProjectFolder(canonicalPath) && !hasHomeProjectFolderConsent() {
				if req.ConsentHome {
					if err := recordHomeProjectFolderConsent(); err != nil {
						ws.log().Warn("failed to record home-project-folder consent", slog.Any("err", err))
					}
				} else {
					writeJSON(w, http.StatusForbidden, map[string]interface{}{
						"error": "Selecting the home directory as project folder requires explicit consent. The agent will have access to all files under your home directory.",
						"code":  "home_project_folder_requires_consent",
					})
					return
				}
			}
		}
	}

	// Reject project folder changes only for the window that currently owns an active run.
	if ws.hasActiveQueryForClient(clientID) {
		writeJSON(w, http.StatusConflict, map[string]interface{}{
			"error":          "cannot change project folder while an agent query is active. Wait for the query to complete before switching.",
			"code":           "query_in_progress",
			"active_queries": 1,
		})
		return
	}

	// Capture the previous project folder before setting the new one
	previousProjectFolder := ws.getProjectFolderForRequest(r)

	projectFolder, err := ws.setClientProjectFolder(clientID, req.Path)
	if err != nil {
		// setClientProjectFolder wraps OS errors carrying the resolved
		// absolute path; echo only the client-supplied path.
		writeJSONErr(w, http.StatusBadRequest, "project_folder_update_failed", fmt.Sprintf("Failed to set project folder: %s", strings.TrimSpace(req.Path)))
		return
	}

	// Record this project folder as recently used.
	RecordProjectFolder(projectFolder)

	ws.publishClientEvent(clientID, events.EventTypeProjectFolderChanged, map[string]interface{}{
		"daemon_root":             ws.GetDaemonRoot(),
		"project_folder":          projectFolder,
		"previous_project_folder": previousProjectFolder,
	})

	response := map[string]interface{}{
		"daemon_root":    ws.GetDaemonRoot(),
		"message":        "Project folder updated",
		"project_folder": projectFolder,
	}
	clientCtx := ws.projectFolderViewForRequest(r)
	if clientCtx.SSHHostAlias != "" {
		sshContext := map[string]interface{}{
			"host_alias":  clientCtx.SSHHostAlias,
			"session_key": clientCtx.SSHSessionKey,
			"is_remote":   true,
			"launch_mode": "ssh",
		}
		if clientCtx.SSHLauncherURL != "" {
			sshContext["launcher_url"] = clientCtx.SSHLauncherURL
		}
		if clientCtx.SSHHomePath != "" {
			sshContext["home_path"] = clientCtx.SSHHomePath
		}
		response["ssh_context"] = sshContext
	}
	writeJSON(w, http.StatusOK, response)
}

func (ws *ReactWebServer) handleAPIProjectFolderBrowse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		return
	}

	daemonRoot := ws.GetDaemonRoot()
	// Resolve symlinks so the comparison against canonicalDir (which has
	// symlinks resolved by canonicalizePath) works on macOS where
	// /var/folders is a symlink to /private/var/folders.
	resolvedDaemonRoot := daemonRoot
	if evaled, err := filepath.EvalSymlinks(daemonRoot); err == nil {
		resolvedDaemonRoot = evaled
	}
	clientDir := strings.TrimSpace(r.URL.Query().Get("path"))
	dir := clientDir
	if dir == "" {
		dir = resolvedDaemonRoot
	}

	canonicalDir, err := canonicalizePath(dir, resolvedDaemonRoot, false)
	if err != nil {
		// canonicalize errors wrap OS errors that embed the resolved absolute
		// path; echo only the client-supplied dir when one was supplied.
		msg := "Invalid directory"
		if clientDir != "" {
			msg = fmt.Sprintf("Invalid directory: %s", clientDir)
		}
		writeJSONErr(w, http.StatusBadRequest, "invalid_directory", msg)
		return
	}
	if canonicalDir != resolvedDaemonRoot && !isWithinProjectFolder(canonicalDir, resolvedDaemonRoot) {
		writeJSONErr(w, http.StatusForbidden, "directory_outside_daemon_root", "Directory outside daemon root")
		return
	}

	entries, err := os.ReadDir(canonicalDir)
	if err != nil {
		// os.ReadDir embeds the resolved absolute path; echo the client-supplied
		// dir when one was supplied, otherwise a static message.
		msg := "Failed to read directory"
		if clientDir != "" {
			msg = fmt.Sprintf("Failed to read directory: %s", clientDir)
		}
		writeJSONErr(w, http.StatusInternalServerError, "directory_read_failed", msg)
		return
	}

	files := make([]map[string]interface{}, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		fileInfo := map[string]interface{}{
			"name": entry.Name(),
			"path": filepath.Join(canonicalDir, entry.Name()),
			"type": "file",
		}
		if entry.IsDir() {
			fileInfo["type"] = "directory"
		}
		fileInfo["size"] = info.Size()
		fileInfo["modified"] = info.ModTime().Unix()
		files = append(files, fileInfo)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"message":        "success",
		"path":           canonicalDir,
		"daemon_root":    daemonRoot,
		"project_folder": ws.getProjectFolderForRequest(r),
		"files":          files,
	})
}

// isSSHProxyRequest checks if the request came through the SSH proxy tunnel.
// It does this by checking if the request path starts with "/ssh/" or if the
// remote client is connected via SSH.
func (ws *ReactWebServer) isSSHProxyRequest(r *http.Request) bool {
	// Check if the path indicates an SSH proxy request
	if strings.HasPrefix(r.URL.Path, "/ssh/") {
		return true
	}
	// Also check the client context for SSH session
	clientID := ws.resolveClientID(r)
	if clientID != "" {
		ctx := ws.getOrCreateClientContext(clientID)
		if ctx != nil && ctx.SSHSessionKey != "" {
			return true
		}
	}
	return false
}

// getSSHSessionForProxyRequest looks up the SSH session for a proxied request.
// Returns nil if not an SSH proxy request.
func (ws *ReactWebServer) getSSHSessionForProxyRequest(r *http.Request) *sshProjectFolderSession {
	// Extract session key from /ssh/{sessionKey}/ path
	if !strings.HasPrefix(r.URL.Path, "/ssh/") {
		return nil
	}
	trimmed := strings.TrimPrefix(r.URL.Path, "/ssh/")
	var sessionKey string
	if idx := strings.Index(trimmed, "/"); idx >= 0 {
		sessionKey = trimmed[:idx]
	} else {
		sessionKey = trimmed
	}
	sessionKey, _ = url.PathUnescape(sessionKey)

	ws.sshSessionsMu.Lock()
	defer ws.sshSessionsMu.Unlock()
	return ws.sshSessions[sessionKey]
}

const projectsCacheTTL = 5 * time.Minute

func (ws *ReactWebServer) handleAPIProjectFolderProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONErr(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		return
	}

	daemonRoot := ws.GetDaemonRoot()
	scanned, cached := cachedProjectsIn(daemonRoot)

	// Check if daemon root itself is a project and prepend it. Built on a copy
	// so the prepended entry never lands in the shared cache.
	projects := scanned
	if isProj, markers := IsProjectDirectory(daemonRoot); isProj {
		rootInfo := ProjectInfo{
			Path:    daemonRoot,
			Name:    filepath.Base(daemonRoot),
			Markers: markers,
		}
		projects = append([]ProjectInfo{rootInfo}, scanned...)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"projects":    projects,
		"daemon_root": ws.GetDaemonRoot(),
		"cached":      cached,
	})
}

// clientProjectFolderView is a copy of the project-folder-related client context
// fields, read under ws.mutex: handlers that switch chats or worktrees write
// them concurrently.
type clientProjectFolderView struct {
	ProjectFolder  string
	SSHHostAlias   string
	SSHSessionKey  string
	SSHLauncherURL string
	SSHHomePath    string
}

func (ws *ReactWebServer) projectFolderViewForRequest(r *http.Request) clientProjectFolderView {
	ctx := ws.getClientContextForRequest(r)
	ws.mutex.RLock()
	defer ws.mutex.RUnlock()
	return clientProjectFolderView{
		ProjectFolder:  ctx.ProjectFolder,
		SSHHostAlias:   ctx.SSHHostAlias,
		SSHSessionKey:  ctx.SSHSessionKey,
		SSHLauncherURL: ctx.SSHLauncherURL,
		SSHHomePath:    ctx.SSHHomePath,
	}
}
