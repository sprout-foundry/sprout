package agent

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	agenterrors "github.com/sprout-foundry/sprout/pkg/errors"

	api "github.com/sprout-foundry/sprout/pkg/agent_api"
)

// ExportState exports the current agent state for persistence
func (a *Agent) ExportState() ([]byte, error) {
	// Strip the provider-boundary timestamp envelopes from user messages.
	// In-memory conversation state carries them (stamped once at injection
	// so every request this turn and later turns replays byte-identical
	// user-message content — the prompt-cache-eligibility invariant), but
	// persisted state has always been envelope-free: restored sessions,
	// session previews, transcripts, and the WebUI's message list all
	// predate the envelopes and their tests pin clean text. Restored
	// messages simply run unstamped (consistently) until the session ends;
	// each new turn's message is stamped fresh at injection.
	messages := a.state.GetMessages()
	if len(messages) > 0 {
		stripped := make([]api.Message, len(messages))
		copy(stripped, messages)
		changed := false
		for i, msg := range stripped {
			if msg.Role != "user" {
				continue
			}
			if clean := StripUserMessageTimestamp(msg.Content); clean != msg.Content {
				stripped[i].Content = clean
				changed = true
			}
		}
		if changed {
			messages = stripped
		}
	}

	// Generate compact summary for next session continuity
	compactSummary := a.GenerateCompactSummary()
	taskActions := a.GetTaskActions()

	state := AgentState{
		Messages:                       messages,
		MessageTimestamps:              a.state.GetMessageTimestamps(),
		QueryDisplays:                  a.queryDisplaysFor(messages),
		TurnCheckpoints:                a.copyTurnCheckpoints(),
		PreviousSummary:                a.state.GetPreviousSummary(),
		CompactSummary:                 compactSummary, // Store 5K-limited summary for continuity
		TaskActions:                    taskActions,
		SessionID:                      a.state.GetSessionID(),
		TotalTokens:                    a.state.GetTotalTokens(),
		TotalCost:                      a.state.GetTotalCost(),
		PromptTokens:                   a.state.GetPromptTokens(),
		CompletionTokens:               a.state.GetCompletionTokens(),
		EstimatedTokenResponses:        a.state.GetEstimatedTokenResponses(),
		CachedTokens:                   a.state.GetCachedTokens(),
		CacheWriteTokens:               a.state.GetCacheWriteTokens(),
		CachedCostSavings:              a.state.GetCachedCostSavings(),
		CacheSavingsUnknown:            a.state.GetCacheSavingsUnknown(),
		ChargedCostTotal:               a.state.GetChargedCostTotal(),
		TokenCostTotal:                 a.state.GetTokenCostTotal(),
		SubscriptionTokens:             a.state.GetSubscriptionTokens(),
		FreeTokens:                     a.state.GetFreeTokens(),
		RoleUsage:                      a.GetRoleUsage(),
		PendingBackgroundNotifications: a.snapshotPendingNotifications(),
	}
	return json.Marshal(state)
}

// ImportState imports agent state from JSON data
func (a *Agent) ImportState(data []byte) error {
	var state AgentState
	if err := json.Unmarshal(data, &state); err != nil {
		return agenterrors.NewAgent("state", "failed to import state", err)
	}
	a.state.SetMessages(retagCompactionSummaries(state.Messages))
	a.state.SetMessageTimestamps(state.MessageTimestamps)
	a.restoreQueryDisplays(state.QueryDisplays)
	a.ReplaceTurnCheckpoints(state.TurnCheckpoints)
	// Prefer compact summary for continuity, fallback to legacy summary
	if state.CompactSummary != "" {
		a.state.SetPreviousSummary(state.CompactSummary)
	} else {
		a.state.SetPreviousSummary(state.PreviousSummary)
	}
	a.replaceTaskActions(state.TaskActions)
	a.state.SetSessionID(state.SessionID)
	// Restore metrics
	a.state.SetTotalTokens(state.TotalTokens)
	a.state.SetTotalCost(state.TotalCost)
	a.state.SetPromptTokens(state.PromptTokens)
	a.state.SetCompletionTokens(state.CompletionTokens)
	a.state.SetEstimatedTokenResponses(state.EstimatedTokenResponses)
	a.state.SetCachedTokens(state.CachedTokens)
	a.state.SetCacheWriteTokens(state.CacheWriteTokens)
	a.state.SetCachedCostSavings(state.CachedCostSavings)
	a.state.SetCacheSavingsUnknown(state.CacheSavingsUnknown)
	a.state.SetImageTokens(state.ImageTokens)
	a.state.SetChargedCostTotal(state.ChargedCostTotal)
	a.state.SetTokenCostTotal(state.TokenCostTotal)
	a.state.SetSubscriptionTokens(state.SubscriptionTokens)
	a.state.SetFreeTokens(state.FreeTokens)
	// Restore the per-role totals so they keep
	// summing to the restored overall totals; markUsageBooked below then
	// marks the restored per-role totals as already booked.
	a.state.SetRoleUsage(state.RoleUsage)
	a.markUsageBooked()
	a.restorePendingNotifications(state.PendingBackgroundNotifications)
	return nil
}

