package configuration

import (
	"fmt"
	"sync"
	"time"

	"github.com/sprout-foundry/sprout/pkg/mcp"
	"github.com/sprout-foundry/sprout/pkg/providercatalog"
)

// personaDefaultsWarningOnce guards the warning output when embedded persona
// definitions fail to load during defaultSubagentTypes initialization.
var personaDefaultsWarningOnce sync.Once

const (
	ConfigVersion  = "2.1"
	ConfigDirName  = ".sprout"
	ConfigFileName = "config.json"

	// ProjectFolderConfigFileName is the per-project-folder config file. Deliberately
	// different from ConfigFileName to avoid a collision when the project folder
	// root is $HOME (both layers would otherwise share the same directory).
	ProjectFolderConfigFileName = "project.json"
	// LegacyProjectFolderConfigFileName is its earlier name: still read, and
	// still written where it is the file present.
	LegacyProjectFolderConfigFileName = "workspace.json"

	// ConfigLocalFileName is the user-scope machine-local override file.
	// Same schema as ConfigFileName, higher precedence, never committed.
	// Lives in the config dir alongside config.json.
	ConfigLocalFileName = "config.local.json"

	// ProjectFolderLocalFileName is the project-folder-scope personal override file.
	// Same schema as ProjectFolderConfigFileName, higher precedence within the
	// project folder layer, gitignored.
	ProjectFolderLocalFileName = "project.local.json"
	// LegacyProjectFolderLocalFileName is its earlier name, still read.
	LegacyProjectFolderLocalFileName = "workspace.local.json"

	APIKeysFileName = "api_keys.json"

	OutputVerbosityCompact = "compact"
	OutputVerbosityDefault = "default"
	OutputVerbosityVerbose = "verbose"

	// CommitAttributionOff writes no AI-assistance marker; it is the
	// explicit opt-out. The default is CommitAttributionTrailer.
	CommitAttributionOff = "off"
	// CommitAttributionTrailer appends an Assisted-by git trailer.
	CommitAttributionTrailer = "trailer"
)

