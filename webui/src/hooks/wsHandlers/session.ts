import type { Message } from '@sprout/ui';
import type {
  CompactCompletedData,
  CompactStartedData,
  ContextManagementDiagnosticData,
  MetricsUpdateData,
  ProviderNoCredentialData,
  RateLimitedData,
  ProjectFolderChangedData,
} from '@sprout/events';
import { getWebUIClientId } from '../../services/clientSession';
import { notifyIfHidden } from '../../services/desktopNotify';
import { resolveCopy } from '../../copy/resolve';
import { LSPClientService } from '../../services/lspClientService';
import { notificationBus } from '../../services/notificationBus';
import { debugLog } from '../../utils/log';
import { appendCappedLog } from '../../utils/logCap';
import { createLogEntry, type EventHandlerContext } from '../webSocketEventHelpers';
import { dispatchProjectFolderChanged } from '../../services/projectFolderEvents';

// Handle metrics_update event
export const handleMetricsUpdate = (ctx: EventHandlerContext): void => {
  const { event, setState, pendingProviderChangeRef, pendingProviderChangeValueRef } = ctx;
  const logEntry = createLogEntry(event);
  logEntry.category = 'system';
  logEntry.level = 'info';
  const data = (event.data ?? {}) as MetricsUpdateData;

  if (pendingProviderChangeRef.current && data.provider === pendingProviderChangeValueRef.current) {
    pendingProviderChangeRef.current = false;
    pendingProviderChangeValueRef.current = null;
  }

  // Seed reports metrics after each model call. Text streamed after this
  // belongs to the next step; without a break it ran on from the previous
  // one ("DONEThe edit is complete…").
  const raw = (event.data ?? {}) as Record<string, unknown>;
  const depth = Number(raw.subagent_depth ?? 0);
  const endsStep = typeof raw.iteration === 'number' && !(Number.isFinite(depth) && depth > 0);

  setState((prev) => ({
    provider: String(data.provider || prev.provider),
    model: String(data.model || prev.model),
    stats: { ...prev.stats, ...data },
    logs: appendCappedLog(prev.logs, logEntry),
    ...(endsStep ? { messages: endStepParagraph(prev.messages) } : {}),
  }));
};

/** Ends the running answer's paragraph if it ends in text, so a later step starts a new one. */
function endStepParagraph(messages: Message[]): Message[] {
  const last = messages[messages.length - 1];
  if (!last || last.type !== 'assistant' || last.isSubagentRun) return messages;
  if (!last.content.trim() || last.content.endsWith('\n')) return messages;
  return [...messages.slice(0, -1), { ...last, content: `${last.content}\n\n` }];
}

// Handle project_folder_changed event
//
// When the project folder changes (e.g. switching to a git worktree via the
// Worktrees panel), we refresh workspace-dependent UI in place instead of
// doing a hard page reload.  A reload destroys all in-memory React state
// (chat messages, open files, terminal sessions) and in service mode the
// per-client server context is re-initialised from ws.projectFolder — which,
// combined with the old unconditional reload, caused the "lands in home
// directory" bug.
//
// The in-place refresh does three things:
//   1. Tears down cached LSP clients (their WebSocket URLs are keyed by the
//      old project folder).
//   2. Clears the recentLogs cache in React state so stale data
//      from the previous project folder doesn't linger.
//   3. Dispatches a `sprout:project-folder-changed` DOM event so other components
//      (ProjectFolderBar, FileBrowser, editor tabs, etc.) can re-fetch fresh data
//      from the server's new project folder.
export const handleProjectFolderChanged = (ctx: EventHandlerContext): void => {
  const { event, setState } = ctx;
  const data = (event.data ?? {}) as ProjectFolderChangedData;
  debugLog('[projectFolder] Project folder changed:', data);

  // Only react to events targeting this client (or broadcasts without a
  // client_id).
  if (data.client_id && String(data.client_id) !== getWebUIClientId()) {
    return;
  }

  const logEntry = createLogEntry(event);
  logEntry.category = 'system';
  logEntry.level = 'info';

  // Tear down cached LSP clients whose connections reference the old project folder.
  try {
    LSPClientService.getInstance().cleanup();
  } catch (err) {
    debugLog('[projectFolder] LSP cleanup failed:', err);
  }

  // Clear workspace-derived caches so they re-fetch from the new root.
  // (recentFiles state was removed with the dead recents pipeline; the
  // palette's recents are workspace-scoped in localStorage and don't need
  // clearing — the bucket IS the project folder.)
  setState((prev) => ({
    recentLogs: [],
    logs: appendCappedLog(prev.logs, logEntry),
  }));

  // Notify other components to refresh their workspace-dependent data.
  const projectFolder = (data as Record<string, unknown>).project_folder;
  const daemonRoot = (data as Record<string, unknown>).daemon_root;
  dispatchProjectFolderChanged({
    projectFolder: typeof projectFolder === 'string' ? projectFolder : '',
    daemonRoot: typeof daemonRoot === 'string' ? daemonRoot : '',
  });
};

