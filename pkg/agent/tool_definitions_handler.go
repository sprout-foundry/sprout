package agent

import (
	"context"
	"os"

	core "github.com/sprout-foundry/seed/core"
	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	tools "github.com/sprout-foundry/sprout/pkg/agent_tools"
	"github.com/sprout-foundry/sprout/pkg/configuration"
)

// convertHandlerToSeedToolConfig converts a ToolHandler into a seed
// core.ToolConfig, dispatching through the new interface-based handler
// path (h.Execute) rather than the legacy func-style handler closures.
//
// The seed handler closure:
//   - Creates a tools.ToolEnv from the agent
//   - Calls h.Execute(ctx, env, args)
//   - Converts tools.ToolResult back to (string, error) for the seed handler signature
//   - Applies the standard post-processing pipeline:
//     logToolExecution → h.Execute → handleToolError → postProcessResult
//     plus security block clearing on success
func convertHandlerToSeedToolConfig(h tools.ToolHandler, agent *Agent) core.ToolConfig {
	name := h.Name()
	def := h.Definition()

	// Map parameters
	requiredSet := make(map[string]struct{}, len(def.Required))
	for _, rn := range def.Required {
		requiredSet[rn] = struct{}{}
	}
	seedParams := make([]core.ParameterConfig, len(def.Parameters))
	for i, pd := range def.Parameters {
		req := pd.Required
		if !req {
			_, req = requiredSet[pd.Name]
		}
		seedParams[i] = core.ParameterConfig{
			Name:        pd.Name,
			Type:        pd.Type,
			Required:    req,
			Description: pd.Description,
		}
	}

	seed := core.ToolConfig{
		Name:            name,
		Description:     def.Description,
		Parameters:      seedParams,
		Aliases:         h.Aliases(),
		Timeout:         h.Timeout(),
		MaxResultSize:   h.MaxResultSize(),
		SafeForParallel: h.SafeForParallel(),
	}

	// Build the handler closure that dispatches through the new interface.
	handler := h // closure capture
	seed.Handler = func(ctx context.Context, args map[string]interface{}) (string, error) {
		logToolExecution(agent, name)

		// Inject project folder, effective cwd, and session folders into context so
		// filesystem path resolution (SafeResolvePathWithBypass) resolves relative
		// paths against the agent's project folder, effective cwd, and session-
		// allowlisted folders instead of the process-global cwd.
		if agent != nil {
			projectFolder := agent.GetProjectFolder()
			effectiveCwd := agent.effectiveCwd()
			sessionFolders := agent.SnapshotSessionAllowedFolders()
			ctx = withToolExecutionMetadata(ctx, "", name, projectFolder, effectiveCwd, sessionFolders, agent.GetAuditLogger())
			// Wire TerminalManager (WebUI) or BackgroundProcessManager (CLI)
			// into the context so shell_command handlers can run background
			// commands. Mirrors pkg/agent/shell.go's executeShellCommandBackground.
			injectShellManagersIntoContext(agent, &ctx)
		}

		// Build ToolEnv from agent context.
		env := buildToolEnvFromAgent(agent)

		handlerArgs := make(map[string]any, len(args))
		for k, v := range args {
			handlerArgs[k] = v
		}

		// Execute via the new interface-based handler.
		res, err := handler.Execute(ctx, env, handlerArgs)
		if err != nil {
			if agent != nil {
				agent.emitToolAudit(ctx, name, args, "error")
			}
			return handleToolError(agent, err, name)
		}

		// Handle tool-level error states (IsError flag).
		if res.IsError {
			errMsg := res.Output
			if errMsg == "" {
				errMsg = "tool returned error state"
			}
			if agent != nil {
				agent.emitToolAudit(ctx, name, args, "error")
			}
			return handleToolError(agent, toolsErr(errMsg), name)
		}

		// Success — clear the security block counter for this tool+args
		// so the circuit breaker only tracks *consecutive* failures.
		if agent != nil {
			agent.clearSecurityBlock(name, args)
			agent.emitToolAudit(ctx, name, args, "ok")
		}

		return postProcessResult(ctx, agent, name, args, res.Output), nil
	}

	// Handle image-capable tools (like read_file for PDFs).
	seed.HandlerWithImages = func(ctx context.Context, args map[string]interface{}) ([]core.ImageData, string, error) {
		logToolExecution(agent, name)

		// Inject project folder, effective cwd, and session folders into context.
		if agent != nil {
			projectFolder := agent.GetProjectFolder()
			effectiveCwd := agent.effectiveCwd()
			sessionFolders := agent.SnapshotSessionAllowedFolders()
			ctx = withToolExecutionMetadata(ctx, "", name, projectFolder, effectiveCwd, sessionFolders, agent.GetAuditLogger())
			injectShellManagersIntoContext(agent, &ctx)
		}

		env := buildToolEnvFromAgent(agent)

		handlerArgs := make(map[string]any, len(args))
		for k, v := range args {
			handlerArgs[k] = v
		}

		res, err := handler.Execute(ctx, env, handlerArgs)
		if err != nil {
			if agent != nil {
				agent.emitToolAudit(ctx, name, args, "error")
			}
			msg, wrappedErr := handleToolError(agent, err, name)
			return nil, msg, wrappedErr
		}

		if res.IsError {
			errMsg := res.Output
			if errMsg == "" {
				errMsg = "tool returned error state"
			}
			if agent != nil {
				agent.emitToolAudit(ctx, name, args, "error")
			}
			msg, wrappedErr := handleToolError(agent, toolsErr(errMsg), name)
			return nil, msg, wrappedErr
		}

		if agent != nil {
			agent.clearSecurityBlock(name, args)
			agent.emitToolAudit(ctx, name, args, "ok")
		}

		// Convert tools.ImageData to core.ImageData.
		var images []core.ImageData
		if len(res.Images) > 0 {
			images = make([]core.ImageData, len(res.Images))
			for i, img := range res.Images {
				images[i] = core.ImageData{
					URL:    img.URI,
					Base64: img.Base64,
					Type:   img.MIMEType,
				}
			}
		}

		return images, postProcessResult(ctx, agent, name, args, res.Output), nil
	}

	return seed
}