// Config represents the unified application configuration
type Config struct {
	Version string `json:"version"`

	// Provider and Model Configuration
	LastUsedProvider string            `json:"last_used_provider"`
	ProviderModels   map[string]string `json:"provider_models"`
	ProviderPriority []string          `json:"provider_priority"`

	// Roles is the role-model section: named roles
	// (planner, coder, summarizer, reviewer, commit) map to a provider
	// and model; unset roles fall back to the conversation's
	// provider/model (ResolveRole). The existing per-setting model
	// fields (subagent_model, commit_model, review/completion models)
	// are read as aliases for their roles: each getter
	// consults the roles section, and ResolveRole consults the legacy
	// fields. The internal call sites are being rewired to
	// ResolveRole.
	Roles map[string]RoleConfig `json:"roles,omitempty"`

	// Language Server Override Configuration
	LanguageServers []LanguageServerOverride `json:"language_servers,omitempty"`

	// MCP Configuration
	MCP mcp.MCPConfig `json:"mcp"`

	// Preferences
	Preferences map[string]interface{} `json:"preferences,omitempty"`

	// CoordinatorAutoActivate opts IN to automatic activation of the
	// coordinator persona when sprout starts in the user's $HOME directory.
	// Default false — coordinator is opt-in via '/persona coordinator'.
	// (Historical note: 'disable_coordinator_auto_activate: true' had the
	// same effect and is still honored as a no-op for config compatibility.)
	CoordinatorAutoActivate bool `json:"coordinator_auto_activate,omitempty"`

	// DisableCoordinatorAutoActivate is the legacy opt-out flag, kept as a
	// no-op for config compatibility. Coordinator activation is now opt-in
	// via CoordinatorAutoActivate.
	DisableCoordinatorAutoActivate bool `json:"disable_coordinator_auto_activate,omitempty"`

	// AllowGitHistoryRewrite allows history-rewriting git commands
	// (reset --hard, rebase, branch -D, tag -d) via shell_command
	// without the git tool's approval flow. Default: false (gated).
	AllowGitHistoryRewrite bool `json:"allow_git_history_rewrite,omitempty"`

	// UnifiedRiskResolver enables the unified risk resolver. When true,
	// gating uses a single ResolveToolRisk assessment instead of the
	// legacy dual-gate path. Default: true.
	UnifiedRiskResolver bool `json:"unified_risk_resolver,omitempty"`

	// AutoRiskJudge enables the auto LLM risk-judge mode (SP-168). The LLM
	// security analysis that already runs for Medium/High shell commands
	// (cached, 2-second budget) doubles as the approver: an "approve"
	// recommendation runs the command without a human prompt, "reject"
	// fails the call fast with the LLM's reasoning so the agent takes a
	// different path, and "review" keeps the human prompt when a surface is
	// answerable (or fails fast in autonomous runs, which must not block or
	// auto-approve an uncertain command). When false — or when the analysis
	// is unavailable (no LLM client, timeout, hard block) — behavior falls
	// back to the mode defaults: interactive surfaces prompt, non-interactive
	// runs auto-approve Medium from the risk profile. Default: true.
	AutoRiskJudge bool `json:"auto_risk_judge,omitempty"`

	// DaemonMultiSession enables concurrent browser windows in daemon mode.
	// Each connection gets its own chat session and agent. Default: true.
	DaemonMultiSession bool `json:"daemon_multi_session,omitempty"`

	// ResourceDirectory stores captured web/vision resources relative to the current working directory.
	// This can be overridden at runtime with --resource-directory.
	ResourceDirectory string `json:"resource_directory,omitempty"`

	// ReasoningEffort sets a global default reasoning effort for chat requests.
	// Valid values: "low", "medium", "high". Empty means automatic selection.
	ReasoningEffort string `json:"reasoning_effort,omitempty"`

	// DisableThinking disables thinking/reasoning mode for thinking-capable models.
	DisableThinking bool `json:"disable_thinking,omitempty"`

	// DisableUpdateCheck opts out of the passive "new release available"
	// check (GitHub releases lookup at most once per day, notice at most
	// once per day). Default: false. SPROUT_NO_UPDATE_CHECK=1 and CI
	// environments also opt out.
	DisableUpdateCheck bool `json:"disable_update_check,omitempty"`

	// SystemPromptText overrides the main agent system prompt inline.
	// Empty means use the embedded default prompt.
	SystemPromptText string `json:"system_prompt_text,omitempty"`

	// SystemPromptCore replaces only the embedded core instructions: the
	// project's AGENTS.md, memories and working directory are still added.
	// SystemPromptText, when set, wins and replaces everything.
	SystemPromptCore string `json:"system_prompt_core,omitempty"`

	// AskUserEndsRun makes a question from the agent in a non-interactive
	// run end that run, with the question as its result, so the host can
	// ask the person and continue the work with their answer.
	AskUserEndsRun bool `json:"ask_user_ends_run,omitempty"`

	// RefreshSystemPromptOnModelChange re-derives the agent's system prompt
	// on every provider/model swap. Defaults to false.
	RefreshSystemPromptOnModelChange bool `yaml:"refresh_system_prompt_on_model_change,omitempty" json:"refresh_system_prompt_on_model_change,omitempty"`

	// SkipPrompt - for non-interactive mode
	SkipPrompt bool `json:"skip_prompt,omitempty"`

	// RiskProfile selects a named preset for the shell-command risk cascade:
	// readonly / cautious / default / permissive / unrestricted.
	RiskProfile string `json:"risk_profile,omitempty"`

	// ContextMode selects a named context-engine preset: "" (full default) | "full" | "low_context".
	ContextMode ContextMode `json:"context_mode,omitempty"`
	// MemoryPrompt: how memories enter the system prompt: "" or "index" (names; bodies via manage_memory), "full" (bodies), "off".
	MemoryPrompt         string `json:"memory_prompt,omitempty"`
	MemoryPromptMaxBytes int    `json:"memory_prompt_max_bytes,omitempty"` // 0: the 50 KB default

	// RiskProfiles allows the user to override the baked-in rules for any named profile.
	RiskProfiles map[string]AutoApproveRules `json:"risk_profiles,omitempty"`

	// ApprovedShellCommands is the user's persistent allowlist of literal
	// shell command strings that auto-approve through the high-risk cascade.
	ApprovedShellCommands []string `json:"approved_shell_commands,omitempty"`

	// ApprovedShellCommandPatterns is the user's persistent allowlist of glob
	// patterns for shell commands that auto-approve through the high-risk cascade.
	ApprovedShellCommandPatterns []string `json:"approved_shell_command_patterns,omitempty"`

	// ApprovedMCPTools is the user's persistent allowlist of MCP tools that
	// run without an approval prompt (SP-170). Entries are either `<server>`
	// (every tool on that server) or `<server>__<tool>` (one tool). The double
	// underscore is the separator because server names may contain single
	// underscores; matching is on whole segments, so `acme` never matches
	// `acmecorp`. Case-sensitive and exact — no globs in v1.
	ApprovedMCPTools []string `json:"approved_mcp_tools,omitempty"`

	// CommandPolicies is the unified command policy layer with three actions:
	// allow (auto-approve), ask (force prompt), deny (hard block).
	CommandPolicies *CommandPolicies `json:"command_policies,omitempty"`

	// API Timeout Configuration (in seconds)
	APITimeouts *APITimeoutConfig `json:"api_timeouts,omitempty"`

	// Custom Providers Configuration
	CustomProviders map[string]CustomProviderConfig `json:"custom_providers,omitempty"`

	// Command History Configuration
	CommandHistoryByPath map[string][]string `json:"command_history_by_path,omitempty"`
	HistoryIndexByPath   map[string]int      `json:"history_index_by_path,omitempty"`

	// TrustedContentRoots records, per absolute project folder, which paths the
	// user classified as third-party content. Keyed by project folder, then by
	// path relative to it ("." for the root itself). true = third-party.
	TrustedContentRoots map[string]map[string]bool `json:"trusted_content_roots,omitempty"`

	// Change History Configuration
	HistoryScope string `json:"history_scope,omitempty"` // "project" or "global"

	// Subagent Configuration
	SubagentProvider string `json:"subagent_provider,omitempty"` // Provider for subagents (defaults to LastUsedProvider)
	SubagentModel    string `json:"subagent_model,omitempty"`    // Model for subagents (defaults to provider's default model)
	// SubagentTypes is hydrated from the embedded catalog at config load time.
	// It is NOT persisted (json:"-"): personas are catalog-fixed and user
	// customization is intentionally not supported. Use DisabledPersonas to
	// hide specific personas from /persona list and from subagent spawning.
	SubagentTypes map[string]SubagentType `json:"-"`
	// explicitKeys records the dotted JSON paths this layer actually contained
	// on disk, letting MergeConfig tell "set to false" from "not set". It is
	// layer provenance rather than configuration, so it is unexported and never
	// serialized. See config_explicit_keys.go.
	explicitKeys map[string]bool
	// DisabledPersonas holds canonical persona IDs the user has hidden via
	// `/persona <id> disable`. The catalog entries themselves are never
	// mutated; resolution checks this list and treats disabled IDs as absent.
	DisabledPersonas []string `json:"disabled_personas,omitempty"`
	// AcceptedPersonas records, per absolute project folder, the content hash
	// of each project-scope persona file the person accepted (SP-175). A
	// project persona is unusable until its current file hash matches its
	// accepted hash; editing the file withdraws the acceptance.
	AcceptedPersonas map[string]map[string]string `json:"accepted_personas,omitempty"`
	// PersonaIssues reports custom personas that did not load, or loaded but
	// are shadowed by a higher-precedence scope. Derived from disk at load
	// time, never persisted.
	PersonaIssues PersonaIssues `json:"-"`
	// DefaultSubagentPersona is the persona ID used when run_subagent is called
	// without a persona argument. Defaults to "general" if unset. Setting this
	// lets users redirect default spawns without editing the catalog.
	DefaultSubagentPersona  string `json:"default_subagent_persona,omitempty"`
	SubagentMaxParallel     int    `json:"subagent_max_parallel,omitempty"`     // Maximum number of parallel subagents (default: 2)
	SubagentParallelEnabled *bool  `json:"subagent_parallel_enabled,omitempty"` // Enable/disable parallel subagent execution (default: true)
	SubagentMaxDepth        int    `json:"subagent_max_depth,omitempty"`        // Maximum subagent nesting depth (default: 2)

	// Commit Configuration
	CommitProvider string `json:"commit_provider,omitempty"` // Provider for commit message generation (defaults to LastUsedProvider)
	CommitModel    string `json:"commit_model,omitempty"`    // Model for commit message generation (defaults to provider's default model)
	// CommitAttribution controls whether commits sprout creates record the
	// AI assistance: "trailer" (the default, also when empty) appends
	// "Assisted-by: sprout/<version> (<provider>/<model>)"; "off" opts out.
	// Sprout never writes a Co-Authored-By line for a tool.
	CommitAttribution string `json:"commit_attribution,omitempty"`
	// CommitTrailers is the default list of git trailers ("Key: Value"
	// lines) appended to commits sprout creates — the `commit.trailers`
	// setting (docs: commit.trailers), e.g.
	// ["Assisted-by: sprout (<provider>/<model>)"]. Written
	// with git interpret-trailers semantics: a blank line before a new
	// trailer block, identical trailers never duplicated. The repository's
	// AGENTS.md "Commit Trailers" section contributes defaults too
	// (git.DefaultCommitTrailers merges both sources).
	CommitTrailers []string `json:"commit_trailers,omitempty"`

	// Review Configuration
	ReviewProvider string `json:"review_provider,omitempty"` // Provider for review commands (defaults to LastUsedProvider)
	ReviewModel    string `json:"review_model,omitempty"`    // Model for review commands (defaults to provider's default model)

	// Completion Configuration
	CompletionProvider string `json:"completion_provider,omitempty"` // Provider for code completions (defaults to LastUsedProvider)
	CompletionModel    string `json:"completion_model,omitempty"`    // Model for code completions (defaults to provider's default model)

	// ComputerUse gates the computer_user persona's desktop-control tools. Off by default.
	ComputerUse *ComputerUseConfig `json:"computer_use,omitempty"`

	// Vision controls vision-pipeline runtime: parallel workers, concurrency cap, and batching.
	Vision *VisionConfig `json:"vision,omitempty"`

	// ChangeTracking gates the ChangeTracker shell-mutation snapshot walk.
	ChangeTracking *ChangeTrackingConfig `json:"change_tracking,omitempty"`

	// Skills Configuration
	Skills map[string]Skill `json:"skills,omitempty"` // Agent Skills that can be loaded into context

	// Zsh Command Execution
	EnableZshCommandDetection   bool `json:"enable_zsh_command_detection"`   // Enable zsh-aware command detection (default: true)
	AutoExecuteDetectedCommands bool `json:"auto_execute_detected_commands"` // Auto-execute detected commands without prompting (default: true)

	// Security Policy Configuration
	SecurityPolicy *SecurityPolicy `json:"security_policy,omitempty"`

	// Shell is the user-configurable shell permission policy.
	Shell ShellConfig `json:"shell,omitempty"`

	// MaxContextTokens caps the effective context window. Nil or 0 means no cap.
	MaxContextTokens *int `json:"max_context_tokens,omitempty"`

	// CompactionCeilingTokens is an absolute ceiling on the live conversation
	// (rel.2): when the effective context window exceeds this value, compaction
	// is triggered at this absolute size (converted to a fraction of the
	// window) rather than at the window-share fraction, whichever is lower.
	// This keeps a 1M-token model from running to hundreds of thousands of
	// tokens before anything is compacted. 0 (the default) means the built-in
	// 300K ceiling applies.
	CompactionCeilingTokens int `json:"compaction_ceiling_tokens,omitempty"`

	// CompactionContinuationShare is where a summary compaction settles, as a
	// share of its trigger (at most 0.6): above zero, more of the recent work
	// stays verbatim and the summary may be longer; 0 (the default) settles
	// at the built-in small target.
	CompactionContinuationShare float64 `json:"compaction_continuation_share,omitempty"`

	// Notifications controls how the agent notifies the user when long-running turns complete.
	Notifications *NotificationsConfig `json:"notifications,omitempty"`

	// EditApproval controls the per-hunk diff approval gate for agent file writes.
	EditApproval *EditApprovalConfig `json:"edit_approval,omitempty"`

	// Verification controls the turn-end verification run ("verified done"):
	// the turn-end gate that runs the plan's acceptance checks and
	// the repair loop. Off by default in the CLI; any config layer —
	// global, project (project folder), or an embedding environment writing the
	// same layers — enables it through the same "verification" section.
	// Nil means off with the default repair-attempt limit.
	Verification *VerificationConfig `json:"verification,omitempty"`

	// Quality controls the quality-after-edits step: the turn-end gate that
	// runs the project's formatter and linter after a turn that changed
	// application code and repairs the findings in the same turn. Off by
	// default in the CLI; any config layer — global, project (project folder),
	// or an embedding environment writing the same layers — enables it
	// through the same "quality" section. Nil means off.
	Quality *QualityConfig `json:"quality,omitempty"`

	// RepetitionGuard controls the streamed degenerate-repetition guard:
	// while a reply streams, the guard watches the assistant text for a
	// repetition loop and cuts the stream, retrying once with a nudge. On by
	// default with sane thresholds; a layer disables it with
	// `{"repetition_guard": {"enabled": false}}` or tunes the thresholds.
	// Nil means the defaults (enabled).
	RepetitionGuard *RepetitionGuardConfig `json:"repetition_guard,omitempty"`

	// OutputVerbosity controls how much inter-tool-call narration and
	// streaming detail the UI shows. Valid values: "compact" (hide
	// interim model messages, show only tool results and final text),
	// "default" (show tool calls with results, show streaming final
	// text), "verbose" (show everything including interim narration).
	// Empty defaults to "default".
	OutputVerbosity string `json:"output_verbosity,omitempty"`

	// ShowToolInvocations controls whether the UI expands per-tool
	// invocation details in the conversation output. When false, tool
	// calls are collapsed/hidden. Defaults to true.
	ShowToolInvocations bool `json:"show_tool_invocations,omitempty"`

	// MouseClickToPosition lets a click in the CLI's input place the caret.
	// It needs the terminal's click reporting, which also captures the
	// scroll wheel, so it is off by default: on, the plain wheel no longer
	// scrolls the terminal's own history while sprout runs.
	MouseClickToPosition bool `json:"mouse_click_to_position,omitempty"`

	// Language is the user's preferred conversation language, used by the
	// outbound language guard as a fallback when the user's
	// recent messages are too short or too mixed to resolve a majority
	// language. It is an ISO 639-1 code (or the 639-3 code for the few
	// languages without a 639-1 code), case-insensitive. Empty means no
	// configured fallback — the guard then treats the user's language as
	// undetermined and never guesses. Reading it as a langguard.Language is
	// langguard.ParseLanguage(cfg.Language).
	Language string `json:"language,omitempty"`

	// DisableLanguageGuard turns off the outbound language guard,
	// which is on by default everywhere, including the CLI. Any
	// config layer (global, project folder, session) may set this to true; the
	// layer merge tracks the key's presence, so an explicit false in a
	// narrower layer re-enables the guard even over a broader layer's
	// disable. Default: false (guard enabled). See LanguageGuardEnabled.
	DisableLanguageGuard bool `json:"disable_language_guard,omitempty"`

	// Wakeup controls auto-resume behavior for background task completions.
	Wakeup WakeupConfig `json:"wakeup,omitempty"`

	// Audit configures the per-call audit trail: where the local JSONL
	// audit log lives and, when a host runs the agent for its users, the
	// HTTP endpoint that receives batched audit events. See
	// docs/integration/host-contract.md for the event shape and the
	// endpoint contract.
	Audit *AuditConfig `json:"audit,omitempty"`

	// Training controls opt-in session recording for training data collection. OFF by default.
	Training TrainingConfig `json:"training,omitempty"`

	// Other flags
	FromAgent bool `json:"-"` // Internal flag, not persisted

	// Conflict-detection metadata. Populated by Load(), compared in Save(). NOT serialized.
	loadedModTime time.Time
	loadedSize    int64
}

