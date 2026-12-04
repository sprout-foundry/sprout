package git

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"

	"github.com/sprout-foundry/sprout/pkg/credentials"
)

// ErrNoGitHubAuth is the sentinel returned when neither a GH_TOKEN nor the gh
// CLI are available for PR creation.  The wrapped error message contains the
// exact gh pr create command the user can run manually.
var ErrNoGitHubAuth = errors.New("no GitHub authentication available")

// resolveGitHubCredential is the function used to look up a GitHub credential
// from the active credential store. The default implementation calls
// credentials.GetFromActiveBackend("github"). Tests may override this variable
// to avoid touching real credential storage.
var resolveGitHubCredential = func() (string, error) {
	token, _, err := credentials.GetFromActiveBackend("github")
	if err != nil {
		return "", err
	}
	return token, nil
}

// ---------------------------------------------------------------------------
// Public types
// ---------------------------------------------------------------------------

// PullRequestRequest describes a pull request to create.
type PullRequestRequest struct {
	Title     string // PR title (required)
	Body      string // PR body; synthesised from commits when empty
	Base      string // target branch; default = repo default branch
	Head      string // source branch; default = current HEAD branch
	Draft     bool
	Reviewers []string // usernames (API-only; ignored by gh CLI fallback)
}

// PullRequestResult holds the outcome of a successful PR creation.
type PullRequestResult struct {
	URL    string `json:"html_url"`
	Number int    `json:"number"`
	State  string `json:"state"` // "open" or "closed"
}

// ---------------------------------------------------------------------------
// Package-level hooks for testability
// ---------------------------------------------------------------------------

// RunGhCommand is the function used to invoke the gh CLI.  The default
// implementation simply calls exec.CommandContext("gh", args...).  Tests may
// override this variable to avoid a real binary.
//
// NOTE: this variable is intentionally not safe for concurrent writes —
// override it in init() or TestMain, not mid-flight.
var RunGhCommand = func(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return out, err
}

// prHTTPClient is the HTTP client used for GitHub REST API calls.  Tests
// may override it to use httptest.Server.
var prHTTPClient = http.DefaultClient

// GitHubAPIBaseURL is the base URL for the GitHub REST API.  Tests may
// override it to point at an httptest server.
var GitHubAPIBaseURL = "https://api.github.com"

// GetDefaultBranch returns the default branch name for the repo rooted at
// repoDir — "main", not "origin/main".  It reads
//
//	git symbolic-ref refs/remotes/origin/HEAD
//
// which yields "refs/remotes/origin/main", strips the remote prefix, and
// falls back to "main" when the ref is absent.  Tests may override this variable.
var GetDefaultBranch = func(ctx context.Context, repoDir string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "symbolic-ref", "refs/remotes/origin/HEAD")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return "main", nil // graceful fallback
	}
	ref := strings.TrimSpace(string(out)) // e.g. "refs/remotes/origin/main"
	_, name, found := strings.Cut(ref, "refs/remotes/origin/")
	if !found || name == "" || name == "HEAD" {
		return "main", nil // unexpected shape — fall back
	}
	return name, nil
}

// ---------------------------------------------------------------------------
// Exported helpers
// ---------------------------------------------------------------------------

// ParseGitHubRemoteURL extracts the owner and repository name from a GitHub
// remote URL.  It supports both HTTPS and SSH formats:
//
//	https://github.com/owner/repo.git     -> owner, repo
//	git@github.com:owner/repo.git         -> owner, repo
//
// Returns an error for non-GitHub remotes or unrecognised formats.
func ParseGitHubRemoteURL(remoteURL string) (owner, repo string, err error) {
	// HTTPS format
	if strings.HasPrefix(remoteURL, "https://github.com/") || strings.HasPrefix(remoteURL, "http://github.com/") {
		trimmed := strings.TrimPrefix(remoteURL, "https://github.com/")
		trimmed = strings.TrimPrefix(trimmed, "http://github.com/")
		return splitOwnerRepo(trimmed)
	}

	// SSH format: git@github.com:owner/repo.git
	if strings.HasPrefix(remoteURL, "git@github.com:") {
		trimmed := strings.TrimPrefix(remoteURL, "git@github.com:")
		return splitOwnerRepo(trimmed)
	}

	return "", "", fmt.Errorf("unsupported git remote URL format: %q", remoteURL)
}

