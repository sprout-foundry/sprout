import { MessageBubble, MessageSegments, MessageContent, Collapsible } from '@sprout/ui';
import { AlertTriangle, BrainCircuit, Bot, GitFork, History, RefreshCw, Square } from 'lucide-react';
import { memo } from 'react';
import { chatErrorText } from './chatError';
import { ToolDetailInline } from './ToolDetailInline';
import './MessageItem.css';
import type { ContextSubagentRun } from '../contextPanel/types';
import type { Message, ToolExecution } from './types';
import { copy } from '../../config/copy';

interface MessageItemProps {
  message: Message;
  /** The tool whose inline detail is open (at most one per transcript). */
  activeToolDetail?: ToolExecution | null;
  /** The delegated run behind activeToolDetail, when it is a subagent call. */
  activeSubagentRun?: ContextSubagentRun;
  /** Toggle the inline detail (re-press collapses; another pill swaps). */
  onToolDetailToggle?: (toolId: string) => void;
  findMatchingToolExecution: (toolName: string) => ToolExecution | undefined;
  /**
   * Status lookup that spans ALL tool executions, not just the current
   * query's. Decides whether a tool segment renders as the running pill
   * or the completed footnote — if this falls back to undefined for a
   * past-query tool, the badge regresses to the pill and visibly flickers.
   */
  getToolStatus: (toolId: string) => ToolExecution['status'] | undefined;
  formatTime: (date: Date) => string;
  /**
   * SP-071-3: zero-based index of this message in the chat history.
   * Passed through to MessageBubble for data-message-index attribute.
   */
  messageIndex?: number;
  /**
   * SP-076: display verbosity for inter-tool narration filtering.
   * `compact` hides short narration messages between tool calls;
   * `default` shows everything (no filtering);
   * `verbose` shows everything with reasoning expanded inline.
   */
  outputVerbosity?: 'compact' | 'default' | 'verbose';
  /**
   * SP-076: whether this message is followed by another assistant
   * message in the chat history. When true, the message is mid-conversation
   * (narration between tool calls or interim reasoning), not the terminal
   * answer. Used by `compact` mode to hide inter-tool narration.
   */
  hasNextAssistantMessage?: boolean;
  /**
   * Fork support: 1-based index of this user message for session forking.
   * Only set for user messages that can be forked from.
   */
  breakpointIndex?: number;
  /**
   * Fork support: callback invoked when the fork button is clicked.
   * Receives the 1-based breakpoint index.
   */
  onForkAtBreakpoint?: (breakpointIndex: number) => void;
  /** Fork support: true while a fork is in-flight to disable the button. */
  isForking?: boolean;
}

function StoppedMarker() {
  return (
    <div className="message-stopped">
      <Square size={10} aria-hidden="true" />
      Stopped
    </div>
  );
}

