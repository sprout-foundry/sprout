package tools

import (
	"context"
	"io"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/events"
)

// SkillLoader resolves skill IDs to their on-disk instructions.
type SkillLoader interface {
	// LoadSkill resolves a skill ID and returns its metadata and content.
	LoadSkill(skillID string) (*SkillInfo, error)
}

// ToolEnv provides the execution context for a tool without coupling to *Agent.
type ToolEnv struct {
	// EventBus for publishing events (tool_start, tool_end, etc.)
	EventBus *events.EventBus
	// ProjectFolder is the working directory root for path resolution
	ProjectFolder string
	// OutputWriter for writing tool output (stdout, logs, etc.)
	OutputWriter io.Writer
	// ApprovalManager for security approvals; nil if approvals are not supported
	ApprovalManager ApprovalManager
	// FileAccessClassifier provides Gate 1's path-tier verdict before
	// a file operation runs. Nil means no classifier is available.
	FileAccessClassifier FileAccessClassifier
	// FileAccessPrompter restores the interactive off-project-folder approval
	// flow for "prompt" verdicts. When set, handlers consult it before
	// failing with the raw off-project-folder error; when nil (no agent
	// context, or a surface that cannot prompt), handlers keep the
	// SP-127 M4 behavior of returning the raw filesystem error.
	FileAccessPrompter FileAccessPrompter // MaxTokensFunc returns the current token budget limit
	MaxTokensFunc      func() int
	// ConfigManager provides configuration access for tools that need it (e.g., API keys for web fetching)
	ConfigManager *configuration.Manager
	// AskUser routes ask_user prompts through the active interactive channel
	// (WebUI dialog when a browser is connected, terminal stdin otherwise).
	// Nil means the tool must fall back to the CLI prompt directly.
	AskUser AskUserService
	// TodoManager is the conversation-scoped todo list. When nil, tools
	// should fall back to the package-default scope via ManagerForChat("").
	TodoManager *TodoManager
	// IsInteractiveCLI reports whether the agent is running with a controlling
	// TTY (no WebUI client). Tools use this to decide whether to render
	// rich CLI output (boxes, colors) for the user.
	IsInteractiveCLI bool
	// PrimaryAcceptsImages reports whether the agent's primary model takes
	// inline image parts (SP-140). When true, vision tools attach raw
	// pixels in their tool result instead of routing the image through a
	// second vision model. Nil/absent means unknown — tools fall back to
	// their legacy (analyze/OCR) behavior.
	PrimaryAcceptsImages func() bool
	// PrimaryAcceptsVideo reports whether the agent's primary model takes
	// video input. Nil/absent means unknown — video reads fall back to
	// frame extraction.
	PrimaryAcceptsVideo func() bool
	// ProviderType names the provider the agent is running on, so vision
	// tools resolve a vision client inside that provider rather than
	// borrowing an unrelated one. Nil/absent means unknown.
	ProviderType func() api.ClientType
	// VisionProcessor, when set, lets vision-dependent tools analyze
	// images and UI screenshots without holding an *Agent reference.
	// Nil means the tool must report "vision unavailable".
	VisionProcessor *VisionProcessor
	// WebBrowser runs headless browser navigation (Playwright/rod wrapper).
	// Nil means the tool must report "browser unavailable".
	WebBrowser WebBrowser
	// Nil means skill loading is not available.
	SkillLoader SkillLoader
	// ActivateSkill runs the agent's skill-activation core: load the skill,
	// add its ID to the active-skill set, and fold its instructions into the
	// system prompt. When set, the activate_skill handler calls it instead
	// of only loading the body — so "activate_skill" always reaches the model
	// the way the legacy path did. Nil means the handler falls back to a
	// load-and-echo behavior.
	ActivateSkill func(skillID string) (string, error)
	// AllowedSkills limits which skills the skill tools may see and
	// activate: the active persona's `skills` list (SP-175). Nil means no
	// limit; a list containing "*" also means no limit. Entries are matched
	// case-insensitively against a skill's ID.
	AllowedSkills []string
	// SearchEngine performs Google Custom Search API queries.
	// Nil means web search is not available.
	SearchEngine SearchEngine
	// SubagentDepth is the nesting depth of subagents (0 = primary agent, 1 = first-level
	// subagent, 2 = second-level, etc.). Used by memory gate and other subagent-specific
	// tool behaviors. Default 0 means not in subagent context.
	SubagentDepth int
	// Gate1AutoApproved reports whether Gate 1 already auto-approved this
	// tool call (--unsafe mode or elevated risk profile). When true,
	// handlers skip their interactive approval prompt to avoid double-prompting.
	// Hard blocks are NEVER bypassed regardless of this flag.
	Gate1AutoApproved bool
	// Gate1Decided reports whether Gate 1 (the unified risk resolver, the
	// default) decided this call BEFORE the handler ran — an explicit user
	// approval (WebUI dialog or terminal prompt), an LLM risk-judge verdict,
	// or a non-interactive auto-approve (autonomous runs resolve Medium
	// commands from the risk profile instead of prompting). When true the
	// handler must NOT run its own approval prompt — re-prompting would
	// double-gate a call Gate 1 already decided (that double-gate was the
	// subagent hang: a subagent's Gate-2 prompt had no surface and blocked
	// until timeout). The handler keeps its own hard-block check as
	// defense-in-depth. When false (Gate 1 never ran, e.g. the legacy
	// non-unified resolver), the handler's own gate applies. SP-168.
	Gate1Decided bool
	// UnsafeShellMode reports whether the session opted into --unsafe-shell,
	// which bypasses CAUTION-tier shell_command prompts. Deliberately
	// separate from Gate1AutoApproved: --unsafe-shell is scoped to
	// shell_command and must not lift prompts for any other tool. The shell
	// handler consults it so its own gate honors the flag (the approval
	// broker already does, but a headless command never reaches it).
	UnsafeShellMode bool
	// RawArgsJSON is the raw JSON string of the tool arguments as sent by the
	// LLM. When set, handlers can parse this to recover the original key
	// insertion order of nested maps (e.g., the "data" field in
	// write_structured_file) before Go's map iteration randomizes it.
	RawArgsJSON string
	// RepoMapDefaultDepth overrides the repo_map tool's default depth when
	// the caller doesn't specify one. Zero means use the tool's built-in
	// default (3 = full symbols). Low-Context Mode sets this to 1.
	RepoMapDefaultDepth int
	Notifier            BackgroundNotifier
	// LifetimeCtx is a process-scoped context that outlives any single
	// turn. Background goroutines must use this instead of the per-turn
	// ctx so they survive turn boundaries. Cancelled when the agent shuts down.
	LifetimeCtx context.Context
	// ChatID scopes shell sessions (hidden foreground PTY and background
	// PTYs) to the conversation that created them. Empty means the caller
	// has no chat identity (CLI mode, tests) and the shell layer falls
	// back to its legacy "default" bucket.
	ChatID string
	// ToolFuncs carries the agent-dependent tool dispatch closures for the
	// specific agent this env belongs to. When nil, ResolveToolFuncs falls
	// back to the package-level vars (the legacy single-agent path).
	ToolFuncs *ToolFuncSet
	// Agent is the *pkg/agent.Agent instance. Only set for tools that
	// explicitly need agent access (e.g., run_subagent). Nil for all others.
	Agent interface{} `json:"-"`
	// ReadCallGuard tracks identical read_file calls within the current
	// turn so a repeated call can be answered with a short note instead of
	// the same content again. Nil means no guard is available (standalone
	// tools, tests) and every call returns content.
	ReadCallGuard ReadCallGuard `json:"-"`
}
