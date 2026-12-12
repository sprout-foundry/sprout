// Package subagents: the subagent data types (SP-141 phase 4, increment 1).
// The wire/result types (SubagentReturn, SubagentResult, SubagentStatus,
// FileChange, SubagentOptions, SubagentTask, ...) and their pure helpers
// live here, out of the god package. The execution machinery
// (SubagentRunner and its methods) stays in the pkg/agent parent until the
// runner seam lands; pkg/agent re-exports these types as aliases so the
// existing call sites are unchanged.
package subagents

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/sprout-foundry/sprout/pkg/agent/changes"
	tools "github.com/sprout-foundry/sprout/pkg/agent_tools"
	"github.com/sprout-foundry/sprout/pkg/configuration"
	"github.com/sprout-foundry/sprout/pkg/events"
)

// SubagentStatus enumerates terminal states of a subagent run. Replaces
// the legacy SUBAGENT_SECURITY_ERROR / SUBAGENT_TOKEN_BUDGET_EXCEEDED /
// SUBAGENT_FAILED sentinel string prefixes — those literals are retained
// in the human-readable Output so any LLM behavior keyed on the legacy
// shape still works, but in-process callers should switch to Status.
type SubagentStatus string

const (
	SubagentStatusCompleted       SubagentStatus = "completed"
	SubagentStatusCancelled       SubagentStatus = "cancelled"
	SubagentStatusTimedOut        SubagentStatus = "timed_out"
	SubagentStatusBudgetExceeded  SubagentStatus = "budget_exceeded"
	SubagentStatusSecurityBlocked SubagentStatus = "security_blocked"
	SubagentStatusFailed          SubagentStatus = "failed"
)

// FileChange is a single tracked write/edit/delete from a subagent run.
type FileChange struct {
	Path string `json:"path"`
	Op   string `json:"op"` // "created" | "modified" | "deleted"
}

// SubagentRunMetrics is the structured token/cost accounting for a subagent
// run. Sourced directly from SubagentResult (subagent_runner.go), not by
// regex-scraping stdout. Iterations is the assistant-turn count, exposed
// so the primary's LLM can reason about how much budget a delegated task
// burned.
type SubagentRunMetrics struct {
	TokensUsed int     `json:"tokens_used"`
	Cost       float64 `json:"cost"`
	ToolCalls  int     `json:"tool_calls"`
	Iterations int     `json:"iterations"`
}

// SubagentReturn is the typed envelope a subagent tool call returns to
// the primary's LLM. It marshals to JSON with backward-compatible keys
// for the old map[string]string shape so existing LLM behavior keeps
// working, plus new typed fields (status, files_modified, metrics) for
// callers that want them.
type SubagentReturn struct {
	// Output is the subagent's final assistant message (was: "stdout").
	Output string `json:"stdout"`
	// Stderr carries the subagent's terminal error message if any.
	Stderr string `json:"stderr"`
	// ExitCode is "0" on success, "1" otherwise. Kept as string for
	// shape-compat with the legacy resultMap.
	ExitCode string `json:"exit_code"`
	// Completed is "true" on natural completion, "false" if cancelled.
	Completed string `json:"completed"`
	// TimedOut is "true" if the run hit its timeout.
	TimedOut string `json:"timed_out"`
	// BudgetExceeded is "true" if the run hit its token budget.
	BudgetExceeded string `json:"budget_exceeded"`
	// ElapsedSeconds is the wall-clock duration, formatted "%.1f".
	ElapsedSeconds string `json:"elapsed_seconds"`
	// TokensUsed is the rolled-up token count (string for shape-compat).
	TokensUsed string `json:"tokens_used"`
	// Cost is the rolled-up dollar cost (string for shape-compat).
	Cost string `json:"cost"`
	// ToolCallCount is the number of tool calls the subagent made.
	ToolCallCount string `json:"tool_calls"`
	// Summary is JSON-stringified human-readable highlights (file ops,
	// build/test status, errors). Kept for shape-compat.
	Summary string `json:"summary,omitempty"`
	// ContextUsed is "true" / "false" reflecting whether the subagent
	// received the parent's context bundle.
	ContextUsed string `json:"context_used,omitempty"`
	// FilesUsed is the parent-provided files-of-interest list.
	FilesUsed string `json:"files_used,omitempty"`
	// WorkingDir is the directory the subagent executed under.
	WorkingDir string `json:"working_dir,omitempty"`

	// ── New typed fields ──

	// Status is the terminal state. Always populated, even on success.
	Status SubagentStatus `json:"status"`
	// ErrorReason carries free-form context when Status != completed.
	ErrorReason string `json:"error_reason,omitempty"`
	// Verified reports whether a worker-role subagent's result passed the
	// pre-reliance checks (edit applied, stated tests pass, output format
	// matches). Absent for non-worker subagents, which are not subject to
	// worker verification.
	Verified *bool `json:"verified,omitempty"`
	// VerificationReason explains a failed worker verification (which check
	// failed and why). Empty when verification passed or did not apply.
	VerificationReason string `json:"verification_reason,omitempty"`
	// Escalated reports that a worker task failed verification and was
	// retried once on the coder model. Absent unless an escalation ran.
	Escalated *bool `json:"escalated,omitempty"`
	// FilesModified is the change-tracker-sourced manifest. nil when
	// change tracking is disabled (caller treats nil as "not reported").
	FilesModified []FileChange `json:"files_modified,omitempty"`
	// Metrics is the structured token/cost rollup. Mirror of the
	// TokensUsed/Cost/ToolCallCount string fields above for callers
	// that prefer typed access.
	Metrics SubagentRunMetrics `json:"metrics"`
	// ProgressLog is a capped timeline of subagent activity events
	// (spawn / output / complete) so the primary's LLM can reason about
	// what the subagent actually did, not just its final assistant
	// message. nil when no events were captured.
	ProgressLog []ProgressEntry `json:"progress_log,omitempty"`
}

