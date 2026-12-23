package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
	"github.com/sprout-foundry/sprout/pkg/envutil"
	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"
	"github.com/sprout-foundry/sprout/pkg/search"
)

const (
	scopedSessionsDirName = "scoped"
	legacySessionPrefix   = "session_"
	sessionRetentionLimit = 20
)

// Reset to default when running tests (helps with parallel test safety)
func init() {
	getStateDirFunc = defaultGetStateDir
	// Initialize the search index updater for debounced incremental updates.
	sd, err := defaultGetStateDir()
	if err == nil {
		search.InitGlobalUpdater(filepath.Join(sd, "search-index.json"), sd)
	}
}

// ConversationState represents the state of a conversation that can be persisted
type ConversationState struct {
	Messages                []api.Message    `json:"messages"`
	TurnCheckpoints         []TurnCheckpoint `json:"turn_checkpoints,omitempty"`
	TaskActions             []TaskAction     `json:"task_actions"`
	TotalCost               float64          `json:"total_cost"`
	TotalTokens             int              `json:"total_tokens"`
	PromptTokens            int              `json:"prompt_tokens"`
	CompletionTokens        int              `json:"completion_tokens"`
	EstimatedTokenResponses int              `json:"estimated_token_responses"`
	ContinuationNudges      int              `json:"continuation_nudges,omitempty"` // seed transient "continue" nudges observed (invisible in messages)
	CachedTokens            int              `json:"cached_tokens"`
	CacheWriteTokens        int              `json:"cache_write_tokens,omitempty"`
	CachedCostSavings       float64          `json:"cached_cost_savings"`
	CacheSavingsUnknown     bool             `json:"cache_savings_unknown,omitempty"`
	ImageTokens             int              `json:"image_tokens,omitempty"`
	// Per-role token/cost totals. Persisted so a
	// restored session keeps its per-role attribution and the per-role
	// totals keep summing to the restored overall totals.
	RoleUsage            []RoleUsage `json:"role_usage,omitempty"`
	LastUpdated          time.Time   `json:"last_updated"`
	SessionID            string      `json:"session_id"`
	Name                 string      `json:"name"`                    // Human-readable session name
	TopicSummary         string      `json:"topic_summary,omitempty"` // One-line description of what the conversation was about; absent on sessions saved before it existed
	WorkingDirectory     string      `json:"working_directory"`       // Directory where session was created
	InterruptedAt        *time.Time  `json:"interrupted_at,omitempty"`
	RecoveredFromJournal bool        `json:"recovered_from_journal,omitempty"`
	// QueryDisplays: see AgentState.QueryDisplays.
	QueryDisplays map[string]string `json:"query_displays,omitempty"`

	// ConfigOverrides stores session-scoped configuration overrides.
	// Applied on top of global and project folder config when the session is restored.
	// Only non-empty values are considered overrides.
	ConfigOverrides map[string]interface{} `json:"config_overrides,omitempty"`

	// LastProviderError captures details about the last API error from the LLM provider.
	// Persisted in the session file so errors can be diagnosed after the fact.
	LastProviderError *ProviderErrorInfo `json:"last_provider_error,omitempty"`
}

// ProviderErrorInfo captures details about the last API error from the LLM provider.
// This is persisted in the session file so errors can be diagnosed after the fact.
type ProviderErrorInfo struct {
	Timestamp  string `json:"timestamp"`             // ISO 8601 when the error occurred
	Provider   string `json:"provider"`              // e.g. "zai", "openrouter"
	Model      string `json:"model"`                 // e.g. "glm-5.1"
	StatusCode int    `json:"status_code,omitempty"` // HTTP status code (400, 429, 500, etc.)
	ErrorType  string `json:"error_type,omitempty"`  // e.g. "api_error_400", "streaming_response"
	Message    string `json:"message"`               // The error message from the provider
	Retries    int    `json:"retries,omitempty"`     // Number of retries attempted
	// ConnReused reports whether the failed request was served by a
	// keep-alive pooled connection (true) or a fresh dial (false). A reused
	// connection that fails before any response byte is usually a stale-pool
	// reset (the idle connection outlived the peer's idle limit); a fresh-dial
	// failure is a genuine network fault. Present only when the provider
	// attached httptrace diagnostics to the error.
	ConnReused *bool `json:"conn_reused,omitempty"`
}

// Variable to allow overriding GetStateDir for testing
var getStateDirFunc = defaultGetStateDir