export const MessageItem = memo(function MessageItem({
  message,
  activeToolDetail,
  activeSubagentRun,
  onToolDetailToggle,
  findMatchingToolExecution,
  getToolStatus,
  formatTime,
  messageIndex,
  outputVerbosity = 'default',
  hasNextAssistantMessage = false,
  breakpointIndex,
  onForkAtBreakpoint,
  isForking = false,
}: MessageItemProps) {
  // Suppress empty bubbles. Session restore replays the assistant turn
  // boundaries verbatim, including tool-only turns whose persisted
  // `content` is "" — those would otherwise render as a bubble with
  // nothing but a timestamp and a copy button, looking broken. We only
  // drop the row when there is truly nothing to render: no prose, no
  // tool segments (toolRefs), and no reasoning to expand. Tool-only
  // turns with at least one toolRef still render so the user can see
  // the [tool] footnotes that closed the turn. Same guard for user
  // turns — defensive, since the restore path also yields empty user
  // content in rare cases.
  const hasContent = !!message.content && message.content.trim().length > 0;
  const hasReasoning = !!message.reasoning && message.reasoning.trim().length > 0;
  const hasToolRefs = !!message.toolRefs && message.toolRefs.length > 0;
  // Subagent-run messages start with empty content/reasoning on spawn
  // and accumulate output over time. Don't suppress them — the Collapsible
  // header (persona name) always renders even before the first output line.
  const isSubagentRun = !!message.isSubagentRun;
  // Auto-resume (wakeup) marker: a user-side line Sprout itself generated
  // ("Looking into …") when a background task finished. Style it as a
  // system indicator, not user input — it reads like the user typed it but
  // the user did not.
  const isAutoResume = message.type === 'user' && !!message.autoResume;
  if (!hasContent && !hasReasoning && !hasToolRefs && !isSubagentRun) {
    // For assistant messages, don't vanish entirely — render a minimal
    // "(no response text)" indicator so the user can see a turn happened.
    // Session restore may produce these when tool_start events were lost
    // during a reconnect or chat switch, leaving the message with no
    // toolRefs and empty content. Vanishing silently confuses the user
    // ("where did the response go?") — a visible placeholder is better.
    if (message.type === 'assistant') {
      return (
        <MessageBubble
          type={message.type}
          ariaLabel="assistant message"
          timestamp={formatTime(message.timestamp)}
          persona={message.persona}
          depth={message.subagentDepth}
          dataMessageIndex={messageIndex}
        >
          {message.stopped ? (
            <StoppedMarker />
          ) : (
            <span className="empty-assistant-placeholder">(no response text)</span>
          )}
        </MessageBubble>
      );
    }
    return null;
  }

  // SP-076 compact mode: hide short narration messages that sit between
  // tool calls. These are the "Let me check..." interjections the model
  // emits before each tool invocation — useful in `verbose` for debugging,
  // noisy in `compact`. Heuristic: assistant message with toolRefs AND
  // short prose (< 120 chars) AND not the terminal answer (more
  // assistant messages follow). The terminal answer always renders even
  // if short, because there's no `hasNextAssistantMessage`.
  const isInterToolNarration =
    message.type === 'assistant' &&
    hasToolRefs &&
    hasContent &&
    message.content.length < 120 &&
    hasNextAssistantMessage;
  if (outputVerbosity === 'compact' && isInterToolNarration) {
    return null;
  }
  return (
    <MessageBubble
      type={message.type}
      ariaLabel={isAutoResume ? 'background task auto-resume' : `${message.type} message`}
      className={isAutoResume ? 'message--auto-resume' : undefined}
      copyText={message.content}
      timestamp={formatTime(message.timestamp)}
      persona={message.persona}
      depth={message.subagentDepth}
      dataMessageIndex={messageIndex}
    >
      {message.type === 'user' && breakpointIndex != null && onForkAtBreakpoint && (
        <button
          className="message-fork-btn"
          onClick={(e) => {
            e.stopPropagation();
            onForkAtBreakpoint(breakpointIndex);
          }}
          title={isForking ? 'Forking...' : 'Fork from here'}
          aria-label={`Fork session at breakpoint ${breakpointIndex}`}
          disabled={isForking}
        >
          <GitFork size={14} />
        </button>
      )}
      {message.type === 'assistant' ? (
        <>
          {isSubagentRun && (
            // Inline subagent run: rendered as a collapsible section in
            // the chat flow. The subagent's streaming output lines
            // accumulate in the `reasoning` field. Running (incomplete)
            // runs default to open so the user sees live progress;
            // completed runs default to collapsed.
            <Collapsible
              title={message.subagentPersona ? `${message.subagentPersona} (subagent)` : 'Subagent'}
              icon={<Bot size={13} />}
              defaultOpen={!message.subagentRunComplete}
              ariaLabel={message.subagentPersona ? `${message.subagentPersona} subagent output` : 'Subagent output'}
              className="reasoning-block subagent-run-block"
            >
              <div className="reasoning-content">
                <MessageContent content={message.reasoning || ''} />
              </div>
            </Collapsible>
          )}
          {!isSubagentRun && message.reasoning && message.reasoning.trim() && (
            // SP-076: verbose mode expands reasoning inline instead of
            // hiding it behind a <details>{copy('toggle.audit.gap.1.migrated')}
            // to the shared <Collapsible>{copy('primitive.the.legacy')}
            // `reasoning-block` class is preserved on the rendered
            // <details> so existing tests (MessageItem.test.tsx,
            // ChatPanel.test.tsx) keep matching the same DOM node. The
            // match is structural — the legacy summary/icon/content CSS
            // rules were retired; visual styling is now driven by
            // `.collapsible` defaults (bordered card), which is roughly
            // equivalent to the old look.
            <Collapsible
              title="Reasoning"
              icon={<BrainCircuit size={13} />}
              defaultOpen={outputVerbosity === 'verbose'}
              ariaLabel="Reasoning"
              className="reasoning-block"
            >
              <div className="reasoning-content">
                <MessageContent content={message.reasoning} />
              </div>
            </Collapsible>
          )}
          {chatErrorText(message.content) !== null ? (
            <div className="chat-error-message" role="alert">
              <AlertTriangle size={14} aria-hidden="true" />
              <span>{chatErrorText(message.content)}</span>
            </div>
          ) : (
            <MessageSegments
              content={message.content}
              toolRefs={message.toolRefs}
              onToolRefClick={onToolDetailToggle}
              activeToolDetailId={activeToolDetail?.id}
              onToolClick={(toolName) => {
                const matchingTool = findMatchingToolExecution(toolName);
                if (matchingTool) {
                  onToolDetailToggle?.(matchingTool.id);
                }
              }}
              getToolStatus={getToolStatus}
            />
          )}
          {!!message.languageGuardOriginal && message.languageGuardOriginal.trim().length > 0 && (
            // The language guard replaced this reply (a wrong-language answer
            // regenerated or swapped for the localized notice) and kept the
            // mismatched text for "view original". Native <details>{copy('via.the')}
            // shared Collapsible: keyboard and ARIA semantics come free.
            <Collapsible
              title={copy('original.reply')}
              icon={<History size={13} />}
              ariaLabel="Original reply"
              className="language-guard-original"
              data-testid="language-guard-original"
            >
              <div className="language-guard-original-content">
                <MessageContent content={message.languageGuardOriginal} />
              </div>
            </Collapsible>
          )}
          {activeToolDetail && message.toolRefs?.some((r) => r.toolId === activeToolDetail.id) && (
            <ToolDetailInline
              tool={activeToolDetail}
              subagentRun={activeSubagentRun}
              onToggle={onToolDetailToggle ?? (() => undefined)}
            />
          )}
          {message.stopped && <StoppedMarker />}
        </>
      ) : isAutoResume ? (
        // Auto-resume marker: a system indicator, not user input. The icon +
        // muted "auto" chip make it read as Sprout waking itself up after a
        // background task, distinct from the user's own messages.
        <div className="auto-resume-marker" data-testid="auto-resume-marker">
          <RefreshCw size={12} aria-hidden="true" />
          <span className="auto-resume-marker-label">Auto</span>
          <div className="auto-resume-marker-content">
            <MessageContent content={message.content} />
          </div>
        </div>
      ) : (
        <MessageContent content={message.content} />
      )}
    </MessageBubble>
  );
});
