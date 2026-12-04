package webui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A project folder may hold several repositories side by side instead of
// being one (a workspace's projects, cloned repos). A git request names the
// one it acts on with dir: a folder under the project folder, in the query
// or, on a POST, in the JSON body.

var errGitDirOutside = errors.New("dir must be a folder inside the project folder")

type gitDirKey struct{}

// gitDirMiddleware reads a git request's dir before its handler runs, which
// may decode the body first, and keeps it on the request's context.
func gitDirMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/api/git/") {
			// Kept even when empty, so the handler does not read the body again.
			r = r.WithContext(context.WithValue(r.Context(), gitDirKey{}, requestGitDir(r)))
		}
		next.ServeHTTP(w, r)
	})
}

// requestGitDir is the dir a git request names, or "".
func requestGitDir(r *http.Request) string {
	if d, ok := r.Context().Value(gitDirKey{}).(string); ok {
		return d
	}
	if d := strings.TrimSpace(r.URL.Query().Get("dir")); d != "" {
		return d
	}
	if r.Method == http.MethodGet || r.Body == nil {
		return ""
	}
	// The handler reads the body after this, so it gets all of it back.
	raw, err := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	if err != nil {
		return ""
	}
	var body struct {
		Dir string `json:"dir"`
	}
	if json.Unmarshal(raw, &body) != nil {
		return ""
	}
	return strings.TrimSpace(body.Dir)
}

// gitDirUnder resolves dir under root, refusing one that leaves it.
func gitDirUnder(root, dir string) (string, error) {
	if filepath.IsAbs(dir) {
		return "", errGitDirOutside
	}
	clean := filepath.Clean(filepath.FromSlash(dir))
	if clean == "." {
		return root, nil
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", errGitDirOutside
	}
	path := filepath.Join(root, clean)
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(root, resolved); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errGitDirOutside
	}
	if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
		return "", errGitDirOutside
	}
	return resolved, nil
}

// gitFolderForRequest is the folder a git request acts on: the repository
// its dir names, else the project folder. A dir it cannot use is answered
// with 400 and ok false.
func (ws *ReactWebServer) gitFolderForRequest(w http.ResponseWriter, r *http.Request) (folder string, ok bool) {
	root := ws.getProjectFolderForRequest(r)
	dir := requestGitDir(r)
	if dir == "" {
		return root, true
	}
	folder, err := gitDirUnder(root, dir)
	if err != nil {
		writeJSONErr(w, http.StatusBadRequest, "invalid_dir", "dir "+dir+": "+err.Error())
		return "", false
	}
	return folder, true
}

// gitRepository is one repository under the project folder.
type gitRepository struct {
	Dir     string `json:"dir"`
	Name    string `json:"name"`
	Branch  string `json:"branch"`
	Changes int    `json:"changes"`
	Ahead   int    `json:"ahead"`
	Behind  int    `json:"behind"`
}

// isGitRepoTop reports whether folder is the top of a git repository (a .git
// folder, or a .git file as a worktree or submodule has).
func isGitRepoTop(folder string) bool {
	_, err := os.Stat(filepath.Join(folder, ".git"))
	return err == nil
}

// gitRepositoriesResponse is GET /api/git/repositories.
type gitRepositoriesResponse struct {
	Message      string          `json:"message"`
	RootIsRepo   bool            `json:"root_is_repo"`
	Repositories []gitRepository `json:"repositories"`
}

// handleAPIGitRepositories lists the repositories the Source Control panel
// shows: none when the project folder is in a repository, else every
// repository one level under it, each with its branch and how many files it
// changed.
func (ws *ReactWebServer) handleAPIGitRepositories(w http.ResponseWriter, r *http.Request) {
	root := ws.getProjectFolderForRequest(r)
	out := gitRepositoriesResponse{Message: "success", Repositories: []gitRepository{}}
	if ws.gitCommandForProjectFolder(root, "rev-parse", "--is-inside-work-tree").Run() == nil {
		out.RootIsRepo = true
		writeJSON(w, http.StatusOK, out)
		return
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		writeJSONErr(w, http.StatusInternalServerError, "read_failed", err.Error())
		return
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		folder := filepath.Join(root, e.Name())
		if !isGitRepoTop(folder) {
			continue
		}
		repo := gitRepository{Dir: e.Name(), Name: e.Name()}
		if status, err := ws.getGitStatusForProjectFolder(folder); err == nil && status != nil {
			repo.Branch = status.Branch
			repo.Ahead, repo.Behind = status.Ahead, status.Behind
			changed := map[string]bool{}
			for _, list := range [][]GitFile{status.Staged, status.Modified, status.Untracked, status.Deleted, status.Renamed} {
				for _, f := range list {
					changed[f.Path] = true
				}
			}
			repo.Changes = len(changed)
		}
		out.Repositories = append(out.Repositories, repo)
	}
	sort.Slice(out.Repositories, func(i, j int) bool { return out.Repositories[i].Name < out.Repositories[j].Name })
	writeJSON(w, http.StatusOK, out)
}