// splitOwnerRepo extracts "owner/repo" from a raw path like "owner/repo.git".
func splitOwnerRepo(raw string) (string, string, error) {
	// Strip .git suffix.
	raw = strings.TrimSuffix(raw, ".git")

	parts := strings.SplitN(raw, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", fmt.Errorf("failed to parse owner/repo from %q", raw)
	}
	return parts[0], parts[1], nil
}

// ---------------------------------------------------------------------------
// Public API
// ---------------------------------------------------------------------------

// CreatePullRequest creates a pull request for the given repoDir.
//
// Resolution order:
//
//  1. In a Sprout Foundry project folder, the platform (any git host it supports)
//  2. GitHub REST API (credential store → GH_TOKEN env var)
//  3. gh pr create shell-out (fallback when no token available)
//  4. Structured error with the exact gh command the user can run manually
//
// Outside a platform project folder, a remote on a host other than GitHub that gh
// cannot serve either gets a plain error naming the host.
//
// If req.Head is empty, the current branch name is used.
// If req.Base is empty, the repository's default branch is inferred.
// If req.Body is empty, a body is synthesised from commit messages between
// base and head.
func CreatePullRequest(ctx context.Context, repoDir string, req PullRequestRequest) (*PullRequestResult, error) {
	// --- Resolve head / base ---
	head, err := resolveHead(ctx, repoDir, req.Head)
	if err != nil {
		return nil, fmt.Errorf("resolve head branch: %w", err)
	}
	base, err := resolveBase(ctx, repoDir, req.Base)
	if err != nil {
		return nil, fmt.Errorf("resolve base branch: %w", err)
	}

	// --- Synthesise body if empty ---
	body := req.Body
	if body == "" {
		body, err = synthesizePRBody(ctx, repoDir, base, head)
		if err != nil {
			// Non-fatal: proceed with empty body
			body = ""
		}
	}

	// --- Auto-push head if it has no upstream (best-effort) ---
	var pushErr error
	if pushErr = ensureBranchPushed(ctx, repoDir, head); pushErr != nil {
		// Best-effort: still try the API and gh CLI below.
		// If everything else fails, the final error will mention the push problem too.
	}

	// --- In a platform project folder, the platform opens it on any host ---
	// An HTTP answer from the platform is final; only an unreachable
	// platform falls through to the GitHub paths below.
	var platformErr error
	if apiURL, projectFolderID, wsToken, ok := platformDevSpace(); ok {
		result, err := createPRViaPlatform(ctx, apiURL, projectFolderID, wsToken, head, base, req.Title, body, req.Draft)
		if err == nil {
			return result, nil
		}
		var answered *httpErrorStatus
		if errors.As(err, &answered) {
			return nil, err
		}
		platformErr = err
	}

	// --- Try GitHub REST API first ---
	// Resolution order: credential store → GH_TOKEN env → gh CLI fallback.
	var token string
	var apiErr error
	if credToken, credErr := resolveGitHubCredential(); credErr == nil && credToken != "" {
		token = credToken
	} else {
		token = os.Getenv("GH_TOKEN")
	}
	if token != "" {
		owner, repo, getErr := getOwnerRepo(ctx, repoDir)
		if getErr == nil {
			result, createErr := createPRViaAPI(ctx, owner, repo, head, base, req.Title, body, req.Draft, token)
			if createErr == nil {
				return result, nil
			}
			// 401 -> fall through to gh CLI
			if !isHTTPError(createErr, http.StatusUnauthorized) {
				return nil, createErr
			}
			apiErr = createErr
		} else {
			apiErr = getErr
		}
		// If we couldn't resolve owner/repo, fall through to gh
	}

	// --- Fallback: gh pr create ---
	result, ghErr := createPRViaGH(ctx, repoDir, head, base, req.Title, body, req.Draft)
	if ghErr == nil {
		return result, nil
	}

	// --- Both failed. A host gh cannot serve needs the platform ---
	if host, ok := originHost(ctx, repoDir); ok && host != "github.com" {
		msg := fmt.Sprintf("opening a pull request on %s is supported from a Sprout Foundry project folder; push %q and open the request on %s", host, head, host)
		if platformErr != nil {
			msg += fmt.Sprintf(" (platform error: %s)", platformErr)
		}
		if pushErr != nil {
			msg += fmt.Sprintf(" (push error: %s)", pushErr)
		}
		return nil, errors.New(msg)
	}

	// --- Both failed — build structured error ---
	fallbackCmd := buildFallbackGHCommand(head, base, req.Title, body, req.Draft)
	details := fmt.Sprintf("\n\t%s", fallbackCmd)
	if apiErr != nil {
		details += fmt.Sprintf("\n\nAPI error: %s", apiErr)
	}
	details += fmt.Sprintf("\ngh error: %s", ghErr)
	if pushErr != nil {
		details += fmt.Sprintf("\npush error: %s", pushErr)
	}
	return nil, fmt.Errorf("%w:%s", ErrNoGitHubAuth, details)
}

