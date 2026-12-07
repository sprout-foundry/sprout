package tools

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

// outsideFolder git repo handler tests: repo_dir outside the project folder
// must route through the session permission flow (promptForOffProjectFolderPath)
// instead of being refused outright. Session-allowlisted folders proceed
// silently; unrelated outside repos prompt; same-repo worktrees and
// in-project paths are never gated.
func TestGitHandler_OutsideRepoPermissionFlow(t *testing.T) {
	ws := initProjectFolderRepo(t)
	other := initProjectFolderRepo(t)

	approved := &fakeFSPrompter{approve: true}
	env := ToolEnv{
		ProjectFolder:      ws,
		FileAccessPrompter: approved,
	}
	var h ToolHandler = &gitHandler{}
	args := map[string]interface{}{
		"operation": "tag",
		"args":      "v1.2.3",
		"repo_dir":  other,
	}
	res, err := h.Execute(context.Background(), env, args)
	if err != nil {
		t.Fatalf("approved outside-folder repo_dir failed: %v", err)
	}
	if res.IsError {
		t.Fatalf("approved outside-folder repo_dir returned error: %s", res.Output)
	}
	if approved.called != 1 {
		t.Fatalf("expected prompter called once, got %d", approved.called)
	}
	if approved.lastTool != "git" || approved.lastMode != "write" {
		t.Fatalf("prompter received tool=%s mode=%s", approved.lastTool, approved.lastMode)
	}

	// The tag must have landed in the outside repo, not the project folder.
	out, err := exec.Command("git", "-C", other, "tag", "-l", "v1.2.3").Output() //nolint:gosec // G204: test-driven git invocation with controlled args
	if err != nil {
		t.Fatalf("git tag -l failed in outside repo: %v", err)
	}
	if strings.TrimSpace(string(out)) != "v1.2.3" {
		t.Fatalf("expected tag v1.2.3 in outside repo, got %q", out)
	}
}

func TestGitHandler_OutsideRepoDeniedRefuses(t *testing.T) {
	ws := initProjectFolderRepo(t)
	other := initProjectFolderRepo(t)

	denied := &fakeFSPrompter{approve: false}
	env := ToolEnv{
		ProjectFolder:      ws,
		FileAccessPrompter: denied,
	}
	var h ToolHandler = &gitHandler{}
	res, _ := h.Execute(context.Background(), env, map[string]interface{}{
		"operation": "tag",
		"args":      "v1.2.3",
		"repo_dir":  other,
	})
	if !res.IsError {
		t.Fatalf("denied outside-folder repo_dir must be refused, got: %s", res.Output)
	}
	if !strings.Contains(res.Output, "outside") {
		t.Fatalf("refusal must mention the outside-folder cause, got: %s", res.Output)
	}
	if denied.called != 1 {
		t.Fatalf("expected prompter called once, got %d", denied.called)
	}
}

func TestGitHandler_OutsideRepoNoPrompterRefuses(t *testing.T) {
	ws := initProjectFolderRepo(t)
	other := initProjectFolderRepo(t)

	// No prompt surface: refuse outright (same behavior as before this change).
	env := ToolEnv{ProjectFolder: ws}
	var h ToolHandler = &gitHandler{}
	res, _ := h.Execute(context.Background(), env, map[string]interface{}{
		"operation": "tag",
		"args":      "v1.2.3",
		"repo_dir":  other,
	})
	if !res.IsError {
		t.Fatalf("outside-folder repo_dir with no prompter must be refused, got: %s", res.Output)
	}
	if !strings.Contains(res.Output, "outside") {
		t.Fatalf("refusal must mention the outside-folder cause, got: %s", res.Output)
	}
}

func TestGitHandler_InProjectRepoSkipsPermissionFlow(t *testing.T) {
	ws := initProjectFolderRepo(t)

	approved := &fakeFSPrompter{approve: true}
	env := ToolEnv{
		ProjectFolder:      ws,
		FileAccessPrompter: approved,
	}
	var h ToolHandler = &gitHandler{}
	res, err := h.Execute(context.Background(), env, map[string]interface{}{
		"operation": "tag",
		"args":      "v1.2.3",
		"repo_dir":  ".",
	})
	if err != nil || res.IsError {
		t.Fatalf("in-project repo_dir must not be gated: err=%v output=%s", err, res.Output)
	}
	if approved.called != 0 {
		t.Fatalf("in-project repo_dir must not prompt, got %d calls", approved.called)
	}
}

func TestGitHandler_WorktreeSkipsPermissionFlow(t *testing.T) {
	ws := initProjectFolderRepo(t)
	wt := addLinkedWorktree(t, ws, "perm-wt")

	approved := &fakeFSPrompter{approve: true}
	env := ToolEnv{
		ProjectFolder:      ws,
		FileAccessPrompter: approved,
	}
	var h ToolHandler = &gitHandler{}
	res, err := h.Execute(context.Background(), env, map[string]interface{}{
		"operation": "tag",
		"args":      "v1.2.3",
		"repo_dir":  wt,
	})
	if err != nil || res.IsError {
		t.Fatalf("same-repo worktree must not be gated: err=%v output=%s", err, res.Output)
	}
	if approved.called != 0 {
		t.Fatalf("same-repo worktree must not prompt, got %d calls", approved.called)
	}
}
