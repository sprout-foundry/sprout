//go:build !js

package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	agent "github.com/sprout-foundry/sprout/pkg/agent"
	agent_commands "github.com/sprout-foundry/sprout/pkg/agent_commands"
	"github.com/sprout-foundry/sprout/pkg/events"
	"github.com/sprout-foundry/sprout/pkg/utils"
)

// chatQueryOptions bundles the per-request overrides that flow into the
// shared query runner. Each field maps 1:1 to a request-body knob on
// either /api/query or /api/proxy/chat.
//
// LogTag is included so each call site can keep its existing log
// prefix ("handleAPIQuery" / "handleAPIProxyChat") instead of switching
// to a generic "runChatQuery" — preserving the operator-facing log
// stream that grep-on-incident flows depend on.
//
// AllowSlashCommands gates the legacy /api/query in-chat slash-command
// path (SP-114 Phase 2). The proxy endpoint does NOT want it: the
// Foundry proxy contract treats /api/proxy/chat as an LLM-only surface,
// and the safe-surface for slash commands is /api/command/execute. The
// shared function picks up the difference via this flag rather than by
// branching on the URL inside the goroutine, which keeps the control
// flow linear and the log line accurate.
type chatQueryOptions struct {
	Provider      string
	Model         string
	ProjectFolder string
	SystemPrompt  string
	// Tools limits this query to the named tools; empty is no limit.
	Tools              []string
	AllowSlashCommands bool
	// EchoQueryInAccept controls whether the 202 Accepted response body
	// includes the submitted query text. /api/query historically echoes
	// it; /api/proxy/chat does not (Foundry's CloudAdapter doesn't expect
	// the field). This is a wire-contract concern, not a logging concern,
	// so it gets its own field rather than being inferred from LogTag.
	EchoQueryInAccept bool
	LogTag            string
}

// stopActiveQuery is the shared backend for /api/query/stop and
// /api/proxy/chat/stop (SP-059 Phase 1a consolidation). It encapsulates
// the "no active query → 200 already_completed" / "active →
// TriggerInterrupt + cancel subagents + 202 accepted" branching so both
// handlers stay byte-identical on the wire.
//
// The shared agent is interrupted and every active subagent is cancelled
// via runner.CancelSubagent. Without the subagent cancel, the primary
// unblocks but each subagent's ProcessQuery continues until natural
// completion — the user sees Stop do nothing for tens of seconds while
// work that should have been aborted keeps burning tokens.
//
// Returns cancelledSubagents so the caller can include it in the JSON
// payload (the /api/query handler does; the proxy handler historically
// didn't, but the unified path now does — that's the bug fix).
//
// alreadyCompleted is true when the caller can short-circuit with the
// 200 already_completed response (no active query, nothing to stop).
func (ws *ReactWebServer) stopActiveQuery(w http.ResponseWriter, r *http.Request, clientID, chatID string) (alreadyCompleted bool) {
	ws.mutex.RLock()
	ctx := ws.clientContexts[clientID]
	if ctx == nil || !ctx.hasActiveQueryForChat(chatID) {
		ws.mutex.RUnlock()
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status":            "ok",
			"already_completed": true,
			"timestamp":         time.Now().Unix(),
		})
		return true
	}
	ws.mutex.RUnlock()

	clientAgent, err := ws.getChatAgent(clientID, chatID)
	if err != nil {
		if isProviderConfigError(err) {
			writeProviderErr(w, err)
			return true // response written; caller should not write again
		}
		writeJSONErr(w, http.StatusInternalServerError, "agent_access_failed", fmt.Sprintf("Failed to access chat agent: %v", err))
		return true
	}

	clientAgent.TriggerInterrupt()
	ws.log().Info("query interrupt triggered",
		slog.String("chat_id", chatID),
		slog.String("client_id", clientID),
	)

	// SP-059 Phase 1a: cancel running subagents too. Without this the
	// primary's TriggerInterrupt unblocks its own loop but the
	// subagent's ProcessQuery continues until natural completion —
	// the user sees the Stop button do nothing for tens of seconds.
	cancelledSubagents := 0
	if runner := clientAgent.GetSubagentRunner(); runner != nil {
		for _, sub := range runner.GetActiveSubagents() {
			if runner.CancelSubagent(sub.ID) {
				cancelledSubagents++
			}
		}
	}
	ws.log().Info("active query stopped",
		slog.String("chat_id", chatID),
		slog.String("client_id", clientID),
		slog.Int("cancelled_subagents", cancelledSubagents),
	)

	writeJSON(w, http.StatusAccepted, map[string]interface{}{
		"accepted":            true,
		"mode":                "stop",
		"chat_id":             chatID,
		"timestamp":           time.Now().Unix(),
		"cancelled_subagents": cancelledSubagents,
	})
	return false
}

