package tools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
)

// ResolveRepoDir resolves repoDir against the already-absolute
// absProjectFolder and returns the absolute path. Relative paths join to the
// project folder; absolute paths are used as-is. Existence and directory
// type are checked. Containment is left to the caller.
func ResolveRepoDir(repoDir, absProjectFolder string) (string, error) {
	// Resolve repoDir: if relative, join to project folder; if absolute, use as-is.
	cleanDir := filepath.Clean(repoDir)
	var absRepoDir string
	if filepath.IsAbs(cleanDir) {
		absRepoDir = cleanDir
	} else {
		absRepoDir = filepath.Join(absProjectFolder, cleanDir)
	}

	// Normalize to absolute.
	absRepoDir, err := filepath.Abs(absRepoDir)
	if err != nil {
		return "", agenterrors.NewAgent("git", "resolve repo_dir", err)
	}

	// Verify the directory exists.
	info, err := os.Stat(absRepoDir)
	if err != nil {
		return "", agenterrors.NewNotFoundCause(fmt.Sprintf("repo_dir %q", repoDir), err)
	}
	if !info.IsDir() {
		return "", agenterrors.NewValidation(fmt.Sprintf("repo_dir %q is not a directory", repoDir), nil)
	}

	return absRepoDir, nil
}

// RepoDirSilentlyAllowed reports whether absRepoDir is inside the project
// folder or a linked worktree of the project folder repository (the same
// common git dir) — the paths the git tools may use without prompting.
func RepoDirSilentlyAllowed(absRepoDir, absProjectFolder string) bool {
	if pathWithin(absRepoDir, absProjectFolder) {
		return true
	}
	return sameCommonGitDir(absRepoDir, absProjectFolder)
}

// resolveEffectiveRepoDir resolves repoDir for a state-mutating git tool
// ("git" or "commit") and returns the context and effective directory to use.
// In-project paths and same-repo worktrees pass silently; anything else
// outside the project folder routes through the session permission flow —
// the same gate that covers other outside-folder folders for file tools
// (session allowlist, then the interactive prompt). The returned ctx carries
// the security bypass when approval was granted.
//
// ok=false means the caller must return the given ToolResult as a refusal.
func resolveEffectiveRepoDir(ctx context.Context, env ToolEnv, toolName, repoDir string) (context.Context, string, ToolResult, bool) {
	if env.ProjectFolder == "" {
		return ctx, "", ToolResult{Output: "Invalid repo_dir: project folder is not set", IsError: true}, false
	}
	absProjectFolder, err := filepath.Abs(env.ProjectFolder)
	if err != nil {
		return ctx, "", ToolResult{Output: fmt.Sprintf("Invalid repo_dir: %v", err), IsError: true}, false
	}
	absDir, err := ResolveRepoDir(repoDir, absProjectFolder)
	if err != nil {
		return ctx, "", ToolResult{Output: fmt.Sprintf("Invalid repo_dir: %v", err), IsError: true}, false
	}
	if RepoDirSilentlyAllowed(absDir, absProjectFolder) {
		return ctx, absDir, ToolResult{}, true
	}
	approvedCtx, approved := promptForOffProjectFolderPath(ctx, env, toolName, repoDir, absDir, "write")
	if !approved {
		return ctx, "", ToolResult{Output: fmt.Sprintf("repo_dir %q resolves outside project folder %q (and is not a git worktree of the project folder repository)", repoDir, env.ProjectFolder), IsError: true}, false
	}
	return approvedCtx, absDir, ToolResult{}, true
}
