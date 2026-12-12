import { SkeletonText, type TodoItem } from '@sprout/ui';
import { Zap, AlertTriangle, ListTodo, Clock } from 'lucide-react';
import type { QueryProgress } from '../../types/app';
import type { ToolExecution } from './types';
import { copy } from '../../config/copy';

interface ChatFooterProps {
  queryProgress: QueryProgress | null;
  isProcessing: boolean;
  filteredToolExecutions: ToolExecution[];
  lastError: string | null;
  /** SP-142 §3 busy notice — see ChatProps.projectFolderBusy. */
  projectFolderBusy?: { runningChatId: string; runningChatName: string } | null;
  onSendAnyway?: (message: string) => void;
  onDismissBusy?: () => void;
  /** The composer's current draft — the send-anyway action queues it. */
  pendingDraft?: string;
  showExpiredSessionRecovery: boolean;
  handleReloadWithoutSSHPath: () => void;
  currentTodos?: TodoItem[];
}

export function ChatFooter({
  queryProgress,
  isProcessing,
  filteredToolExecutions,
  lastError,
  projectFolderBusy,
  onSendAnyway,
  onDismissBusy,
  pendingDraft,
  showExpiredSessionRecovery,
  handleReloadWithoutSSHPath,
  currentTodos,
}: ChatFooterProps): JSX.Element {
  const activeTodo = isProcessing && currentTodos?.find((t) => t.status === 'in_progress');
  const activeTodoLabel = activeTodo ? activeTodo.activeForm || activeTodo.content : null;
  // ToolTimelineBar is always mounted (it owns its own visibility), but the
  // processing-indicator guard below still needs to know whether any tool
  // execution is present so it doesn't render a skeleton alongside the bar.
  const hasToolsToShow = filteredToolExecutions.length > 0;
  const elements: JSX.Element[] = [];

  if (queryProgress) {
    elements.push(
      <div key="progress" className="query-progress" data-testid="chat-query-progress">
        <div className="progress-header">
          <span className="progress-icon">
            <Zap size={14} />
          </span>
          <span className="progress-text">{queryProgress.message || 'Processing...'}</span>
        </div>
        {queryProgress.details != null && (
          <div className="progress-details">
            {typeof queryProgress.details === 'string' || typeof queryProgress.details === 'number'
              ? String(queryProgress.details)
              : null}
          </div>
        )}
      </div>,
    );
  }

  if (isProcessing && !hasToolsToShow && !queryProgress) {
    elements.push(
      <div
        key="processing"
        className="processing-indicator"
        role="status"
        aria-label={copy('processing.request')}
        data-testid="chat-processing"
      >
        <div className="processing-content">
          {activeTodoLabel ? (
            <div className="processing-active-task" aria-live="polite">
              <ListTodo size={12} className="processing-active-task-icon" />
              <span className="processing-active-task-text">{activeTodoLabel}</span>
            </div>
          ) : null}
          <SkeletonText lines={2} gap="6px" lineHeight="14px" lastLineWidth="40%" />
          <span className="sr-only">
            {activeTodoLabel ? `Processing: ${activeTodoLabel}` : 'Processing your request...'}
          </span>
        </div>
      </div>,
    );
  }

  if (projectFolderBusy) {
    elements.push(
      <div key="project-folder-busy" className="project-folder-busy-indicator" data-testid="project-folder-busy-notice">
        <span className="project-folder-busy-icon">
          <Clock size={14} />
        </span>
        <span className="project-folder-busy-text">
          {onSendAnyway
            ? `Another chat (${projectFolderBusy.runningChatName}) is working in this project folder — send anyway queues after it.`
            : `Another chat (${projectFolderBusy.runningChatName}) is working in this project folder — your message is queued and sends when it finishes.`}
        </span>
        {onSendAnyway && pendingDraft?.trim() ? (
          <button
            type="button"
            className="project-folder-busy-send-anyway"
            data-testid="project-folder-busy-send-anyway"
            onClick={() => onSendAnyway(pendingDraft)}
          >
            Send anyway
          </button>
        ) : null}
        {onDismissBusy ? (
          <button
            type="button"
            className="project-folder-busy-dismiss"
            data-testid="project-folder-busy-dismiss"
            aria-label={copy('dismiss.busy.notice')}
            onClick={onDismissBusy}
          >
            ×
          </button>
        ) : null}
      </div>,
    );
  }

  if (lastError) {
    elements.push(
      <div key="error" className="error-indicator" data-testid="chat-error">
        <div className="error-content">
          <div className="error-icon">
            <AlertTriangle size={14} />
          </div>
          <div className="error-text">{lastError}</div>
          {showExpiredSessionRecovery ? (
            <div className="error-actions">
              <button type="button" className="error-recovery-btn" onClick={handleReloadWithoutSSHPath}>
                Reload Without SSH Path
              </button>
            </div>
          ) : null}
        </div>
      </div>,
    );
  }

  return elements.length === 1 ? elements[0] : <>{elements}</>;
}