// buildToolEnvFromAgent constructs a tools.ToolEnv from an *Agent instance.
// Mirrors the ToolEnv construction in tool_security.go:ExecuteTool so that
// handler-dispatched tools get the same execution context regardless of
// whether they run via the legacy seed path or the new handler path.
func buildToolEnvFromAgent(agent *Agent) tools.ToolEnv {
	var env tools.ToolEnv
	if agent == nil {
		env.OutputWriter = os.Stdout
		env.MaxTokensFunc = func() int { return 0 }
		return env
	}

	env.EventBus = agent.GetEventBus()
	env.ProjectFolder = agent.effectiveCwd()
	// Gate on verbose mode — mirrors the gate in tool_security.go:ExecuteTool.
	// In default/compact mode, raw tool output is suppressed so the user
	// doesn't see read_file contents or full shell stdout dumped to terminal.
	if cfg := agent.GetConfig(); cfg != nil && cfg.OutputVerbosity == configuration.OutputVerbosityVerbose {
		env.OutputWriter = agent.OutputRouter()
	}
	env.Agent = agent
	env.MaxTokensFunc = func() int { return agent.GetMaxContextTokens() }
	env.ConfigManager = agent.GetConfigManager()
	env.AskUser = newAgentAskUserService(agent)
	env.TodoManager = agent.GetTodoManager()
	env.IsInteractiveCLI = !agent.HasActiveWebUIClients() && !isNonInteractive()
	env.ApprovalManager = newToolsApprovalAdapter(agent)
	env.VisionProcessor = agent.GetVisionProcessor()
	env.WebBrowser = tools.NewBrowserAdapter()
	env.PrimaryAcceptsImages = func() bool {
		c := agent.getClient()
		return c != nil && api.ResolveVisionCapability(c).AcceptsImages
	}
	env.PrimaryAcceptsVideo = func() bool {
		c := agent.getClient()
		return c != nil && api.SupportsVideo(c)
	}
	env.ProviderType = func() api.ClientType { return agent.getClientType() }
	wireSkills(&env, agent)
	env.AllowedSkills = agent.activePersonaSkills()
	env.SearchEngine = newSearchEngineAdapter(agent)
	env.RepoMapDefaultDepth = agent.contextProfile.RepoMapDefaultDepth
	env.RawArgsJSON = "" // seed registry doesn't have raw JSON args
	env.Notifier = agent
	env.LifetimeCtx = agent.LifetimeCtx()
	// Scope shell sessions to this agent's chat (WebUI daemon mode).
	env.ChatID = agent.GetChatID()
	env.SubagentDepth = agent.subagentDepth
	// Carry this agent's per-agent tool dispatch set so agent-dependent
	// tools (run_subagent, run_automate, ...) route to THIS agent even when
	// other agents exist in the process.
	env.ToolFuncs = agent.toolFuncs
	// Wire Gate 1's path-tier classifier into ToolEnv so handlers can
	// consult it up-front (same wiring as ExecuteTool's env construction).
	env.FileAccessClassifier = agent
	// Interactive off-project-folder approval: handlers consult this for
	// "prompt" verdicts (WebUI dialog via handleFileSecurityError when a
	// browser client is connected, CLI prompt otherwise).
	env.FileAccessPrompter = agent
	// Per-turn identical-call guard so a repeated read_file returns a
	// short note instead of the same content again.
	env.ReadCallGuard = agent
	// Propagate Gate 1's auto-approve decision so handler-level gates
	// (Gate 2) skip their interactive prompt, matching Gate 1. Covers
	// both --unsafe mode and elevated risk profiles; hard blocks are
	// still enforced by the handlers' own IsHardBlock early-returns.
	env.Gate1AutoApproved = agent.GetUnsafeMode() || agent.IsSessionElevated()
	// Propagate Gate 1's per-call decision (SP-168): when the unified risk
	// resolver ran its gate for this call and approved it — explicitly, via
	// the LLM judge, or by a non-interactive auto-approve — handler-level
	// gates (Gate 2) must not re-prompt. unifiedSecurityGate (the seed
	// pre-exec hook, or ExecuteTool in the legacy path) sets the flag before
	// the handler runs; env is built after that gate, so the read is fresh.
	// The flag is a unified-gate concept: when the legacy dual-gate resolver
	// is active, Gate 2 keeps its own prompts, so propagate nothing.
	if cfg := agent.GetConfig(); cfg != nil && cfg.UnifiedRiskResolver {
		env.Gate1Decided = agent.Gate1DecidedLastCall()
	}
	// Propagate --unsafe-shell so the shell handler's own gate honors it
	// (scoped to shell_command; never widens Gate1AutoApproved).
	env.UnsafeShellMode = agent.GetUnsafeShellMode()
	// Off-project-folder file access is handled entirely through
	// PrecheckFileAccess which consults Gate 1's path-tier classifier.
	// Handlers consult it up-front and return typed errors for Deny,
	// bypass for Allow, or fall through for Prompt.
	return env
}