// WakeupConfig controls auto-resume behavior for background task completions.
type WakeupConfig struct {
	Enabled              bool `json:"enabled"`                 // Master switch; default true
	MaxTokensPerSession  int  `json:"max_tokens_per_session"`  // Cap on auto-resume token spend between user messages; default 500000
	MaxResumesPerSession int  `json:"max_resumes_per_session"` // Max auto-resumes before requiring user input; default 10
}

// AuditConfig configures the per-call audit trail.
type AuditConfig struct {
	// Endpoint is the host's audit endpoint. When set, the agent POSTs
	// batched audit events (the per-call model and tool events) to it, in
	// addition to writing them to the local JSONL audit log. Empty means
	// local-only. The transport is best-effort and never blocks a turn.
	Endpoint string `json:"endpoint,omitempty"`

	// BatchSize is the number of events buffered before a batch is sent.
	// Defaults to 32.
	BatchSize int `json:"batch_size,omitempty"`

	// FlushIntervalSeconds bounds how long an event may wait in the queue
	// before its batch is sent. Defaults to 5.
	FlushIntervalSeconds int `json:"flush_interval_seconds,omitempty"`
}

// DefaultWakeupConfig returns defaults. Auto-resume is ON by default: a
// config without a wakeup block resolves Enabled=true through the NewConfig
// seed, and only an explicit "enabled": false disables it.
func DefaultWakeupConfig() WakeupConfig {
	return WakeupConfig{
		Enabled:              true,
		MaxTokensPerSession:  DefaultWakeupMaxTokens,
		MaxResumesPerSession: 10,
	}
}

