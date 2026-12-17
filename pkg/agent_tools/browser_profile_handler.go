//go:build !js

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/webcontent"
)

// browserProfileActions lists the actions the browser_profile tool accepts.
// The lifecycle verbs walk create → open → info → close.
var browserProfileActions = []string{"list", "create", "open", "info", "close"}

type browserProfileHandler struct{}

func (h *browserProfileHandler) Name() string { return "browser_profile" }

func (h *browserProfileHandler) Definition() ToolDefinition {
	return ToolDefinition{
		Name: "browser_profile",
		Description: "Manage named, persistent headed browser profiles. Profiles keep cookies, sign-in and page state on disk, so a human can sign in once and the agent can then drive the signed-in browser (create → open → ask the user to sign in → info to check the landing page → browse_url with profile=<name> → close). " +
			"Profiles are scoped: only the domains declared at creation are reachable, and the agent never types the password — sign-in is always human-driven. " +
			"Requires a machine with a display (headed Chromium); it cannot run on a headless SSH session. info does not navigate but launches the headed browser if it is not running. Activate the 'browse-profile' skill for the workflow.",
		Required: []string{"action"},
		Parameters: []ParameterDef{
			{
				Name:        "action",
				Type:        "string",
				Required:    true,
				Description: "Operation to run: list | create | open | info | close",
				Enum:        browserProfileActions,
			},
			{
				Name:        "name",
				Type:        "string",
				Description: "Profile name (required for every action except list). Letters, digits, '.', '_' and '-', starting with a letter or digit.",
			},
			{
				Name:        "scope",
				Type:        "string",
				Description: "Required for create. Comma-separated list of domains this profile may navigate to, e.g. \"github.com,docs.example.com\". Subdomains are allowed.",
			},
			{
				Name:        "url",
				Type:        "string",
				Description: "Optional for open. Absolute http(s) URL to navigate to after launch — must match the profile's scope.",
			},
		},
	}
}

func (h *browserProfileHandler) Validate(args map[string]any) error {
	action := strings.ToLower(strings.TrimSpace(extractStringOrEmpty(args, "action")))
	if action == "" {
		return agenterrors.NewInvalidInputError("parameter 'action' is required (list | create | open | info | close)", nil)
	}
	if !isBrowserProfileAction(action) {
		return agenterrors.NewInvalidInputError(fmt.Sprintf("unknown action %q (valid: %s)", action, strings.Join(browserProfileActions, ", ")), nil)
	}
	if action != "list" {
		name := strings.TrimSpace(extractStringOrEmpty(args, "name"))
		if name == "" {
			return agenterrors.NewInvalidInputError(fmt.Sprintf("parameter 'name' is required for action=%s", action), nil)
		}
		if err := webcontent.ValidateProfileName(name); err != nil {
			return agenterrors.NewInvalidInputError(err.Error(), err)
		}
	}
	if action == "create" {
		rawScope := strings.TrimSpace(extractStringOrEmpty(args, "scope"))
		if rawScope == "" {
			return agenterrors.NewInvalidInputError("parameter 'scope' is required for action=create (comma-separated domains, e.g. \"github.com,docs.example.com\")", nil)
		}
		if _, err := webcontent.SplitScopeInput(rawScope); err != nil {
			return agenterrors.NewInvalidInputError(err.Error(), err)
		}
	}
	return nil
}

func isBrowserProfileAction(action string) bool {
	for _, a := range browserProfileActions {
		if a == action {
			return true
		}
	}
	return false
}

