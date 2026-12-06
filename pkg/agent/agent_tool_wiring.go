package agent

import (
	"context"

	tools "github.com/sprout-foundry/sprout/pkg/agent_tools"
)

// wireAgentToolFuncs builds the per-agent tool dispatch set for this agent
// and installs the package-level function pointers in pkg/agent_tools that
// delegate agent-dependent tools (subagent spawn, clarification, PR
// creation, automate) back to an agent instance.
//
// The closures break a circular dependency: the tool handlers in
// pkg/agent_tools cannot import pkg/agent, so we capture the *Agent in a
// closure and carry it in the agent's ToolFuncSet. Handlers resolve the set
// through ToolEnv.ResolveToolFuncs, so in a daemon with multiple live agents
// each tool call dispatches to the agent whose env it runs under.
//
// The package-level pointers are still written for the legacy fallback path
// (callers that build ToolEnv directly). They point at the most recently
// constructed agent — bounded to one agent, acceptable.
//
// Called from initAgentFromResolvedProvider once per agent construction.
func wireAgentToolFuncs(agent *Agent, isProduction bool) {
	if agent == nil {
		return
	}

	set := buildAgentToolFuncs(agent)

	tools.ToolFuncMu.Lock()
	defer tools.ToolFuncMu.Unlock()

	// Host-only tools (PR creation, automate workflows) require live
	// infrastructure (git, filesystem, subprocess spawning) and are gated
	// by both isProduction and the build target. wireHostOnlyToolFuncs
	// populates set.RunAutomate/CreatePullRequest and their package vars —
	// real handlers on native builds (when isProduction), clear-error stubs
	// on WASM. See agent_tool_wiring_nonjs.go and agent_tool_wiring_js.go.
	wireHostOnlyToolFuncs(agent, isProduction, set)

	agent.toolFuncs = set

	tools.RunSubagentFunc = set.RunSubagent
	tools.RunParallelSubagentsFunc = set.RunParallelSubagents
	tools.RequestClarificationFunc = set.RequestClarification
	tools.RespondClarificationFunc = set.RespondClarification
	tools.ListChangesFunc = set.ListChanges
	tools.RecoverFileFunc = set.RecoverFile
	tools.RevertMyChangesFunc = set.RevertMyChanges
	tools.MCPRefreshFunc = set.MCPRefresh
	tools.GenerateCommitMessageFunc = set.GenerateCommitMessage
	tools.AttributeCommitMessageFunc = set.AttributeCommitMessage
}

// buildAgentToolFuncs returns the per-agent dispatch set for agent's
// agent-dependent tools. Subagents get their own set (without touching the
// package-level fallback): without it their tool calls fell back to the
// package vars, which point at the most recently constructed agent — so a
// subagent's writes went untracked and its list_changes / revert_my_changes /
// recover_file acted on another agent's change history.
func buildAgentToolFuncs(agent *Agent) *tools.ToolFuncSet {
	return &tools.ToolFuncSet{
		RunSubagent: func(ctx context.Context, args map[string]any) (string, error) {
			return handleRunSubagent(ctx, agent, args)
		},
		RunParallelSubagents: func(ctx context.Context, args map[string]any) (string, error) {
			return handleRunParallelSubagents(ctx, agent, args)
		},
		ReviewChanges: func(ctx context.Context, args map[string]any) (string, error) {
			return handleReviewChanges(ctx, agent, args)
		},
		CheckSubagent: func(ctx context.Context, args map[string]any) (string, error) {
			return handleCheckSubagent(ctx, agent, args)
		},
		StopSubagent: func(ctx context.Context, args map[string]any) (string, error) {
			return handleStopSubagent(ctx, agent, args)
		},
		RequestClarification: func(ctx context.Context, args map[string]any) (string, error) {
			return handleRequestClarification(ctx, agent, args)
		},
		RespondClarification: func(ctx context.Context, args map[string]any) (string, error) {
			return handleRespondClarification(ctx, agent, args)
		},
		ListChanges: func(ctx context.Context, args map[string]any) (string, error) {
			return handleListChanges(ctx, agent, args)
		},
		RecoverFile: func(ctx context.Context, args map[string]any) (string, error) {
			return handleRecoverFile(ctx, agent, args)
		},
		RevertMyChanges: func(ctx context.Context, args map[string]any) (string, error) {
			return handleRevertMyChanges(ctx, agent, args)
		},
		MCPRefresh: func(ctx context.Context, args map[string]any) (string, error) {
			return handleMCPRefresh(ctx, agent, args)
		},
		// GenerateCommitMessage reuses the sprout commit generator so the
		// commit tool's auto-message path and the CLI flow share one
		// prompt + LLM call (see tool_handlers_commit_message.go).
		GenerateCommitMessage: func(diff []byte, notes string) (string, error) {
			return handleGenerateCommitMessage(agent, diff, notes)
		},
		// AttributeCommitMessage appends the opt-in Assisted-by trailer
		// naming this agent's model (and the commit-message model when
		// the message was generated) to the commit tools' messages.
		AttributeCommitMessage: agent.attributeToolCommit,
		// ...and its transcript-aware form: when the tool call carries the
		// provider/model recorded in the transcript of the session that did
		// the work, that pair names the trailer instead.
		AttributeCommitMessageFromTranscript: agent.attributeFromTranscript,
		// ChangeTracker hooks: keep session file-mutation tracking working
		// now that write/edit execution lives in pkg/agent_tools. Without
		// these the Agent Changes panel and revert tooling see nothing.
		TrackFileWrite:      agent.TrackFileWrite,
		TrackFileWriteState: agent.TrackFileWriteState,
		TrackFileEdit:       agent.TrackFileEdit,
		TrackShellCommand: func(command string) error {
			return agent.TrackShellCommand(command)
		},
		PrepareShellCommand: agent.PrepareShellCommand,
		// The starter-manifest write guard: the live
		// write/edit handlers (pkg/agent_tools) invoke this closure so the
		// agent's per-agent guard is applied to the model's file mutations.
		GuardStarterManifestWrite: agent.refuseStarterManifestWrite,
		// Deploy verification gate: the deploy tool reads the
		// agent's latest verification result so a deploy is refused unless
		// verification passed. haveResult is false when the hook produced no
		// result for the current work (verification disabled, no code change,
		// or not yet run), which the tool treats as fail-closed when
		// verification is enabled.
		DeployVerification: agent.lastVerificationOutcome,
		// A tool's own model call (draw_mockup) goes through this agent's
		// client, and its events carry this agent's metadata.
		StreamModelText: func(ctx context.Context, role, system, user string, onChunk func(string)) (string, error) {
			return agent.streamModelText(ctx, role, system, user, onChunk)
		},
		PublishEvent: func(eventType string, data map[string]any) {
			agent.publishEvent(eventType, data)
		},
		// Scope milestone tracking for todo_write: the handler passes the
		// pre/post snapshots, this closure drives the agent's tracker and
		// progress_milestone events.
		ObserveScopeMilestones: func(prev, next []tools.TodoItem) {
			agent.observeScopeMilestones(prev, next)
		},
	}
}