// toolsErr wraps a plain error string as a simple error for handleToolError.
func toolsErr(msg string) error {
	return &handlerToolError{msg: msg}
}

// handlerToolError is a simple error type for tool-level error states.
type handlerToolError struct {
	msg string
}

func (e *handlerToolError) Error() string { return e.msg }

// injectShellManagersIntoContext wires the agent's TerminalManager (WebUI)
// or BackgroundProcessManager (CLI) into the context, mirroring the logic
// in pkg/agent/shell.go. Without this, the handler-based dispatch path
// (convertHandlerToSeedToolConfig) cannot run shell_command with
// background=true / check_background / stop_background because
// ExecuteShellCommandBackground checks the context for these managers and
// the handler path never injects them.
func injectShellManagersIntoContext(agent *Agent, ctx *context.Context) {
	if agent == nil {
		return
	}
	if tm := agent.GetTerminalManager(); tm != nil {
		*ctx = tools.WithTerminalManager(*ctx, tm)
		return
	}
	// CLI mode: lazily create and wire BackgroundProcessManager.
	bpm := agent.GetBackgroundProcessManager()
	if bpm == nil {
		bpm = tools.NewBackgroundProcessManager()
		agent.SetBackgroundProcessManager(bpm)
	}
	*ctx = tools.WithBackgroundProcessManager(*ctx, bpm)
}