// DefaultWakeupMaxTokens bounds the tokens auto-resume turns may spend
// between two user messages (the budget resets on each real user query).
// A resume turn resends the whole conversation, so one turn on a working
// context costs on the order of 100k tokens; the bound allows a few resumes
// per message while MaxResumesPerSession caps the count.
const DefaultWakeupMaxTokens = 500_000

// legacyWakeupMaxTokens is the previous default. It was too small for any
// real resume turn — the first resume always exhausted it, so later
// completions waited for the user's next message.
const legacyWakeupMaxTokens = 5000

// upgradeLegacyWakeupBudget raises a token budget still at the legacy
// default. Full config saves materialize the defaults, so the old value sits
// in most user configs without having been chosen; any other value is an
// explicit setting and is kept.
func upgradeLegacyWakeupBudget(c *Config) {
	if c != nil && c.Wakeup.MaxTokensPerSession == legacyWakeupMaxTokens {
		c.Wakeup.MaxTokensPerSession = DefaultWakeupMaxTokens
	}
}

// TrainingConfig controls opt-in session recording for training data
// collection. When enabled, PII-redacted conversation states are pushed
// to the configured endpoint after each session save.
type TrainingConfig struct {
	// Endpoint is the URL to push training data to (e.g. http://localhost:8190).
	// Sessions are POSTed to {Endpoint}/sessions as JSON.
	Endpoint string `json:"endpoint,omitempty"`

	// Enabled controls whether training data is collected and pushed.
	// ALWAYS false by default — must be explicitly enabled.
	Enabled bool `json:"enabled,omitempty"`

	// ExcludePaths is a list of working directory prefixes to exclude from
	// training data. Sessions whose working directory starts with any of
	// these paths are silently skipped.
	ExcludePaths []string `json:"exclude_paths,omitempty"`
}