// GetStateDir returns the directory for storing conversation state
func GetStateDir() (string, error) {
	return getStateDirFunc()
}

// defaultGetStateDir is the actual implementation of GetStateDir
func defaultGetStateDir() (string, error) {
	stateDir, err := envutil.StateDir()
	if err != nil {
		return "", agenterrors.NewAgent("persistence", "failed to resolve state directory", err)
	}
	sessionsDir := filepath.Join(stateDir, "sessions")
	if err := os.MkdirAll(sessionsDir, 0700); err != nil {
		return "", agenterrors.NewAgent("persistence", "failed to create sessions directory", err)
	}

	return sessionsDir, nil
}

// GenerateSessionSummary creates a summary of previous actions for continuity
func (a *Agent) GenerateSessionSummary() string {
	taskActions := a.GetTaskActions()
	if len(taskActions) == 0 {
		return "No previous actions recorded."
	}

	var summary strings.Builder
	summary.WriteString("Previous session summary:\n")
	summary.WriteString("=====================================\n")

	// Group actions by type
	fileCreations := 0
	fileModifications := 0
	commandsExecuted := 0
	filesRead := 0

	for _, action := range taskActions {
		switch action.Type {
		case "file_created":
			fileCreations++
		case "file_modified":
			fileModifications++
		case "command_executed":
			commandsExecuted++
		case "file_read":
			filesRead++
		}
	}

	summary.WriteString(fmt.Sprintf("• Files created: %d\n", fileCreations))
	summary.WriteString(fmt.Sprintf("• Files modified: %d\n", fileModifications))
	summary.WriteString(fmt.Sprintf("• Commands executed: %d\n", commandsExecuted))
	summary.WriteString(fmt.Sprintf("• Files read: %d\n", filesRead))
	summary.WriteString(fmt.Sprintf("• Total cost: $%.6f\n", a.state.GetTotalCost()))
	summary.WriteString(fmt.Sprintf("• Total tokens: %s\n", a.formatTokenCount(a.state.GetTotalTokens())))

	// Add recent notable actions
	if len(taskActions) > 0 {
		summary.WriteString("\nRecent actions:\n")
		recentCount := min(5, len(taskActions))
		for i := len(taskActions) - recentCount; i < len(taskActions); i++ {
			action := taskActions[i]
			summary.WriteString(fmt.Sprintf("• %s: %s\n", action.Type, action.Description))
		}
	}

	summary.WriteString("=====================================\n")

	return summary.String()
}

// ExportStateToJSON converts a ConversationState to JSON bytes
func ExportStateToJSON(state *ConversationState) ([]byte, error) {
	return json.MarshalIndent(state, "", "  ")
}

// ImportStateFromJSONFile loads a ConversationState from a JSON file
func ImportStateFromJSONFile(filename string) (*ConversationState, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, agenterrors.NewAgent("persistence", "failed to read import file", err)
	}

	var state ConversationState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, agenterrors.NewAgent("persistence", "failed to unmarshal state from file", err)
	}
	retagConversationStateCompactionSummaries(&state)

	return &state, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// === Test Helpers ===

// SetGetStateDirFunc sets the getStateDirFunc for testing purposes.
// Returns the previous function so it can be restored after the test.
func SetGetStateDirFunc(fn func() (string, error)) func() (string, error) {
	old := getStateDirFunc
	getStateDirFunc = fn
	return old
}

// SetGetStateDirForTest is a convenience helper that sets getStateDirFunc
// to return a fixed directory for testing.
func SetGetStateDirForTest(dir string) func() (string, error) {
	return SetGetStateDirFunc(func() (string, error) {
		return dir, nil
	})
}

// SetGetStateDirForTestError is a convenience helper that sets getStateDirFunc
// to return an error for testing error handling.
func SetGetStateDirForTestError(msg string) func() (string, error) {
	err := agenterrors.NewAgent("persistence", msg, nil)
	return SetGetStateDirFunc(func() (string, error) {
		return "", err
	})
}

// DisplayMessages returns the messages as the chat showed them: user messages
// without the timestamp envelope the model was sent, or as their recorded
// bubble text where one differs.
func (s *ConversationState) DisplayMessages() []api.Message {
	out := make([]api.Message, len(s.Messages))
	copy(out, s.Messages)
	for i, msg := range out {
		if msg.Role != "user" {
			continue
		}
		content := StripUserMessageEnvelope(msg.Content)
		if display, ok := s.QueryDisplays[content]; ok {
			content = display
		}
		out[i].Content = content
	}
	return out
}