// chatQueryStatus is the shared backend for /api/query/status and
// /api/proxy/chat/status. Returns whether a query is currently active
// for (clientID, chatID). Both handlers wrap this with their own method
// gate and response payload — the lookup itself is byte-identical.
func (ws *ReactWebServer) chatQueryStatus(clientID, chatID string) bool {
	ws.mutex.RLock()
	ctx := ws.clientContexts[clientID]
	active := ctx != nil && ctx.hasActiveQueryForChat(chatID)
	ws.mutex.RUnlock()
	return active
}

// rollbackActiveQuery releases the active-query gate set in step 2 of
// runChatQuery. Called from error paths between the atomic set and the
// goroutine launch so the counter doesn't leak.
func (ws *ReactWebServer) rollbackActiveQuery(clientID, chatID string) {
	ws.mutex.Lock()
	defer ws.mutex.Unlock()
	if ws.activeQueries > 0 {
		ws.activeQueries--
	}
	if ctx := ws.clientContexts[clientID]; ctx != nil {
		ctx.setChatQueryActive(chatID, false, "")
	}
}

// runChatQuery is the unified backend for /api/query and /api/proxy/chat
// (post-Steer dispatch). It encapsulates the full query lifecycle:
//
//  1. Project-folder-root resolution (worktree-aware, then request default).
//  2. Atomic active-query check-and-set under ws.mutex (TOCTOU-safe).
//  3. Agent resolution OUTSIDE the lock — provider init can block.
//  4. Per-query overrides (provider / model / workspace_root /
//     system_prompt). Provider and model failures now return
//     writeJSONErr (400) instead of silently logging — this is the
//     fix that the proxy chat path was missing.
//  5. Shared-agent guard for daemon / CLI shared mode.
//  6. Slash-command dispatch (when AllowSlashCommands is true and the
//     input starts with /) with invocation-local output capture.
//  7. Async ProcessQueryWithContinuity goroutine with panic recovery,
//     cost recording, async state sync, and error/success log lines.
//
// On any pre-launch failure the function rolls back the active-query
// state it set in step 2 before returning, so callers never leak the
// gate counter.
//
// On success (after launching the goroutine) the function writes a
// 202 Accepted response. The /api/query caller historically echoes the
// submitted query text; the /api/proxy/chat caller does not — the
// distinction is preserved via opts.EchoQueryInAccept.
//
// logTag distinguishes log lines from the two callers so existing
// log-grep workflows keep working. The function deliberately does NOT
// write method-not-allowed — that's the caller's job (so they can
// return 405 with their own log prefix).
func (ws *ReactWebServer) runChatQuery(
	w http.ResponseWriter,
	r *http.Request,
	clientID, chatID, query string,
	opts chatQueryOptions,
) {
	logTag := opts.LogTag
	if logTag == "" {
		logTag = "runChatQuery"
	}
	if ws.rejectWhileStopping(w, clientID, chatID) {
		return
	}
	ws.markUserActivity()

	// Resolve project folder with worktree awareness - check if chat has a worktree path
	projectFolder := ws.resolveProjectFolderForChat(clientID, chatID)
	if projectFolder == "" {
		projectFolder = ws.getProjectFolderForRequest(r)
	}

	ws.mutex.Lock()
	ctx := ws.clientContexts[clientID]
	if ctx == nil {
		ws.mutex.Unlock()
		writeJSONErr(w, http.StatusBadRequest, "client_context_not_found", "Client context not found")
		return
	}
	if ctx.hasActiveQueryForChat(chatID) {
		ws.mutex.Unlock()
		writeJSONErr(w, http.StatusConflict, "query_in_progress", "A query is already running for this chat")
		return
	}
	// Project folder gate (SP-142 §3): one project folder, one runner. The chats of a
	// client context share the same file tree, so a query from another chat
	// must not start concurrently — the client gets a machine-readable busy
	// payload naming the running chat so it can offer send-anyway queueing.
	// The wire mirrors the 142.1 mode_mismatch 409 (error/code) plus the
	// running-chat fields the protocol names.
	if busy := ctx.busyChatInProjectFolder(chatID); busy != nil {
		busy.mu.RLock()
		runningChatID := busy.ID
		runningChatName := busy.Name
		busy.mu.RUnlock()
		ws.mutex.Unlock()
		ws.log().Info("project folder busy, rejecting cross-chat query",
			slog.String("chat_id", chatID),
			slog.String("running_chat_id", runningChatID),
		)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"error":             fmt.Sprintf("Another chat (%s) is working in this project folder", runningChatName),
			"code":              "project_folder_busy",
			"running_chat_id":   runningChatID,
			"running_chat_name": runningChatName,
		})
		return
	}
	// Atomically mark the query as active while still holding the lock so
	// a concurrent request for the same chat cannot also pass the check.
	// Releasing the lock between the check and the set would create a
	// TOCTOU race where two requests could both enter the query
	// goroutine and corrupt the same agent's state.
	ws.queryCount++
	ws.activeQueries++
	ctx.setChatQueryActive(chatID, true, query)
	ws.mutex.Unlock()

	// Resolve the agent AFTER the active-query lock is released. Creating
	// an agent may block (config load, provider init), and holding ws.mutex
	// during that would serialize all incoming queries across all chats.
	clientAgent, err := ws.getChatAgent(clientID, chatID)
	if err != nil {
		ws.rollbackActiveQuery(clientID, chatID)

		if isProviderConfigError(err) {
			writeProviderErr(w, err)
		} else {
			writeJSONErr(w, http.StatusInternalServerError, "agent_initialization_failed", fmt.Sprintf("failed to initialize chat agent: %v", err))
		}
		return
	}

	// Apply per-query overrides: provider, model.
	// On failure, return an error to the client instead of silently
	// proceeding with the wrong provider/model — the user's query would
	// run against an unexpected model with no indication.
	if opts.Provider != "" {
		cm := ws.getConfigManager(r, w)
		if cm != nil {
			// Enrich custom providers from disk before mapping — the config
			// manager may not have them loaded if it was created via fallback.
			cm.EnrichCustomProviders()
			providerType, mapErr := cm.MapStringToClientType(opts.Provider)
			if mapErr != nil {
				ws.rollbackActiveQuery(clientID, chatID)
				writeJSONErr(w, http.StatusBadRequest, "invalid_provider",
					fmt.Sprintf("Invalid provider %q: %v", opts.Provider, mapErr))
				return
			}
			if serr := clientAgent.SetProvider(providerType); serr != nil {
				ws.rollbackActiveQuery(clientID, chatID)
				writeJSONErr(w, http.StatusBadRequest, "provider_switch_failed",
					fmt.Sprintf("Failed to switch to provider %q: %v", opts.Provider, serr))
				return
			}
		}
	}
	if opts.Model != "" {
		if err := clientAgent.SetModel(opts.Model); err != nil {
			ws.rollbackActiveQuery(clientID, chatID)
			writeJSONErr(w, http.StatusBadRequest, "model_switch_failed",
				fmt.Sprintf("Failed to switch to model %q: %v", opts.Model, err))
			return
		}
	}

	// Apply per-query project folder override
	if opts.ProjectFolder != "" {
		projectFolder = opts.ProjectFolder
	}

	// Apply per-query system prompt override (session-scoped, resets after query not needed)
	if opts.SystemPrompt != "" {
		clientAgent.SetSystemPrompt(opts.SystemPrompt)
	}

	// Shared-agent guard: in shared mode the CLI and WebUI share one Agent.
	// If the CLI is mid-query, reject immediately so the user gets a clear
	// "busy" message instead of a 500 or silent timeout.
	if ws.IsSharedMode() && clientAgent.IsQueryInProgress() {
		ws.rollbackActiveQuery(clientID, chatID)
		writeJSONErr(w, http.StatusConflict, "agent_busy",
			"The terminal is currently processing a query. Try again in a moment.")
		return
	}

	// Slash-command safety gate (SP-114 Phase 2). Validate BEFORE launching
	// the goroutine so an unsafe command returns 400 synchronously rather
	// than racing with the 202 Accepted written at the end of this function.
	// Writing the error from inside the goroutine after the parent has
	// already returned 202 causes a double-write on the ResponseWriter.
	var slashCmdSafe bool
	var slashRegistry *agent_commands.CommandRegistry
	if opts.AllowSlashCommands {
		slashRegistry = agent_commands.NewCommandRegistry()
		if slashRegistry.IsSlashCommand(query) {
			parts := strings.Fields(strings.TrimSpace(query))
			var headCmd string
			if len(parts) > 0 {
				headCmd = strings.TrimPrefix(parts[0], "/")
			}
			if headCmd != "" {
				if cmd, ok := slashRegistry.GetCommand(headCmd); ok {
					slashCmdSafe = agent_commands.IsSafeDuringSteer(cmd, parts[1:])
				}
			}
			if !slashCmdSafe {
				ws.rollbackActiveQuery(clientID, chatID)
				writeJSONErr(w, http.StatusBadRequest, "command_not_safe",
					"Command /"+headCmd+" is not safe to run from the WebUI. Use the CLI or the /api/command/execute safe surface.")
				return
			}
		}
	}

	// The tool limit is set on the agent only once nothing else can refuse
	// the request: in shared mode the agent is the CLI's too.
	var queryTools []string
	if len(opts.Tools) > 0 {
		queryTools = clientAgent.SetQueryTools(opts.Tools)
		if len(queryTools) == 0 {
			ws.rollbackActiveQuery(clientID, chatID)
			writeJSONErr(w, http.StatusBadRequest, "no_known_tools",
				"None of the named tools exist in this build")
			return
		}
	}

	// Run the query asynchronously. The web UI consumes progress and completion via WebSocket.
	//
	// Defer-recover: ProcessQueryWithContinuity can panic on malformed LLM
	// output or upstream provider failures. Without a recover here, a panic
	// would skip the deferred activeQueries decrement and chatQueryActive
	// reset, leaving the client permanently stuck in a "running" state and
	// leaking the activeQueries counter (which gates future requests).
	go func() {
		defer func() {
			if queryTools != nil {
				clientAgent.SetQueryTools(nil)
			}
			if recovered := recover(); recovered != nil {
				ws.log().Error("panic in query goroutine",
					slog.String("handler", logTag),
					slog.String("chat_id", chatID),
					slog.Any("panic", recovered),
				)
			}
			ws.mutex.Lock()
			if ws.activeQueries > 0 {
				ws.activeQueries--
			}
			if ctx := ws.clientContexts[clientID]; ctx != nil {
				ctx.setChatQueryActive(chatID, false, "")
			}
			ws.mutex.Unlock()
		}()
		startedAt := time.Now()

		// Slash-command dispatch (SP-114 Phase 2). The safety gate was
		// already validated synchronously above (slashCmdSafe). Here we
		// only enter this branch for commands that passed that check.
		// Reuse the same registry instance created during validation.
		registry := slashRegistry
		if slashCmdSafe {
			queryEventData := events.QueryStartedEvent(
				query,
				clientAgent.GetProvider(),
				clientAgent.GetModel(),
			)
			ws.publishClientEventWithChat(clientID, chatID, events.EventTypeQueryStarted, queryEventData)

			clientAgent.SetProjectFolder(projectFolder)

			// Route command output through an invocation-local pipe. This avoids
			// mutating process-global os.Stdout and allows slash commands from
			// different clients to execute concurrently.
			capturedOutput, err := captureCommandOutput(
				ws.log(), logTag, registry, query, clientAgent, nil, false,
			)
			trimmed := strings.TrimSpace(query)

			// Sync state asynchronously so the query goroutine can proceed
			// to publish events without waiting for the state export.
			utils.SafeGo(ws.log(), "slash-command state sync", func() {
				if err := ws.syncAgentStateForClientWithChat(clientID, chatID); err != nil {
					ws.log().Error("async state sync failed",
						slog.String("handler", logTag),
						slog.String("chat_id", chatID),
						slog.Any("err", err),
					)
				}
			}, slog.String("handler", logTag), slog.String("chat_id", chatID)) // Send any captured output as a stream chunk before reporting
			// success or error, so the user sees what the command printed.
			if capturedOutput != "" {
				ws.publishClientEventWithChat(clientID, chatID, events.EventTypeStreamChunk, events.StreamChunkEvent(
					fmt.Sprintf("\n%s\n\n%s", trimmed, capturedOutput),
					"assistant_text",
				))
			}

			if err != nil {
				ws.log().Error("slash command failed",
					slog.String("handler", logTag),
					slog.String("chat_id", chatID),
					slog.Any("err", err),
				)
				if capturedOutput == "" {
					ws.publishClientEventWithChat(clientID, chatID, events.EventTypeStreamChunk, events.StreamChunkEvent(
						fmt.Sprintf("Executed command: `%s`\n", trimmed),
						"assistant_text",
					))
				}
				ws.publishClientEventWithChat(clientID, chatID, events.EventTypeError, terminalErrorEvent("Slash command failed", err))
				return
			}

			if capturedOutput == "" {
				ws.publishClientEventWithChat(clientID, chatID, events.EventTypeStreamChunk, events.StreamChunkEvent(
					fmt.Sprintf("Executed command: `%s`\n", trimmed),
					"assistant_text",
				))
			}
			queryCompletedData := events.QueryCompletedEvent(
				query,
				fmt.Sprintf("Executed command: %s", trimmed),
				0,
				0,
				time.Since(startedAt),
			)
			ws.publishClientEventWithChat(clientID, chatID, events.EventTypeQueryCompleted, queryCompletedData)
			return
		}

		ws.log().Info("query started",
			slog.String("handler", logTag),
			slog.String("chat_id", chatID),
			slog.String("provider", clientAgent.GetProvider()),
			slog.String("model", clientAgent.GetModel()),
		)
		queryStart := time.Now()
		clientAgent.SetProjectFolder(projectFolder)
		_, err := clientAgent.ProcessQueryWithContinuityAs(agent.QuerySourceWebUI, query)
		queryDuration := time.Since(queryStart)

		recordQueryCost(clientAgent, chatID)
		ws.syncChatStateAsync(clientID, chatID, logTag)

		if errors.Is(err, agent.ErrRunInterrupted) {
			// Stopped, not failed: close the turn for every viewer without an
			// error banner.
			ws.log().Info("query stopped",
				slog.String("handler", logTag),
				slog.String("chat_id", chatID),
				slog.Duration("duration", queryDuration),
			)
			stopped := events.QueryCompletedEvent(query, "", 0, 0, queryDuration)
			stopped["status"] = "interrupted"
			ws.publishClientEventWithChat(clientID, chatID, events.EventTypeQueryCompleted, stopped)
		} else if err != nil {
			ws.log().Error("query failed",
				slog.String("handler", logTag),
				slog.String("chat_id", chatID),
				slog.Duration("duration", queryDuration),
				slog.Any("err", err),
			)
			ws.publishClientEventWithChat(clientID, chatID, events.EventTypeError, terminalErrorEvent("Query failed", err))
		} else {
			// Success-path log: lets operators see that the provider responded
			// and at what cost. Without this the log goes silent after the
			// "query started" line and the server looks hung.
			ws.log().Info("query completed",
				slog.String("handler", logTag),
				slog.String("chat_id", chatID),
				slog.Duration("duration", queryDuration),
				slog.Int("prompt_tokens", clientAgent.GetPromptTokens()),
				slog.Int("completion_tokens", clientAgent.GetCompletionTokens()),
				slog.Any("total_cost", clientAgent.GetTotalCost()),
			)
		}
	}()

	resp := map[string]interface{}{
		"accepted":  true,
		"chat_id":   chatID,
		"timestamp": time.Now().Unix(),
	}
	// Preserve the per-endpoint wire contract: /api/query echoes the
	// submitted query text; /api/proxy/chat does not.
	if opts.EchoQueryInAccept {
		resp["query"] = query
	}
	if queryTools != nil {
		resp["tools"] = queryTools
	}
	writeJSON(w, http.StatusAccepted, resp)
}