// ProgressEntry is the envelope-facing form of SubagentProgressEntry,
// kept separately from the runner-internal type so the runner struct
// can change without affecting the wire shape.
type ProgressEntry struct {
	OffsetMS int64  `json:"offset_ms"`
	Phase    string `json:"phase"`
	Message  string `json:"message"`
}

// MarshalJSONIndent renders the envelope as a 2-space-indented JSON
// string for the tool result.
func (r *SubagentReturn) MarshalJSONIndent() (string, error) {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// SubagentError is an in-process error value carrying both the terminal
// Status and a free-form Reason. Returned alongside the JSON envelope
// when callers in Go-land want to switch on the failure mode without
// re-parsing the result JSON.
type SubagentError struct {
	Status SubagentStatus
	Reason string
}

func (e *SubagentError) Error() string {
	if e == nil {
		return ""
	}
	if e.Reason == "" {
		return fmt.Sprintf("subagent %s", e.Status)
	}
	return fmt.Sprintf("subagent %s: %s", e.Status, e.Reason)
}

// ── Runner types (moved from subagent_runner.go) ──

// SubagentOptions configures an in-process subagent
type SubagentOptions struct {
	Persona                string        // "coder", "tester", "debugger", etc.
	Model                  string        // optional model override
	Provider               string        // optional provider override
	SystemPrompt           string        // optional system prompt override
	MaxTokens              int           // token budget (0 = unlimited)
	MaxIterations          int           // raise the iteration budget above the persona's (0 = persona budget; a lower value is ignored); clamped to a ceiling
	Timeout                time.Duration // execution timeout; <=0 defaults to 30 minutes, 1 hour for the orchestrator persona (see runTask)
	WorkingDir             string        // optional: override project folder (must be within $HOME)
	MaxConcurrentSubagents int           // max parallel subagents (0 = unlimited, default unlimited)
	FleetTokenBudget       int           // shared token budget across all parallel subagents (0 = unlimited)
	// Role is the role the subagent's usage is attributed to
	// (the role its model was resolved through; a configuration.Role*
	// constant). Set by the spawn handler from the same resolution that
	// picked the provider/model; empty → createSubagent attributes the
	// subagent to the coder role (the default subagent resolution).
	Role string
	// Quiet suppresses streaming the subagent's output to the terminal. Used
	// for background runs, whose output would otherwise interleave with the
	// primary agent's. Activity events are still published.
	Quiet bool
}

// SharedState holds resources shared between parent and subagents
type SharedState struct {
	EventBus      *events.EventBus
	TodoManager   *tools.TodoManager
	ConfigManager *configuration.Manager
	ProjectFolder string
}

// ToolUsage is how one tool, or one shell command, was used in a run: how
// often, how long it took and how much its results added to the
// conversation.
type ToolUsage struct {
	Name        string `json:"name"`
	Calls       int    `json:"calls"`
	DurationMs  int64  `json:"duration_ms"`
	ResultBytes int64  `json:"result_bytes"`
}

// SubagentResult is the structured output from a subagent
type SubagentResult struct {
	ID         string
	Output     string
	Error      error
	TokensUsed int
	Cost       float64
	// Role is the role the subagent's model was resolved
	// through. The parent rolls the subagent's usage up under this role so
	// its spend is attributed to the purpose it served (empty → the coder
	// fallback, matching subagentRole's default resolution).
	Role string
	// PromptTokens / CompletionTokens are the subagent's prompt/completion
	// token split. Carried so the parent's rollup attributes the subagent's
	// real token counts to its role instead of a zero-split aggregate.
	PromptTokens     int
	CompletionTokens int
	ToolCalls        int
	// Tools and ShellCommands are the subagent's tool usage, which the
	// parent adds to its own.
	Tools         []ToolUsage
	ShellCommands []ToolUsage
	// Iterations is the assistant-turn count consumed by this subagent
	// run. Surfaced to the primary via SubagentRunMetrics.Iterations so
	// the model has visibility into how many LLM rounds a delegated task
	// burned.
	Iterations     int
	Elapsed        time.Duration
	Cancelled      bool
	BudgetExceeded bool // true if task was skipped because fleet budget was already exceeded before starting
	Truncated      bool // true if subagent was cut short due to fleet budget exceeded mid-run
	// OutputComplete signals whether the subagent produced a substantive
	// final response. false when the output is empty or suspiciously brief
	// (under 50 trimmed chars) despite a clean exit — the orchestrator can
	// use this to decide whether to retry, escalate, or accept. This is
	// distinct from Error/Cancelled/BudgetExceeded (all of which also set
	// it false): OutputComplete focuses specifically on "did the subagent
	// actually say something useful?"
	OutputComplete bool
	// FileChanges is the manifest of writes/edits this subagent performed,
	// captured via its own ChangeTracker. nil when tracking wasn't
	// initialized for this run.
	FileChanges []changes.TrackedFileChange
	// ProgressLog is a per-run timeline of notable subagent events
	// (spawn, output, complete). Surfaced to the primary's LLM via the
	// SubagentReturn envelope so the model can reason about *what* the
	// subagent did, not just the final assistant message. Capped to
	// ProgressLogCap entries.
	ProgressLog []SubagentProgressEntry
	// ShellHistory is the subagent's recorded shell-command history
	// (command → record), captured at finalize time. Used to verify a
	// worker's claimed test runs against what it actually executed.
	ShellHistory map[string]ShellCommandRecord
}

// ShellCommandRecord is the minimal shell-command record a subagent result
// carries for verification: the command and whether it failed. Kept in the
// subagents package (not pkg/agent's richer ShellCommandResult) so the result
// type does not depend on the parent package.
type ShellCommandRecord struct {
	Command string
	Failed  bool
}

// outputCompleteThreshold is the minimum trimmed output length (in bytes)
// for a subagent result to be considered "complete". Outputs shorter than
// this are flagged output_complete=false so the orchestrator can decide to
// retry or escalate. The threshold is intentionally aggressive — even valid
// short confirmations ("Done.") are flagged as incomplete, which is the
// correct signal for research/delegation tasks where the orchestrator needs
// substantive findings, not just an acknowledgement.
const outputCompleteThreshold = 50

// IsOutputComplete returns true when a subagent's result represents
// substantive, actionable output rather than an empty or suspiciously brief
// response. A result is complete only when ALL of these hold:
//   - No error
//   - Not cancelled, budget-exceeded, or truncated
//   - Trimmed output is at least outputCompleteThreshold bytes
//
// The zero-value SubagentResult (Error=nil, Output="") returns false because
// the length check fails — this is the safe default for early-return paths
// that never explicitly set OutputComplete.
func IsOutputComplete(r *SubagentResult) bool {
	if r == nil {
		return false
	}
	return r.Error == nil &&
		!r.Cancelled && !r.BudgetExceeded && !r.Truncated &&
		len(strings.TrimSpace(r.Output)) >= outputCompleteThreshold
}

// SubagentProgressEntry is one timeline entry from a subagent run. Kept
// minimal to avoid bloating the envelope the primary's LLM sees.
type SubagentProgressEntry struct {
	OffsetMS int64  `json:"offset_ms"` // ms since subagent started
	Phase    string `json:"phase"`     // "spawn" | "output" | "complete"
	Message  string `json:"message"`
}

// ProgressLogCap bounds the per-run progress log. Beyond this,
// the buffer becomes head-trimmed (oldest entries dropped) so the LLM
// always sees the most recent activity.
const ProgressLogCap = 50

// SubagentTask represents a single parallel subagent task
type SubagentTask struct {
	ID         string
	Prompt     string
	Model      string
	Provider   string
	Persona    string
	WorkingDir string // optional: override project folder
	// SystemPrompt is the resolved persona system prompt; empty falls back to
	// SubagentOptions.SystemPrompt.
	SystemPrompt string
	// Role is the role this task's subagent usage is
	// attributed to (the role its model was resolved through). Empty → the
	// coder role (createSubagent's fallback). Set by the caller that
	// resolved the model (e.g. the reviewer path sets "reviewer").
	Role string
	// OutputFormat is the output format the caller requested for this
	// task's result. Empty means no format was requested; a worker task's
	// format-conformance check is then not applicable.
	OutputFormat string
	// MaxIterations and Timeout override the persona's run budget for this
	// task (the `max_iterations` and `timeout_seconds` task-object fields).
	// Zero means "use the persona's budget".
	MaxIterations int
	Timeout       time.Duration
}

// SubagentMetrics tracks operational metrics for the subagent runner.
type SubagentMetrics struct {
	Active            int64 // Currently executing subagents
	Queued            int64 // Waiting for semaphore slot
	Completed         int64 // Successfully completed
	Failed            int64 // Completed with error
	Cancelled         int64 // Cancelled (parent ctx or budget)
	TotalQueuedWaitMS int64 // Cumulative milliseconds spent waiting in queue
}