/**
 * Handles context_management_diagnostic events: per-iteration telemetry
 * from the agent's context-management layer (cache hit rate, reserved
 * budget slices, iteration counter). The backend emits one of these per
 * OnIteration callback so SP-066's substitution/rollup behavior can be
 * observed live. We keep it out of the chat transcript and out of the
 * Logs pane — the structured Stats card is the right home — but still
 * log it at debug level so engineers can inspect from the console when
 * investigating context pressure.
 */
export const handleContextManagementDiagnostic = (ctx: EventHandlerContext): void => {
  const { event } = ctx;
  const data = (event.data ?? {}) as ContextManagementDiagnosticData;
  debugLog('[context_diag]', {
    iteration: data.iteration,
    currentTokens: data.current_tokens,
    maxTokens: data.max_tokens,
    cacheHitRate: data.cache_hit_rate,
    cachedTokens: data.cached_tokens,
    promptTokens: data.prompt_tokens,
    cacheWriteTokens: data.cache_write_tokens,
  });
};

// Handle provider_no_credential. The backend switched to a provider whose
// API key is missing; without this toast the failure is silent until the
// model errors out. The action jumps to Settings → Providers.
export const handleProviderNoCredential = (ctx: EventHandlerContext): void => {
  const { event, setState } = ctx;
  const logEntry = createLogEntry(event);
  logEntry.category = 'system';
  logEntry.level = 'error';
  const data = (event.data ?? {}) as ProviderNoCredentialData;
  setState((prev) => ({
    logs: appendCappedLog(prev.logs, logEntry),
  }));
  notificationBus.notify(
    'error',
    'Provider credential missing',
    data.message || `Provider "${data.provider}" has no API key configured.`,
    8000,
    {
      label: 'Open settings',
      onClick: () => {
        window.dispatchEvent(new CustomEvent('sprout:open-settings-focus', { detail: { focus: 'provider' } }));
      },
    },
  );
};

// Handle rate_limited (approval broker backoff). Informs the user why the
// stream stalled and that a retry is scheduled — without it a mid-turn
// backoff looks like a hang.
export const handleRateLimited = (ctx: EventHandlerContext): void => {
  const { event, setState } = ctx;
  const logEntry = createLogEntry(event);
  logEntry.category = 'system';
  logEntry.level = 'warning';
  const data = (event.data ?? {}) as RateLimitedData;
  setState((prev) => ({
    logs: appendCappedLog(prev.logs, logEntry),
  }));
  const retrySecs = Math.max(1, Math.round((data.retry_after_ms ?? 0) / 1000));
  notificationBus.notify(
    'warning',
    'Rate limited',
    `${data.provider || 'Provider'} rate limit hit (attempt ${data.attempt ?? '?'}/${data.max_attempts ?? '?'}) — retrying in ~${retrySecs}s.`,
    Math.min(10000, retrySecs * 1000 + 2000),
  );
  notifyIfHidden(resolveCopy('agent.name'), 'Rate limited — retrying');
};

// Handle compact lifecycle events. Compaction rewrites the middle of the
// conversation; surfacing start/complete keeps the transcript gap from
// looking like lost messages. Failures are toasts, successes are log-only
// (the compaction summary itself arrives as a chat message).
export const handleCompactStarted = (ctx: EventHandlerContext): void => {
  const { event, setState } = ctx;
  const logEntry = createLogEntry(event);
  logEntry.category = 'system';
  logEntry.level = 'info';
  const data = (event.data ?? {}) as CompactStartedData;
  setState((prev) => ({
    logs: appendCappedLog(prev.logs, logEntry),
  }));
  debugLog('[compact] started:', data.source, data.message_count, 'messages');
};

export const handleCompactCompleted = (ctx: EventHandlerContext): void => {
  const { event, setState } = ctx;
  const logEntry = createLogEntry(event);
  logEntry.category = 'system';
  const data = (event.data ?? {}) as CompactCompletedData;
  if (data.success) {
    logEntry.level = 'info';
    setState((prev) => ({ logs: appendCappedLog(prev.logs, logEntry) }));
    return;
  }
  logEntry.level = 'error';
  setState((prev) => ({ logs: appendCappedLog(prev.logs, logEntry) }));
  notificationBus.notify(
    'error',
    'Compaction failed',
    data.error || 'Context compaction did not complete; the conversation is unchanged.',
    8000,
  );
};

// Handle project_folder_patch event (log-only; full VFS integration is a follow-up).
// Redact file contents from the log entry — project_folder_patch carries the full
// written `content`, which may include secrets/PII and should not persist in
// React state. Only path/action/seq are safe to log.
export const handleProjectFolderPatch = (ctx: EventHandlerContext): void => {
  const { event, setState } = ctx;
  const raw = (event.data ?? {}) as { path?: unknown; action?: unknown; seq?: unknown; content?: unknown };
  const logEntry = createLogEntry({
    ...event,
    data: { path: String(raw.path ?? ''), action: String(raw.action ?? ''), seq: raw.seq },
  });
  logEntry.category = 'file';
  logEntry.level = 'info';
  setState((prev) => ({ logs: appendCappedLog(prev.logs, logEntry) }));
  debugLog('[projectFolder] Patch:', String(raw.path ?? ''));
};