func (a *Agent) replaceTaskActions(actions []TaskAction) {
	cloned := make([]TaskAction, len(actions))
	copy(cloned, actions)

	taskActionsMu := a.state.GetTaskActionsMutex()
	taskActionsMu.Lock()
	a.state.SetTaskActions(cloned)
	taskActionsMu.Unlock()
}

// validateStateFilePath validates that a filename is safe for state file operations.
// It prevents:
//  1. Absolute path writes (e.g., /etc/passwd)
//  2. Path traversal via ".." components (e.g., ../../etc/passwd)
//  3. Null bytes in filenames (cross-platform consistency)
//  4. Symlinks that could redirect writes to arbitrary files
//
// Only simple filenames or safe relative paths within the current directory are allowed.
func validateStateFilePath(filename string) (string, error) {
	trimmed := strings.TrimSpace(filename)
	if trimmed == "" {
		return "", agenterrors.NewValidation("state file path cannot be empty", nil)
	}

	// Reject null bytes (valid on some filesystems but confusing and dangerous)
	if strings.Contains(trimmed, "\x00") {
		return "", agenterrors.NewValidation(fmt.Sprintf("state file path %q contains invalid null byte", filename), nil)
	}

	// Clean the path to resolve any "." or ".." segments
	cleaned := filepath.Clean(trimmed)

	// Reject absolute paths
	if filepath.IsAbs(cleaned) {
		return "", agenterrors.NewValidation(fmt.Sprintf("state file path %q cannot be an absolute path", filename), nil)
	}

	// Reject paths that still contain ".." after cleaning (path traversal)
	if strings.Contains(cleaned, "..") {
		return "", agenterrors.NewValidation(fmt.Sprintf("state file path %q contains invalid path traversal components", filename), nil)
	}

	// Ensure path doesn't start with path separator (extra check for Windows compatibility)
	if strings.HasPrefix(cleaned, string(os.PathSeparator)) || strings.HasPrefix(cleaned, "/") {
		return "", agenterrors.NewValidation(fmt.Sprintf("state file path %q cannot start with path separator", filename), nil)
	}

	// Reject symlinks to prevent writes to arbitrary files outside the working directory
	if info, err := os.Lstat(cleaned); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", agenterrors.NewValidation(fmt.Sprintf("state file path %q is a symlink; symlinks are not allowed for security", filename), nil)
	}

	return cleaned, nil
}

// SaveStateToFile saves agent state to a file
func (a *Agent) SaveStateToFile(filename string) error {
	validatedPath, err := validateStateFilePath(filename)
	if err != nil {
		return err
	}

	stateData, err := a.ExportState()
	if err != nil {
		return agenterrors.NewAgent("state", "failed to export state", err)
	}
	return os.WriteFile(validatedPath, stateData, 0644)
}

// LoadStateFromFile loads agent state from a file
func (a *Agent) LoadStateFromFile(filename string) error {
	validatedPath, err := validateStateFilePath(filename)
	if err != nil {
		return err
	}

	data, err := os.ReadFile(validatedPath)
	if err != nil {
		return agenterrors.NewAgent("state", "failed to read state file", err)
	}
	return a.ImportState(data)
}