// recordQueryCost books the usage a has accrued since its last booking. The
// agent's cost and token figures are running totals for the conversation, so
// booking them as-is after every turn would count each earlier turn again.
// Usage is booked per role: the per-role deltas
// sum to the overall delta, so the persistent cost ledger attributes spend to
// the model role each call served while recording the same total cost.
func recordQueryCost(a *agent.Agent, chatID string) {
	providerName := a.GetProvider()
	billingType := resolveBillingTypeForProvider(providerName)
	for _, u := range a.TakeUnbookedUsageByRole() {
		GetCostStore().RecordCostWithRole(
			providerName,
			a.GetModel(),
			a.GetSessionID(),
			chatID,
			a.GetSessionName(),
			a.GetProjectFolder(),
			billingType,
			u.Role,
			u.PromptTokens,
			u.CompletionTokens,
			u.ChargedCost,
			u.TokenCost,
		)
	}
}

// syncChatStateAsync refreshes the chat's stored snapshot — what a reload or
// chat switch shows — off the calling goroutine: ExportState can take seconds
// for a large conversation.
func (ws *ReactWebServer) syncChatStateAsync(clientID, chatID, logTag string) {
	utils.SafeGo(ws.log(), "state sync", func() {
		if err := ws.syncAgentStateForClientWithChat(clientID, chatID); err != nil {
			ws.log().Error("async state sync failed",
				slog.String("handler", logTag),
				slog.String("chat_id", chatID),
				slog.Any("err", err),
			)
		}
	}, slog.String("handler", logTag), slog.String("chat_id", chatID))
}

// watchWakeupTurns gives a chat agent's self-started resume turns the same
// wrap-up as a turn started through the API: cost booked and the chat's
// snapshot refreshed, so the turn survives a reload.
func (ws *ReactWebServer) watchWakeupTurns(a *agent.Agent, clientID, chatID string) {
	a.SetWakeupDoneFn(func(error) {
		chat := a.GetChatID()
		if chat == "" {
			chat = chatID
		}
		recordQueryCost(a, chat)
		ws.syncChatStateAsync(clientID, chat, "wakeup")
	})
}

// terminalErrorEvent is an error event that ends the chat's query. The
// "terminal" flag tells clients this error closes the turn; error frames
// without it (transport, settings, subagent errors) are informational and
// must not flip a running chat to idle.
func terminalErrorEvent(message string, err error) map[string]interface{} {
	data := events.ErrorEvent(message, err)
	data["terminal"] = true
	return data
}