func (h *browserProfileHandler) Execute(ctx context.Context, env ToolEnv, args map[string]any) (ToolResult, error) {
	if err := h.Validate(args); err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, err
	}
	action := strings.ToLower(strings.TrimSpace(extractStringOrEmpty(args, "action")))
	name := strings.TrimSpace(extractStringOrEmpty(args, "name"))

	mgr, err := webcontent.GetGlobalProfileManager()
	if err != nil {
		return ToolResult{Output: err.Error(), IsError: true}, agenterrors.NewPermanentError(err.Error(), err)
	}

	switch action {
	case "list":
		infos := mgr.List()
		out, perr := json.MarshalIndent(map[string]any{
			"profiles": infos,
			"message":  fmt.Sprintf("%d browser profile(s) on disk", len(infos)),
		}, "", "  ")
		if perr != nil {
			return ToolResult{Output: perr.Error(), IsError: true}, perr
		}
		return ToolResult{Output: string(out), StructuredOut: infos}, nil

	case "create":
		rawScope := strings.TrimSpace(extractStringOrEmpty(args, "scope"))
		scope, scopeErr := webcontent.SplitScopeInput(rawScope)
		if scopeErr != nil {
			return ToolResult{Output: scopeErr.Error(), IsError: true}, agenterrors.NewInvalidInputError(scopeErr.Error(), scopeErr)
		}
		info, err := mgr.Create(name, scope)
		if err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, classifyProfileError(err)
		}
		out, err := json.Marshal(map[string]any{
			"name":       info.Name,
			"scope":      info.Scope,
			"created_at": info.CreatedAt.Format(time.RFC3339),
			"message":    fmt.Sprintf("Profile %q created (scope: %s). Ask the user to sign in by calling open next — the agent never types the password.", info.Name, strings.Join(info.Scope, ", ")),
		})
		if err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, err
		}
		return ToolResult{Output: string(out), StructuredOut: info}, nil

	case "open":
		url := strings.TrimSpace(extractStringOrEmpty(args, "url"))
		res, err := mgr.Open(ctx, name, url)
		if err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, classifyProfileError(err)
		}
		out, err := json.Marshal(map[string]any{
			"name":    res.Name,
			"running": res.Running,
			"url":     res.FinalURL,
			"title":   res.Title,
			"message": fmt.Sprintf("Profile %q opened (headed browser running). Ask the user to sign in in the window. When they confirm, call browser_profile action=info to check the landing page before driving it. The agent never types the password.", res.Name),
		})
		if err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, err
		}
		return ToolResult{Output: string(out), StructuredOut: res}, nil

	case "info":
		res, err := mgr.Info(ctx, name)
		if err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, classifyProfileError(err)
		}
		out, err := json.Marshal(map[string]any{
			"name":    res.Name,
			"running": res.Running,
			"url":     res.FinalURL,
			"title":   res.Title,
			"message": fmt.Sprintf("Profile %q is on %q (%s). Confirm with the user that this is the expected landing page; if we are still on the sign-in page or an error page, do not drive yet.", res.Name, res.FinalURL, res.Title),
		})
		if err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, err
		}
		return ToolResult{Output: string(out), StructuredOut: res}, nil

	case "close":
		wasRunning := mgr.FindLiveInstance(name) != nil
		err := mgr.Close(name)
		if err != nil {
			return ToolResult{Output: err.Error(), IsError: true}, classifyProfileError(err)
		}
		message := fmt.Sprintf("Profile %q is not running; the profile directory (and its sign-in state) remains on disk.", name)
		if wasRunning {
			message = fmt.Sprintf("Profile %q closed. The profile directory (and its sign-in state) remains on disk; reopening it reuses the stored session.", name)
		}
		return ToolResult{
			Output:        message,
			StructuredOut: map[string]any{"name": name, "running": false},
		}, nil

	default:
		// Validate() already caught unknown actions; this is unreachable.
		return ToolResult{
			Output:  fmt.Sprintf("unknown action %q", action),
			IsError: true,
		}, agenterrors.NewInvalidInputError(fmt.Sprintf("unknown action %q", action), nil)
	}
}

// classifyProfileError maps a raw error from the manager onto the agent
// error taxonomy. Errors that are already typed are preserved; anything
// else is returned as-is (the executor keeps its transient classification).
func classifyProfileError(err error) error {
	if err == nil {
		return nil
	}
	if agenterrors.IsInvalidInput(err) {
		return agenterrors.NewInvalidInputError(err.Error(), err)
	}
	if agenterrors.IsPermanent(err) {
		return agenterrors.NewPermanentError(err.Error(), err)
	}
	return err
}

func (h *browserProfileHandler) Aliases() []string      { return nil }
func (h *browserProfileHandler) Timeout() time.Duration { return 0 }
func (h *browserProfileHandler) MaxResultSize() int     { return 0 }
func (h *browserProfileHandler) SafeForParallel() bool  { return false }
func (h *browserProfileHandler) Interactive() bool      { return false }