// MCPConfig moved to pkg/mcp package for consolidation
// Import from there: github.com/sprout-foundry/sprout/pkg/mcp

// MCPServerConfig moved to pkg/mcp package for consolidation
// Import from there: github.com/sprout-foundry/sprout/pkg/mcp

type APIKeys map[string]string

// defaultProviderModels is the offline fallback used when the provider
// catalog cannot serve a recommendation (test binaries, refresh failures,
// air-gapped installs). Kept deliberately minimal: the live defaults come
// from pkg/providercatalog via defaultProviderModelsCatalogDriven, so this
// map cannot silently drift from the catalog again.
var defaultProviderModels = map[string]string{
	"openai":       "gpt-5-mini",
	"zai":          "GLM-4.6",
	"deepinfra":    "deepseek-ai/DeepSeek-V4.1-Flash-1017",
	"openrouter":   "openai/gpt-5",
	"ollama-local": "qwen3-coder:30b",
	"ollama-cloud": "deepseek-v4-flash",
}

// defaultProviderModelsCatalogDriven overrides the static fallback with the
// provider catalog's curated default/recommended models. A provider keeps
// its static entry when the catalog has no model for it (local providers
// like ollama-local whose model IDs aren't curated).
func defaultProviderModelsCatalogDriven() map[string]string {
	out := make(map[string]string, len(defaultProviderModels))
	for k, v := range defaultProviderModels {
		out[k] = v
	}
	for id := range out {
		p, ok := providercatalog.FindProvider(id)
		if !ok {
			continue
		}
		if m := p.DefaultModel; m != "" {
			out[id] = m
		} else if m := p.RecommendedModel; m != "" {
			out[id] = m
		}
	}
	return out
}

