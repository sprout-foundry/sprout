//go:build !js

package webui

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sprout-foundry/sprout/pkg/events"
)

func gitInit(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "t@example.com"},
		{"config", "user.name", "t"},
		{"commit", "-q", "--allow-empty", "-m", "start"},
	} {
		cmd := exec.Command("git", args...) //nolint:gosec // G204: test helper running git on a temp repo
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// workspaceFolder is a project folder holding two repositories and a plain
// folder, as a workspace's dev space does.
func workspaceFolder(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"shop", "api", "notes"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gitInit(t, filepath.Join(root, "shop"))
	gitInit(t, filepath.Join(root, "api"))
	if err := os.WriteFile(filepath.Join(root, "shop", "page.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func gitTestServer(t *testing.T, folder string) *ReactWebServer {
	t.Helper()
	ws, err := NewReactWebServer(nil, events.NewEventBus(), 0, "127.0.0.1", "", "")
	if err != nil {
		t.Fatal(err)
	}
	ws.daemonRoot = filepath.Dir(folder)
	if _, err := ws.SetProjectFolder(folder); err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestGitDirUnderStaysInTheProjectFolder(t *testing.T) {
	root := workspaceFolder(t)
	if got, err := gitDirUnder(root, "shop"); err != nil || got != filepath.Join(root, "shop") {
		t.Fatalf("shop = %q, %v", got, err)
	}
	if got, err := gitDirUnder(root, "."); err != nil || got != root {
		t.Fatalf(". = %q, %v", got, err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"..", "../x", "/etc", "shop/../..", "escape", "missing"} {
		if _, err := gitDirUnder(root, bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestGitRepositoriesListsTheRepositoriesUnderAFolder(t *testing.T) {
	root := workspaceFolder(t)
	ws := gitTestServer(t, root)
	rec := httptest.NewRecorder()
	ws.handleAPIGitRepositories(rec, httptest.NewRequest(http.MethodGet, "/api/git/repositories", nil))
	var got gitRepositoriesResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, rec.Body.String())
	}
	if got.RootIsRepo || len(got.Repositories) != 2 {
		t.Fatalf("answer = %+v", got)
	}
	api, shop := got.Repositories[0], got.Repositories[1]
	if api.Dir != "api" || api.Changes != 0 || api.Branch != "main" {
		t.Errorf("api = %+v", api)
	}
	if shop.Dir != "shop" || shop.Changes != 1 {
		t.Errorf("shop = %+v", shop)
	}

	rec = httptest.NewRecorder()
	gitTestServer(t, filepath.Join(root, "shop")).handleAPIGitRepositories(rec, httptest.NewRequest(http.MethodGet, "/api/git/repositories", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !got.RootIsRepo || len(got.Repositories) != 0 {
		t.Fatalf("a repository's own folder = %+v, %v", got, err)
	}
}

// A commit names its repository in the body, which its handler decodes
// before it looks the folder up: the middleware has read dir by then.
func TestGitCommitActsOnTheRepositoryItsBodyNames(t *testing.T) {
	root := workspaceFolder(t)
	ws := gitTestServer(t, root)
	shop := filepath.Join(root, "shop")
	add := exec.Command("git", "add", "page.html")
	add.Dir = shop
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	handler := gitDirMiddleware(http.HandlerFunc(ws.handleAPIGitCommit))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/git/commit", strings.NewReader(`{"message":"Add the page","dir":"shop"}`))
	req.Header.Set("Content-Type", "application/json")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("commit: %d %s", rec.Code, rec.Body.String())
	}
	log := exec.Command("git", "log", "-1", "--format=%s")
	log.Dir = shop
	out, err := log.Output()
	if err != nil || strings.TrimSpace(string(out)) != "Add the page" {
		t.Fatalf("shop's last commit = %q, %v", out, err)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/git/commit", strings.NewReader(`{"message":"x","dir":"../elsewhere"}`))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("a dir outside the folder: %d %s", rec.Code, rec.Body.String())
	}
}

// A deep-review fix runs in the repository the request names, and in the
// agent's own folder when it names none.
func TestReviewRepoFolderFollowsDir(t *testing.T) {
	root := workspaceFolder(t)
	ws := gitTestServer(t, root)
	pick := func(body string) (string, bool, int) {
		rec := httptest.NewRecorder()
		folder, ok := ws.reviewRepoFolder(rec, httptest.NewRequest(http.MethodPost, "/api/git/deep-review/fix/start", strings.NewReader(body)))
		return folder, ok, rec.Code
	}
	if folder, ok, _ := pick(`{"review_output":"x"}`); !ok || folder != "" {
		t.Errorf("no dir = %q, %v", folder, ok)
	}
	if folder, ok, _ := pick(`{"review_output":"x","dir":"shop"}`); !ok || folder != filepath.Join(root, "shop") {
		t.Errorf("dir shop = %q, %v", folder, ok)
	}
	if _, ok, code := pick(`{"review_output":"x","dir":"../out"}`); ok || code != http.StatusBadRequest {
		t.Errorf("dir outside = %v, %d", ok, code)
	}
}

// Reading dir must leave the whole body for the handler, however large.
func TestGitDirMiddlewareKeepsTheWholeBody(t *testing.T) {
	big := strings.Repeat("x", 3<<20)
	body := `{"dir":"shop","review_output":"` + big + `"}`
	var got string
	var dir string
	handler := gitDirMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got = string(raw)
		dir = requestGitDir(r)
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/git/deep-review/fix", strings.NewReader(body)))
	if len(got) != len(body) || dir != "shop" {
		t.Fatalf("handler read %d of %d bytes, dir %q", len(got), len(body), dir)
	}
}
