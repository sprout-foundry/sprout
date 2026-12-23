import { Download } from 'lucide-react';
import { memo, useRef, useEffect, useCallback, useMemo } from 'react';
import type { ProviderLogEntry } from '../providers/types';
import { copy, formatCopy } from '../config/copy';

const MAX_LOG_ROWS = 1000;

// ANSI escape stripper for inline log previews. Hoisted to module scope so
// re-renders don't recompile the pattern on every formatLogLine call.
// Matches ESC (0x1B) followed by `[`, optional numeric/semicolon params,
// and a final letter in the m/G/K/H/J/A/B/C/D set.
const ANSI_ESCAPE_RE = new RegExp(`${String.fromCharCode(27)}\\[[0-9;]*[mGKHJABCD]`, 'g');

interface SidebarLogsPaneProps {
  logs: ProviderLogEntry[];
}

function SidebarLogsPane({ logs }: SidebarLogsPaneProps): JSX.Element {
  const logsContainerRef = useRef<HTMLDivElement>(null);
  const shouldAutoScrollLogsRef = useRef(true);

  // Terminal-style log formatting helper
  const formatLogLine = (logEntry: ProviderLogEntry): string => {
    const d = logEntry.data as Record<string, unknown> | null | undefined;
    switch (logEntry.type) {
      case 'query_started':
        return `Query: ${String(d?.query ?? '').substring(0, 80) || 'No query'}`;
      case 'tool_start':
        return `${String(d?.display_name || d?.tool_name || 'tool')} started`;
      case 'tool_end':
        return `${String(d?.display_name || d?.tool_name || 'tool')} ${d?.status === 'failed' ? 'FAILED' : 'done'}`;
      case 'tool_execution':
        return `${String(d?.tool || 'tool')}: ${String(d?.status || 'running')}`;
      case 'file_changed': {
        const p = String(d?.path || d?.file_path || 'file');
        return `${String(d?.action || 'changed')}: ${p.split('/').pop() || p}`;
      }
      case 'stream_chunk':
        return `stream: ${String(d?.chunk || '').substring(0, 100)}`;
      case 'error': {
        // Error payloads carry a short label in `message` (e.g. "chat
        // failed", "Query failed") and the actual cause in `error`. Showing
        // only the label leaves the user with "Error: chat failed" and no
        // way to tell a dead provider from a bad API key.
        const label = String(d?.message || 'unknown');
        const cause = d?.error != null ? String(d.error) : '';
        return cause ? `Error: ${label} — ${cause}` : `Error: ${label}`;
      }
      case 'connection_status':
        return d?.connected ? 'Connected' : 'Disconnected';
      case 'query_completed':
        return 'Query completed';
      case 'session_changed':
        return `Chat ${String(d?.change || 'updated')}`;
      case 'query_progress':
        return `Step: ${d?.step ?? '?'}`;
      case 'todo_update': {
        const todos = d?.todos;
        if (!Array.isArray(todos)) return 'todos updated';
        const summary = todos
          .map((t: Record<string, unknown>) => {
            const status = String(t.status);
            const icon = status === 'completed' ? '[done]' : status === 'in_progress' ? '[->]' : '[ ]';
            return `${icon} ${String(t.content)}`;
          })
          .join('\n  ');
        const completedCount = todos.filter((t: Record<string, unknown>) => t.status === 'completed').length;
        return `Todos (${completedCount}/${todos.length}): ${summary}`;
      }
      case 'agent_message': {
        const msg = String(d?.message || '');
        if (!msg.trim()) return '';
        return `[agent] ${msg.replace(ANSI_ESCAPE_RE, '').substring(0, 120)}`;
      }
      case 'metrics_update':
        return `Model: ${String(d?.model || '?')} | Provider: ${String(d?.provider || '?')}`;
      case 'context_management_diagnostic': {
        const iter = d?.iteration;
        const hitRate = typeof d?.cache_hit_rate === 'number' ? (d.cache_hit_rate as number) : 0;
        const cached = typeof d?.cached_tokens === 'number' ? (d.cached_tokens as number) : 0;
        const prompt = typeof d?.prompt_tokens === 'number' ? (d.prompt_tokens as number) : 0;
        const pct = (hitRate * 100).toFixed(1);
        const iterLabel = typeof iter === 'number' ? ` iter=${iter}` : '';
        return `cache: ${pct}% (${cached}/${prompt})${iterLabel}`;
      }
      default:
        return `${logEntry.type}: ${JSON.stringify(d || {}).substring(0, 80)}`;
    }
  };

  const buildLogTimestamp = useCallback((value: Date | string) => {
    const date = new Date(value);
    return `${date.toLocaleTimeString('en-US', {
      hour12: false,
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    })}.${date.getMilliseconds().toString().padStart(3, '0')}`;
  }, []);

  // Auto-scroll to bottom when logs change. Scroll the list itself:
  // scrollIntoView also scrolls every scrollable ancestor, which shifted the
  // whole page up and cut off the top bar.
  useEffect(() => {
    const container = logsContainerRef.current;
    if (shouldAutoScrollLogsRef.current && container) {
      container.scrollTop = container.scrollHeight;
    }
  }, [logs.length]);

  const displayLogs = useMemo(() => logs.slice(-MAX_LOG_ROWS), [logs]);

  // Format once per render of this pane and render from the result. The pane
  // used to format every line twice — once for the row count, once in the
  // list — over up to MAX_LOG_ROWS entries, on every parent render (the app
  // root re-renders ~20x/s while a chat streams).
  const rows = useMemo(() => {
    return displayLogs
      .map((logEntry) => {
        const message = formatLogLine(logEntry);
        if (!message) return null;
        return {
          id: logEntry.id,
          type: logEntry.type,
          level: logEntry.level,
          time: buildLogTimestamp(logEntry.timestamp),
          message,
        };
      })
      .filter((row): row is NonNullable<typeof row> => row !== null);
  }, [displayLogs, buildLogTimestamp]);

  const handleLogsScroll = () => {
    const container = logsContainerRef.current;
    if (!container) {
      return;
    }
    const distanceFromBottom = container.scrollHeight - container.scrollTop - container.clientHeight;
    shouldAutoScrollLogsRef.current = distanceFromBottom < 24;
  };

  const downloadLogs = (format: 'txt' | 'json') => {
    const content =
      format === 'json'
        ? JSON.stringify(displayLogs, null, 2)
        : rows.map((row) => `${row.time} [${row.type}] ${row.message}`).join('\n');
    const blob = new Blob([content], {
      type: format === 'json' ? 'application/json' : 'text/plain;charset=utf-8',
    });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    const timestamp = new Date().toISOString().replace(/[:.]/g, '-');
    anchor.href = url;
    anchor.download = `sprout-logs-${timestamp}.${format}`;
    document.body.appendChild(anchor);
    anchor.click();
    document.body.removeChild(anchor);
    URL.revokeObjectURL(url);
  };

  if (rows.length === 0) {
    return <div className="empty">{copy('no.logs.yet')}</div>;
  }

  return (
    <div className="logs-pane">
      <div className="logs-toolbar">
        <div className="logs-toolbar-summary">
          <span>{formatCopy('rows.count', { count: rows.length })}</span>
          <span>{formatCopy('showing.last.count', { count: MAX_LOG_ROWS })}</span>
        </div>
        <div className="logs-toolbar-actions">
          <button
            className="logs-toolbar-btn"
            onClick={() => downloadLogs('txt')}
            title={copy('download.visible.logs.as.text')}
          >
            <Download size={13} />
            TXT
          </button>
          <button
            className="logs-toolbar-btn"
            onClick={() => downloadLogs('json')}
            title={copy('download.visible.logs.as.json')}
          >
            <Download size={13} />
            JSON
          </button>
        </div>
      </div>
      <div className="terminal-logs" ref={logsContainerRef} onScroll={handleLogsScroll}>
        {rows.map((row) => (
          <div key={row.id} className={`term-log-line term-log-${row.level}`}>
            <span className="term-log-time">{row.time}</span>
            <span className="term-log-msg">{row.message}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

/**
 * Memoized on `logs`: the app root re-renders on every chat stream flush, and
 * this pane renders up to MAX_LOG_ROWS rows. Its input only changes when a log
 * entry is appended, so it must not re-render with the stream.
 */
export default memo(SidebarLogsPane);