// NewConfig creates a new configuration with sensible defaults
func NewConfig() *Config {
	return &Config{
		Version:          ConfigVersion,
		LastUsedProvider: "",
		ProviderModels:   defaultProviderModelsCatalogDriven(),
		ProviderPriority: []string{
			"deepinfra",
			"openrouter",
			"zai",
			"ollama-cloud",
			"ollama-local",
			"openai",
		},
		CustomProviders:      make(map[string]CustomProviderConfig),
		CommandHistoryByPath: make(map[string][]string),
		HistoryIndexByPath:   make(map[string]int),
		TrustedContentRoots:  make(map[string]map[string]bool),
		MCP:                  mcp.DefaultMCPConfig(),
		Preferences:          make(map[string]interface{}),
		APITimeouts: &APITimeoutConfig{
			ConnectionTimeoutSec:    300,
			FirstChunkTimeoutSec:    600,
			ChunkTimeoutSec:         600,
			OverallTimeoutSec:       1800,
			CommitMessageTimeoutSec: 300, // 5 minutes for commit message generation
		},
		HistoryScope:                "project", // Default to project-scoped history
		EnableZshCommandDetection:   true,      // Enable zsh command detection by default
		AutoExecuteDetectedCommands: true,      // Auto-execute detected commands without prompting
		DaemonMultiSession:          true,      // SP-118 Phase 4: daemon default-on for multi-window
		AutoRiskJudge:               true,      // SP-168: auto LLM risk-judge mode (LLM analysis is the approver)
		SubagentTypes:               defaultSubagentTypes(),
		Skills:                      defaultSkills(),
		SubagentMaxParallel:         2,                                       // Default max parallel subagents
		SubagentParallelEnabled:     func() *bool { t := true; return &t }(), // Default to enabling parallel subagents
		CommitAttribution:           CommitAttributionTrailer,                // Default: record AI assistance as a trailer
		Wakeup:                      DefaultWakeupConfig(),
	}
}

// Validate checks the configuration for consistency and returns an error
// if any invalid settings are found. Returns the first error encountered.
func (c *Config) Validate() error {
	// Validate output verbosity
	switch c.OutputVerbosity {
	case "", OutputVerbosityCompact, OutputVerbosityDefault, OutputVerbosityVerbose:
	default:
		return fmt.Errorf("invalid output_verbosity %q: must be one of %q, %q, %q",
			c.OutputVerbosity, OutputVerbosityCompact, OutputVerbosityDefault, OutputVerbosityVerbose)
	}

	switch c.CommitAttribution {
	case "", CommitAttributionOff, CommitAttributionTrailer:
	default:
		return fmt.Errorf("invalid commit_attribution %q: must be %q or %q",
			c.CommitAttribution, CommitAttributionOff, CommitAttributionTrailer)
	}

	// Validate shell config
	if err := c.Shell.Validate(); err != nil {
		return err
	}

	return nil
}

// CommitAttributionEnabled reports whether commits sprout creates should
// carry the Assisted-by trailer. On by default; only the explicit "off"
// setting disables it.
func (c *Config) CommitAttributionEnabled() bool {
	return c != nil && c.CommitAttribution != CommitAttributionOff
}