// LoadSummaryFromFile loads ONLY the compact summary from a state file for minimal continuity
func (a *Agent) LoadSummaryFromFile(filename string) error {
	validatedPath, err := validateStateFilePath(filename)
	if err != nil {
		return err
	}

	data, err := os.ReadFile(validatedPath)
	if err != nil {
		return agenterrors.NewAgent("state", "failed to read summary file", err)
	}

	var state AgentState
	if err := json.Unmarshal(data, &state); err != nil {
		return agenterrors.NewAgent("state", "failed to unmarshal summary", err)
	}

	// Only load the compact summary, not the full conversation state
	if state.CompactSummary != "" {
		a.state.SetPreviousSummary(state.CompactSummary)
		if a.debug {
			a.Logger().Debug("[doc] Loaded compact summary (%d chars)\n", len(state.CompactSummary))
		}
	} else {
		// Fallback to legacy summary if compact summary not available
		if state.PreviousSummary != "" {
			a.state.SetPreviousSummary(state.PreviousSummary)
			if a.debug {
				a.Logger().Debug("[doc] Loaded legacy summary (%d chars)\n", len(state.PreviousSummary))
			}
		}
	}

	return nil
}

// SaveConversationSummary saves the conversation summary to the state file
func (a *Agent) SaveConversationSummary() error {
	// Generate summary before saving
	_ = a.GenerateConversationSummary() // Generate summary to update state

	// Save state to file
	stateFile := ".coder_state.json"
	if err := a.SaveStateToFile(stateFile); err != nil {
		return agenterrors.NewAgent("state", "failed to save conversation state", err)
	}

	if a.debug {
		a.Logger().Debug("[save] Saved conversation summary to %s\n", stateFile)
	}

	return nil
}

// AddTaskAction records a completed task action for continuity
func (a *Agent) AddTaskAction(actionType, description, details string) {
	taskActionsMu := a.state.GetTaskActionsMutex()
	taskActionsMu.Lock()
	currentActions := a.state.GetTaskActions()
	newActions := make([]TaskAction, len(currentActions)+1)
	copy(newActions, currentActions)
	newActions[len(newActions)-1] = TaskAction{
		Type:        actionType,
		Description: description,
		Details:     details,
	}
	a.state.SetTaskActions(newActions)
	taskActionsMu.Unlock()
}

// GenerateActionSummary creates a summary of completed actions for continuity
func (a *Agent) GenerateActionSummary() string {
	taskActions := a.GetTaskActions()
	if len(taskActions) == 0 {
		return "No actions completed yet."
	}

	var summary strings.Builder
	summary.WriteString("Previous actions completed:\n")

	for i, action := range taskActions {
		summary.WriteString(fmt.Sprintf("%d. %s: %s", i+1, action.Type, action.Description))
		if action.Details != "" {
			summary.WriteString(fmt.Sprintf(" (%s)", action.Details))
		}
		summary.WriteString("\n")
	}

	return summary.String()
}

// SetPreviousSummary sets the summary of previous actions for continuity
func (a *Agent) SetPreviousSummary(summary string) {
	a.state.SetPreviousSummary(summary)
}

// GetPreviousSummary returns the summary of previous actions
func (a *Agent) GetPreviousSummary() string {
	return a.state.GetPreviousSummary()
}

// SetSessionID sets the session identifier for continuity
func (a *Agent) SetSessionID(sessionID string) {
	if a.state == nil {
		a.state = NewAgentStateManager(false)
	}
	a.state.SetSessionID(sessionID)
}

// SetSessionName explicitly sets a custom name for the current session
func (a *Agent) SetSessionName(name string) {
	// Store custom name - will be used on next save
	pattern := "[SESSION_NAME:]"
	messages := a.state.GetMessages()
	for i, msg := range messages {
		if strings.HasPrefix(msg.Content, pattern) {
			messages[i].Content = pattern + name
			a.state.SetMessages(messages)
			return
		}
	}
	a.state.AddMessage(api.Message{Role: "system", Content: pattern + name})
}