// ---------------------------------------------------------------------------
// Branch resolution
// ---------------------------------------------------------------------------

// resolveHead returns the source branch name.  If given, use it; otherwise
// read the current branch from git.
func resolveHead(ctx context.Context, repoDir string, head string) (string, error) {
	if head != "" {
		return head, nil
	}
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("get current branch: %w", err)
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || branch == "HEAD" {
		return "", errors.New("no current branch (detached HEAD)")
	}
	return branch, nil
}

// resolveBase returns the target branch name.  If given, use it; otherwise
// infer the repository's default branch.
func resolveBase(ctx context.Context, repoDir string, base string) (string, error) {
	if base != "" {
		return base, nil
	}
	return GetDefaultBranch(ctx, repoDir)
}

// originHost returns the host name of the origin remote ("github.com",
// "gitlab.com", ...), for HTTPS and scp-style SSH remotes.
func originHost(ctx context.Context, repoDir string) (string, bool) {
	cmd := exec.CommandContext(ctx, "git", "remote", "get-url", "origin")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return remoteHost(strings.TrimSpace(string(out)))
}

// remoteHost parses a git remote URL's host name.
func remoteHost(remoteURL string) (string, bool) {
	if u, err := url.Parse(remoteURL); err == nil && u.Scheme != "" {
		// A local path remote (file://) has no host.
		return strings.ToLower(u.Hostname()), u.Hostname() != ""
	}
	// scp-style: [user@]host:path
	if at := strings.Index(remoteURL, "@"); at >= 0 {
		remoteURL = remoteURL[at+1:]
	}
	if host, _, ok := strings.Cut(remoteURL, ":"); ok && host != "" && !strings.Contains(host, "/") {
		return strings.ToLower(host), true
	}
	return "", false
}

// getOwnerRepo parses the origin remote URL and returns owner/repo for GitHub
// remotes.  Returns an error for non-GitHub remotes.
func getOwnerRepo(ctx context.Context, repoDir string) (owner, repo string, err error) {
	cmd := exec.CommandContext(ctx, "git", "remote", "get-url", "origin")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("get remote URL: %w", err)
	}
	remoteURL := strings.TrimSpace(string(out))
	return ParseGitHubRemoteURL(remoteURL)
}

// ---------------------------------------------------------------------------
// Body synthesis
// ---------------------------------------------------------------------------

// synthesizePRBody collects commit subjects between base..head and joins
// them as a bullet list.
func synthesizePRBody(ctx context.Context, repoDir, base, head string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "log", "--format=%s", fmt.Sprintf("%s..%s", base, head))
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git log for body synthesis: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	var subjects []string
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l != "" {
			subjects = append(subjects, l)
		}
	}
	if len(subjects) == 0 {
		return "", nil
	}

	var buf strings.Builder
	buf.WriteString("## Commits\n\n")
	for _, s := range subjects {
		buf.WriteString(fmt.Sprintf("- %s\n", s))
	}
	return buf.String(), nil
}

// ---------------------------------------------------------------------------
// Auto-push
// ---------------------------------------------------------------------------

// PushBranch executes "git push -u origin <head>".  Tests may override this
// variable to avoid network access.
//
// NOTE: intentionally exported only for testability — follow the same
// pattern as RunGhCommand / GetDefaultBranch.  Not safe for concurrent
// writes; override in init() or TestMain, not mid-flight.
var PushBranch = func(ctx context.Context, repoDir, head string) error {
	cmd := exec.CommandContext(ctx, "git", "push", "-u", "origin", head)
	cmd.Dir = repoDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("push branch %q to origin: %w (output: %s)", head, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// ensureBranchPushed pushes the head branch with upstream tracking if it
// doesn't already have an upstream.
func ensureBranchPushed(ctx context.Context, repoDir, head string) error {
	// Check if @{upstream} exists
	cmd := exec.CommandContext(ctx, "git", "rev-parse", "--abbrev-ref", fmt.Sprintf("%s@{upstream}", head))
	cmd.Dir = repoDir
	out, err := cmd.CombinedOutput()
	if err == nil && strings.TrimSpace(string(out)) != "HEAD" {
		// Upstream is set — no need to push.
		return nil
	}

	// Push with upstream tracking
	return PushBranch(ctx, repoDir, head)
}