// GetSessionID returns the session identifier
func (a *Agent) GetSessionID() string {
	if a.state == nil {
		return ""
	}
	return a.state.GetSessionID()
}

// autoSaveState automatically saves the current conversation state
func (a *Agent) autoSaveState() {
	// Generate session ID based on timestamp if not set
	if a.state.GetSessionID() == "" {
		a.state.SetSessionID(fmt.Sprintf("session_%d", time.Now().Unix()))
	}

	if err := a.SaveStateScoped(a.state.GetSessionID(), a.currentProjectFolder()); err != nil {
		if a.debug {
			a.Logger().Debug("[WARN] Failed to write state file for auto-save: %v\n", err)
		}
		return
	}

	a.finalizeTurnJournal()

	if a.debug {
		a.Logger().Debug("[save] Auto-saved scoped conversation state for session %s\n", a.state.GetSessionID())
	}
}

// newSessionID returns a session identifier for a freshly rotated session.
// Format: session_<unix-nano>_<6 random hex bytes> — collision-resistant
// across rapid rotations within the same nanosecond, distinct from
// autoSaveState's session_<unix-seconds> shape so rotated sessions are
// trivially distinguishable from auto-assigned ones.
func newSessionID() string {
	token := make([]byte, 6)
	if _, err := rand.Read(token); err != nil {
		// crypto/rand should not fail on a healthy system; fall back to a
		// timestamp-only ID so we never block rotation on entropy errors.
		return fmt.Sprintf("session_%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("session_%d_%s", time.Now().UnixNano(), hex.EncodeToString(token))
}

// RotateSession closes the current session as a complete, restorable unit
// (writing its final state to disk under the current SessionID), then assigns
// a new SessionID and clears in-memory conversation state. The previous
// session file remains loadable via LoadStateScoped. Returns the new session ID.
//
// If the prior session's SaveStateScoped fails (e.g. invalid session ID or
// unwritable working directory), RotateSession returns that error WITHOUT
// rotating — the prior session must remain intact so the caller can retry.
func (a *Agent) RotateSession() (string, error) {
	if a.state == nil {
		a.state = NewAgentStateManager(false)
	}

	currentID := a.state.GetSessionID()
	if currentID != "" {
		if err := a.SaveStateScoped(currentID, a.currentProjectFolder()); err != nil {
			return "", agenterrors.Wrap(err, "rotate: failed to snapshot prior session")
		}
	}

	// Persist the closing session's tracked changes before resetting the
	// buffer. Without this, the new session's list_changes manifest kept
	// showing (and revert_my_changes kept targeting) the prior session's
	// entries — "/clear" means a fresh session, but the tracker buffer
	// outlived the conversation it belonged to. Best-effort: a commit
	// failure logs but doesn't block rotation (the same tolerance the
	// session-cleanup defer in processQueryWithSeed applies).
	if a.changeTracker != nil && a.changeTracker.IsEnabled() && a.GetChangeCount() > 0 {
		if err := a.CommitChanges("Session rotated via /clear"); err != nil {
			a.Logger().Debug("rotate: commit of pending tracked changes failed (buffer still reset): %v\n", err)
		}
	}

	a.ClearConversationHistory()

	newID := newSessionID()
	a.SetSessionID(newID)

	// End the prior session's background work (subagent tasks, background
	// shells, the chat's PTY sessions) and drop its queued completions —
	// otherwise a completion from the cleared conversation auto-resumes
	// into the new one and posts follow-ups for work the user closed out
	// (GH #148). Runs only after the snapshot above succeeded: a failed
	// rotate must not kill the still-current session's work. Late in the
	// rotation so the invalidated window is as small as possible: anything
	// a concurrent turn started before this point still counts as the old
	// session's work, which is the intent — the conversation it reports
	// to is gone either way.
	a.stopSessionBackgroundWork()

	// Reset the tracker for the new session: fresh revisionID under the
	// new session, empty buffer. Committed entries above were already
	// persisted to the history store, so the timeline tab still shows
	// them; only the live session manifest starts clean. sessionID is
	// written after Reset returns — Reset's commitMu barrier guarantees
	// no in-flight Commit is still reading the old value.
	if a.changeTracker != nil {
		a.changeTracker.Reset("session rotated")
		a.changeTracker.SetSessionID(newID)
	}

	// The new run has a new run id (session id): the prior run's
	// started/finished plan-scope state must not leak in —
	// it would emit a "finished" milestone for a scope that merely looks
	// terminal in the new run.
	if a.scopeMilestones != nil {
		a.scopeMilestones.Reset()
	}

	return newID, nil
}

// Breakpoint represents a user message that can be forked from.
type Breakpoint struct {
	Index   int    // 1-based user-facing index
	Content string // First ~80 chars for display
}

// Breakpoints returns all user messages as forkable breakpoints.
func (a *Agent) Breakpoints() []Breakpoint {
	messages := a.state.GetMessages()
	var bps []Breakpoint
	userIdx := 1
	for _, msg := range messages {
		if msg.Role == "user" {
			content := StripUserMessageEnvelope(msg.Content)
			if len(content) > 80 {
				content = content[:80] + "..."
			}
			bps = append(bps, Breakpoint{Index: userIdx, Content: content})
			userIdx++
		}
	}
	return bps
}

// ForkAtBreakpoint saves the current session, then truncates the
// conversation to messages [0..breakpointIndex] (where breakpointIndex
// is 1-based, matching the Breakpoints list). Returns the new session ID.
// The original session is preserved on disk.
func (a *Agent) ForkAtBreakpoint(breakpointIndex int) (string, error) {
	if a.state == nil {
		a.state = NewAgentStateManager(false)
	}

	messages := a.state.GetMessages()
	timestamps := a.state.GetMessageTimestamps()

	// Find the Nth user message (1-based).
	userCount := 0
	cutoffIdx := -1
	for i, msg := range messages {
		if msg.Role == "user" {
			userCount++
			if userCount == breakpointIndex {
				cutoffIdx = i
				break
			}
		}
	}
	if cutoffIdx == -1 {
		if userCount == 0 {
			return "", agenterrors.NewInvalidInputError(fmt.Sprintf("no user messages in conversation (requested breakpoint %d)", breakpointIndex), nil)
		}
		return "", agenterrors.NewInvalidInputError(fmt.Sprintf("breakpoint %d out of range (%d user message(s) available)", breakpointIndex, userCount), nil)
	}

	// Save current session to disk before truncating.
	currentID := a.state.GetSessionID()
	if currentID != "" {
		if err := a.SaveStateScoped(currentID, a.currentProjectFolder()); err != nil {
			return "", agenterrors.Wrap(err, "fork: failed to save current session")
		}
	}

	truncated := messages[:cutoffIdx+1]
	truncatedTimestamps := timestamps[:cutoffIdx+1]

	a.ClearConversationHistory()

	for _, msg := range truncated {
		a.state.AddMessage(msg)
	}
	// Restore original timestamps for the truncated messages.
	a.state.SetMessageTimestamps(truncatedTimestamps)

	newID := newSessionID()
	a.SetSessionID(newID)
	return newID, nil
}

// generateSessionName generates a readable session name from first user message
func (a *Agent) generateSessionName() string {
	// First check if a custom session name is set via SetSessionName
	messages := a.state.GetMessages()
	for _, msg := range messages {
		if msg.Role == "system" && strings.HasPrefix(msg.Content, "[SESSION_NAME:]") {
			name := strings.TrimPrefix(msg.Content, "[SESSION_NAME:]")
			if strings.TrimSpace(name) != "" {
				return strings.TrimSpace(name)
			}
		}
	}
	// Otherwise derive from first user message
	for _, msg := range messages {
		if msg.Role == "user" {
			content := StripUserMessageEnvelope(msg.Content)
			if strings.TrimSpace(content) == "" {
				continue
			}
			name := strings.TrimSpace(content)
			name = strings.Join(strings.Fields(name), " ")
			if len(name) > 60 {
				name = name[:60] + "..."
			}
			return name
		}
	}
	return "Unnamed session"
}

// GetSessionName returns a readable name for the current session.
// It is the exported form of generateSessionName.
func (a *Agent) GetSessionName() string {
	return a.generateSessionName()
}
