/**
 * AgentChangesPanel — visualizes the ChangeTracker's session buffer.
 *
 * Shows what THIS agent has done this session, grouped into activity
 * blocks (≈ one block per turn). Each entry has actions:
 *   - View diff      — calls /api/changes/diff, shows unified diff
 *   - Revert file    — calls /api/changes/revert with file scope
 *   - Ask agent      — opens chat preloaded with a "what did you do
 *                      in this file?" prompt (parent's responsibility)
 *
 * Also exposes:
 *   - "Revert all" / "Revert since" bulk actions
 *   - Optional Timeline tab spanning previous sessions
 *   - Live updates via file_changed events (already published by the
 *     ChangeTracker; webSocket service delivers them).
 */

import {
  ChevronDown,
  ChevronRight,
  Eye,
  Undo2,
  MessageSquare,
  FileText,
  RotateCcw,
  Inbox,
  CircleAlert,
  Clock,
  Copy,
  Check,
  FilePlus,
  FilePen,
  FileMinus,
  FolderCog,
  Filter,
} from 'lucide-react';
import { useCallback, useContext, useEffect, useRef, useState } from 'react';
import { HostContext } from '../host';
import { ApiService } from '../services/api';
import type {
  SessionChangeEntry,
  SessionSummaryBlock,
  SessionSummaryResponse,
  TimelineItem,
} from '../services/api/changesApi';
import { builderChangeOpLabel, changeOpLabel, classifyChangeOp, describeRevertOutcome } from '../utils/changes';
import { copyToClipboard } from '../utils/clipboard';
import { formatRelativeTime } from '../utils/format';
import { useLog } from '../utils/log';
import ProjectTimeline from './changes/ProjectTimeline';
import type { ProjectTimelineEntry, ProjectTimelineOrder } from './changes/timelineModel';
import DiffView from './DiffView';
import { showThemedConfirm } from './ThemedDialog';
import './AgentChangesPanel.css';
import { copy } from '../config/copy';

export interface AgentChangesPanelProps {
  /**
   * Presentation vocabulary. `'developer'` (the default) is the full
   * change-tracker surface: per-file diffs, per-file and bulk revert, the
   * recent-history tab. `'builder'` is the plain-language view a
   * non-developer shell (a build space) wants: the same change data framed
   * as "What changed", with the developer actions (view diff, revert) not
   * rendered at all. Opt-in from the embedding host — a host that omits it
   * gets exactly the developer surface it always did.
   */
  mode?: AgentChangesMode;
  /**
   * Optional callback for "Ask agent about this change". When provided,
   * clicking the chat icon next to a file opens the chat with a
   * pre-filled prompt referencing that file. If omitted, the action
   * is hidden.
   */
  onAskAgent?: (filePath: string) => void;
  /** Optional callback for "View diff in editor" — opens the file
   *  using the host's normal file-click handler. */
  onFileClick?: (filePath: string) => void;
  /**
   * The project timeline supplied by the app: change sets with their
   * summaries, deploy entries, and checkpoint entries. The panel renders
   * it without fetching — the app owns the transport. Omit or pass an
   * empty list to hide the Project timeline tab.
   */
  timeline?: readonly ProjectTimelineEntry[];
  /** Sort direction for the project timeline. Defaults to newest-first. */
  timelineOrder?: ProjectTimelineOrder;
  /** Restore a checkpoint by ID. Called only after the restore action's
   *  explicit confirmation step. */
  onRestoreCheckpoint?: (checkpointId: string) => void;
  /** Open/select a timeline entry (e.g. to view its diff or details). */
  onOpenTimelineEntry?: (entry: ProjectTimelineEntry) => void;
}

type Tab = 'session' | 'timeline' | 'project';

/** The panel's presentation vocabulary; see `AgentChangesPanelProps.mode`. */
export type AgentChangesMode = 'developer' | 'builder';

const opIcon = (op: string) => {
  const cls = `op-icon op-${classifyChangeOp(op)}`;
  switch (classifyChangeOp(op)) {
    case 'create':
      return <FilePlus size={14} className={cls} />;
    case 'delete':
      return <FileMinus size={14} className={cls} />;
    case 'bulk':
      return <FolderCog size={14} className={cls} />;
    default:
      return <FilePen size={14} className={cls} />;
  }
};

// formatBulkCount renders a thousands-separated file count for the
// build-output rollup row ("1,247 files"). Empty / undefined leaves the
// row label terse so the path remains the focal point.
function formatBulkCount(n?: number): string {
  if (!n || n <= 0) return '';
  return new Intl.NumberFormat(undefined).format(n) + ' file' + (n === 1 ? '' : 's');
}

/**
 * The changes view reads the daemon's change tracker (`/api/changes/*`). A
 * host without those endpoints (the in-browser agent, a self-hosted backend)
 * declares `capabilities.agentChanges: false`, and the panel then renders a
 * plain unavailable state instead of fetching into a 404. Rendered outside
 * any `HostProvider` the panel keeps fetching, as it always has.
 */
function AgentChangesPanel(props: AgentChangesPanelProps): JSX.Element {
  const host = useContext(HostContext);
  if (host && !host.capabilities.agentChanges) {
    return (
      <div className="agent-changes-panel" data-testid="context-panel-changes" data-unavailable="true">
        <div className="changes-empty">
          <Inbox size={32} />
          <p>Agent changes aren&apos;t available in this project folder.</p>
        </div>
      </div>
    );
  }
  return <AgentChangesSession {...props} />;
}

function AgentChangesSession({
  mode = 'developer',
  onAskAgent,
  onFileClick,
  timeline,
  timelineOrder = 'newest_first',
  onRestoreCheckpoint,
  onOpenTimelineEntry,
}: AgentChangesPanelProps): JSX.Element {
  const apiService = ApiService.getInstance();
  const log = useLog();

  // Builder mode: the same change data, in plain language and without the
  // developer actions (view diff, revert). Everything below keys off these
  // two flags so the developer path is byte-for-byte what it was.
  const builder = mode === 'builder';
  const opLabel = builder ? builderChangeOpLabel : changeOpLabel;

  const [tab, setTab] = useState<Tab>('session');

  // Session-tab state
  const [summary, setSummary] = useState<SessionSummaryResponse | null>(null);
  const [changes, setChanges] = useState<SessionChangeEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // Expanded blocks are keyed by the block's started_at timestamp, not
  // its position: blocks render newest-first, so a position index shifts
  // every time a new block arrives and expanded state would jump to a
  // different turn.
  const [expandedBlocks, setExpandedBlocks] = useState<Set<string>>(new Set());
  const [filterQuery, setFilterQuery] = useState('');

  // Diff modal state
  const [diffOpen, setDiffOpen] = useState(false);
  const [diffPath, setDiffPath] = useState<string>('');
  const [diffText, setDiffText] = useState<string>('');
  const [diffOp, setDiffOp] = useState<string>('');
  const [diffTool, setDiffTool] = useState<string>('');
  const [diffLoading, setDiffLoading] = useState(false);
  const [diffCopied, setDiffCopied] = useState(false);

  // Timeline-tab state
  const [timelineSince, setTimelineSince] = useState<string>('7d');
  const [timelineItems, setTimelineItems] = useState<TimelineItem[]>([]);
  const [timelineLoading, setTimelineLoading] = useState(false);
  const [flashedPaths, setFlashedPaths] = useState<Set<string>>(new Set());
  const reloadTimer = useRef<number | undefined>(undefined);

  // ── Load session ────────────────────────────────────────────────

  const loadSession = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [summaryRes, changesRes] = await Promise.all([
        apiService.getAgentSessionSummary(),
        apiService.getAgentSessionChanges(),
      ]);
      setSummary(summaryRes);
      setChanges(changesRes.files);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      setError(msg);
      log.error(`Failed to load agent changes: ${msg}`, { title: 'Changes Panel' });
    } finally {
      setLoading(false);
    }
  }, [apiService, log]);

  useEffect(() => {
    void loadSession();
  }, [loadSession]);

  // Newest block starts expanded. Keyed by timestamp (see expandedBlocks)
  // so the default-open state follows the block itself across reloads.
  useEffect(() => {
    if (!summary || summary.blocks.length === 0) return;
    const newest = summary.blocks[summary.blocks.length - 1];
    setExpandedBlocks((prev) => {
      if (prev.size > 0 && prev.has(newest.started_at)) return prev;
      if (prev.size > 0) return prev; // don't fight a user who collapsed things
      const next = new Set(prev);
      next.add(newest.started_at);
      return next;
    });
  }, [summary]);

  // Cross-tab revert refresh: the server publishes agent_changes_reverted
  // after a successful revert (changes_api.go) so every tab's panel can
  // reload. This tab's own revert already calls loadSession(); the
  // debounced reload here covers the other tabs.
  useEffect(() => {
    const handler = () => {
      if (reloadTimer.current !== undefined) {
        window.clearTimeout(reloadTimer.current);
      }
      reloadTimer.current = window.setTimeout(() => {
        reloadTimer.current = undefined;
        void loadSession();
      }, 150);
    };
    window.addEventListener('agent-changes-reverted', handler);
    return () => window.removeEventListener('agent-changes-reverted', handler);
  }, [loadSession]);

  // Live updates: when a file_changed event arrives, refresh + flash
  // Escape closes the diff viewer overlay while it's open. Window-level
  // listener because the overlay div doesn't carry focus.
  useEffect(() => {
    if (!diffOpen) return;
    const handleEsc = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setDiffOpen(false);
    };
    window.addEventListener('keydown', handleEsc);
    return () => window.removeEventListener('keydown', handleEsc);
  }, [diffOpen]);

  // the changed file row. The websocket service surfaces events via
  // window-level CustomEvents (see useEventHandler) — we listen on
  // that channel rather than threading a prop through every parent.
  useEffect(() => {
    const handler = (ev: Event) => {
      const detail = (ev as CustomEvent).detail as { path?: string } | undefined;
      const changedPath = detail?.path;
      if (changedPath) {
        setFlashedPaths((prev) => new Set(prev).add(changedPath));
        // Clear the flash after the animation duration.
        setTimeout(() => {
          setFlashedPaths((prev) => {
            const next = new Set(prev);
            next.delete(changedPath);
            return next;
          });
        }, 1200);
      }
      // Debounced reload — a destructive shell command can emit several
      // file_changed events in quick succession; coalesce them into one
      // manifest/summary fetch instead of one per event.
      if (reloadTimer.current !== undefined) {
        window.clearTimeout(reloadTimer.current);
      }
      reloadTimer.current = window.setTimeout(() => {
        reloadTimer.current = undefined;
        void loadSession();
      }, 300);
    };
    window.addEventListener('agent-file-changed', handler);
    return () => {
      window.removeEventListener('agent-file-changed', handler);
      if (reloadTimer.current !== undefined) {
        window.clearTimeout(reloadTimer.current);
      }
    };
  }, [loadSession]);

  // ── Diff modal ─────────────────────────────────────────────────

  // Monotonic token that invalidates stale diff fetches. If the user
  // opens diff A then B quickly, A's late response must not overwrite
  // B's diff text while the modal header shows path B.
  const diffTokenRef = useRef(0);

  const openDiff = useCallback(
    async (path: string) => {
      const token = ++diffTokenRef.current;
      setDiffPath(path);
      setDiffOpen(true);
      setDiffLoading(true);
      setDiffText('');
      setDiffOp('');
      setDiffTool('');
      setDiffCopied(false);
      try {
        const res = await apiService.getAgentChangeDiff(path);
        if (token !== diffTokenRef.current) return;
        if (!res.found) {
          setDiffText(`(no tracked change for ${path})`);
        } else {
          setDiffText(res.diff || '(empty diff)');
          setDiffOp(res.op || '');
          setDiffTool(res.tool || '');
        }
      } catch (err) {
        if (token !== diffTokenRef.current) return;
        const msg = err instanceof Error ? err.message : String(err);
        setDiffText(`Error fetching diff: ${msg}`);
      } finally {
        if (token === diffTokenRef.current) {
          setDiffLoading(false);
        }
      }
    },
    [apiService],
  );

  const handleCopyDiff = useCallback(async () => {
    if (!diffText) return;
    try {
      await copyToClipboard(diffText);
      setDiffCopied(true);
      setTimeout(() => setDiffCopied(false), 1500);
    } catch {
      log.error('Copy failed', { title: 'Agent Changes' });
    }
  }, [diffText, log]);

  // ── Revert actions ─────────────────────────────────────────────

  const revertOne = useCallback(
    async (path: string) => {
      const ok = await showThemedConfirm(`Restore ${path} to the state before the agent's first edit this session?`, {
        title: 'Revert this file?',
        confirmLabel: 'Revert',
        cancelLabel: 'Keep changes',
        type: 'warning',
      });
      if (!ok) return;
      try {
        const res = await apiService.revertAgentChanges({ file: path });
        const outcome = describeRevertOutcome(res);
        if (outcome.level === 'error') log.error(outcome.message, { title: 'Agent Changes' });
        else log.info(outcome.message, { title: 'Agent Changes' });
        await loadSession();
      } catch (err) {
        const msg = err instanceof Error ? err.message : String(err);
        log.error(`Revert failed: ${msg}`, { title: 'Agent Changes' });
      }
    },
    [apiService, loadSession, log],
  );

  const revertAll = useCallback(async () => {
    const ok = await showThemedConfirm(
      `This will restore every file the agent touched in this session (${summary?.totals.files ?? 0} files) to its state before the session started. Files modified since the agent last wrote them (e.g. by your own edits or a git commit) are skipped.`,
      {
        title: 'Revert all session changes?',
        confirmLabel: 'Revert all',
        cancelLabel: 'Cancel',
        type: 'danger',
      },
    );
    if (!ok) return;
    try {
      const res = await apiService.revertAgentChanges({ scope: 'all' });
      const outcome = describeRevertOutcome(res);
      if (outcome.level === 'error') log.error(outcome.message, { title: 'Agent Changes' });
      else log.info(`Revert all: ${res.summary}`, { title: 'Agent Changes' });
      await loadSession();
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      log.error(`Revert failed: ${msg}`, { title: 'Agent Changes' });
    }
  }, [apiService, loadSession, log, summary]);

  // ── Timeline tab ───────────────────────────────────────────────

  const loadTimeline = useCallback(async () => {
    setTimelineLoading(true);
    try {
      const res = await apiService.getAgentChangesTimeline(timelineSince || undefined);
      setTimelineItems(res.files ?? res.items ?? []);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      log.error(`Timeline load failed: ${msg}`, { title: 'Agent Changes' });
    } finally {
      setTimelineLoading(false);
    }
  }, [apiService, log, timelineSince]);

  useEffect(() => {
    if (tab === 'timeline') {
      void loadTimeline();
    }
  }, [tab, loadTimeline]);

  const toggleBlock = (key: string) => {
    setExpandedBlocks((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  // Client-side path filter over the fetched manifest — instant, and the
  // session endpoint's own path_pattern param would just re-fetch what we
  // already have.
  const normalizedFilter = filterQuery.trim().toLowerCase();
  const matchesFilter = useCallback(
    (path: string) => !normalizedFilter || path.toLowerCase().includes(normalizedFilter),
    [normalizedFilter],
  );

  // Renderer for activity blocks (session tab)
  const renderBlock = (block: SessionSummaryBlock, idx: number, isNewest: boolean) => {
    const expanded = expandedBlocks.has(block.started_at);
    const blockFiles = block.files.filter((f) => matchesFilter(f.path));
    if (normalizedFilter && blockFiles.length === 0) return null;
    const toolList = Object.entries(block.tools)
      .map(([t, n]) => `${t} ×${n}`)
      .join(', ');
    return (
      <div key={block.started_at + '-' + idx} className="changes-block">
        <button
          type="button"
          className="changes-block-header"
          onClick={() => toggleBlock(block.started_at)}
          aria-expanded={expanded}
        >
          {expanded ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
          <span className="changes-block-title">
            {isNewest ? 'Latest activity' : formatRelativeTime(block.started_at)} · {blockFiles.length} file
            {blockFiles.length === 1 ? '' : 's'}
          </span>
          <span className="changes-block-meta">
            {isNewest && (
              <>
                <Clock size={12} /> {formatRelativeTime(block.started_at)}
              </>
            )}
          </span>
          <span className="changes-block-tools">{toolList}</span>
        </button>
        {expanded && (
          <div className="changes-block-body">
            {blockFiles.map((f) => {
              const meta = changes.find((c) => c.path === f.path);
              const flashed = flashedPaths.has(f.path);
              // Bulk rollups (SP-061-1): one row per build-output
              // directory, no view/revert/ask actions. The path field
              // already carries a trailing slash on the backend so the
              // user can see at a glance that this is a directory entry.
              if (f.op === 'bulk') {
                const count = meta?.bulk_count;
                return (
                  <div
                    key={f.path + f.op}
                    className={`changes-file-row changes-file-row--bulk ${flashed ? 'changes-file-flash' : ''}`}
                    title={`Build output rolled up — ${f.path} (${count ?? '?'} files). Not shown individually to keep the panel readable.`}
                  >
                    {opIcon(f.op)}
                    <span className="changes-file-path changes-file-path--bulk">{f.path}</span>
                    <span className="changes-file-op">
                      {opLabel(f.op)}
                      {count ? ` · ${formatBulkCount(count)}` : ''}
                    </span>
                  </div>
                );
              }
              return (
                <div key={f.path + f.op} className={`changes-file-row ${flashed ? 'changes-file-flash' : ''}`}>
                  {opIcon(f.op)}
                  <button
                    type="button"
                    className="changes-file-path"
                    onClick={() => onFileClick?.(f.path)}
                    title={f.path}
                  >
                    {f.path}
                  </button>
                  <span className="changes-file-op">{opLabel(f.op)}</span>
                  {!builder && (
                    <div className="changes-file-actions">
                      <button
                        type="button"
                        className="changes-action-btn"
                        onClick={() => openDiff(f.path)}
                        title={copy('view.diff')}
                        aria-label={copy('view.diff')}
                      >
                        <Eye size={14} />
                      </button>
                      <button
                        type="button"
                        className="changes-action-btn"
                        onClick={() => revertOne(f.path)}
                        disabled={meta && !meta.recoverable}
                        title={
                          meta && !meta.recoverable ? copy('original.content.not.captured') : copy('revert.this.file')
                        }
                        aria-label={copy('revert.this.file')}
                      >
                        <Undo2 size={14} />
                      </button>
                      {onAskAgent && (
                        <button
                          type="button"
                          className="changes-action-btn"
                          onClick={() => onAskAgent(f.path)}
                          title={copy('ask.the.agent.about.this.change')}
                          aria-label={copy('ask.the.agent.about.this.change')}
                        >
                          <MessageSquare size={14} />
                        </button>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    );
  };

  const isEmpty = !loading && (summary?.totals.changes ?? 0) === 0;

  // ── Render ─────────────────────────────────────────────────────

  return (
    <div className="agent-changes-panel" data-testid="context-panel-changes" data-mode={mode}>
      {builder && (
        <div className="changes-builder-header">
          <FileText size={14} aria-hidden="true" />
          <span>{copy('what.changed')}</span>
        </div>
      )}
      <div className="changes-tabs">
        <button
          type="button"
          className={`changes-tab ${tab === 'session' ? 'active' : ''}`}
          onClick={() => setTab('session')}
        >
          This session
          {summary && summary.totals.changes > 0 && <span className="changes-tab-badge">{summary.totals.files}</span>}
        </button>
        {!builder && (
          <button
            type="button"
            className={`changes-tab ${tab === 'timeline' ? 'active' : ''}`}
            onClick={() => setTab('timeline')}
          >
            Recent history
          </button>
        )}
        {timeline && timeline.length > 0 && (
          <button
            type="button"
            className={`changes-tab ${tab === 'project' ? 'active' : ''}`}
            onClick={() => setTab('project')}
          >
            Project timeline
          </button>
        )}
        <div style={{ flex: 1 }} />
        <button
          type="button"
          className="changes-action-btn"
          onClick={() => void loadSession()}
          title={builder ? copy('refresh.what.changed') : copy('refresh')}
          aria-label={builder ? copy('refresh.what.changed') : copy('refresh')}
        >
          <RotateCcw size={14} />
        </button>
      </div>

      {error && (
        <div className="changes-error">
          <CircleAlert size={14} />
          {error}
        </div>
      )}

      {tab === 'session' && (
        <div className="changes-session">
          {loading && <div className="changes-loading">Loading…</div>}
          {isEmpty && (
            <div className="changes-empty">
              <Inbox size={32} />
              <p>The agent hasn&apos;t changed anything this session yet.</p>
              <p className="changes-empty-hint">
                {builder ? (
                  'As the agent builds, the files it creates and updates will be listed here.'
                ) : (
                  <>
                    When the agent edits, creates, or deletes files, each entry will have a{' '}
                    <Eye size={12} aria-hidden="true" />
                    {copy('view.diff.and')}
                    <Undo2 size={12} aria-hidden="true" /> revert button.
                  </>
                )}
              </p>
            </div>
          )}
          {!isEmpty && summary && (
            <>
              <div className="changes-totals">
                <FileText size={14} />
                <span>
                  {summary.totals.changes} change{summary.totals.changes === 1 ? '' : 's'} across {summary.totals.files}{' '}
                  file{summary.totals.files === 1 ? '' : 's'}, in {summary.blocks.length} activity block
                  {summary.blocks.length === 1 ? '' : 's'}
                </span>
                <div style={{ flex: 1 }} />
                {!builder && (
                  <button
                    type="button"
                    className="changes-revert-all-btn"
                    onClick={() => void revertAll()}
                    title={copy('revert.all.changes.the.agent.made.this.sessi')}
                  >
                    <Undo2 size={14} />
                    {copy('revert.all')}
                  </button>
                )}
              </div>
              {summary.blocks.length > 3 && (
                <div className="changes-filter">
                  <Filter size={12} aria-hidden="true" />
                  <input
                    type="text"
                    className="changes-filter-input"
                    value={filterQuery}
                    onChange={(e) => setFilterQuery(e.target.value)}
                    placeholder={copy('filter.by.path')}
                    aria-label={copy('filter.changed.files.by.path')}
                  />
                  {filterQuery && (
                    <button
                      type="button"
                      className="changes-action-btn"
                      onClick={() => setFilterQuery('')}
                      title={copy('clear.filter')}
                      aria-label={copy('clear.filter')}
                    >
                      ×
                    </button>
                  )}
                </div>
              )}
              <div className="changes-blocks">
                {/* Newest blocks first; keyed by timestamp so expand
                    state stays with its block as new ones arrive. */}
                {[...summary.blocks].reverse().map((block, idx) => renderBlock(block, idx, idx === 0))}
              </div>
            </>
          )}
        </div>
      )}

      {/* The recent-history tab is a developer surface (per-file diffs and
          reverts); builder mode does not render it. */}
      {!builder && tab === 'timeline' && (
        <div className="changes-timeline">
          <div className="changes-timeline-controls">
            <label htmlFor="timeline-since">{copy('since')}</label>
            <select id="timeline-since" value={timelineSince} onChange={(e) => setTimelineSince(e.target.value)}>
              <option value="1d">{copy('last.1.day')}</option>
              <option value="7d">{copy('last.7.days')}</option>
              <option value="30d">{copy('last.30.days')}</option>
              <option value="">{copy('all.time')}</option>
            </select>
          </div>
          {timelineLoading && <div className="changes-loading">Loading…</div>}
          {!timelineLoading && timelineItems.length === 0 && (
            <div className="changes-empty">
              <Inbox size={32} />
              <p>{copy('no.tracked.changes.in.this.time.window')}</p>
            </div>
          )}
          {timelineItems.length > 0 && (
            <div className="changes-timeline-list">
              {timelineItems.map((item, i) => (
                <div key={`${item.revision_id || 'session'}-${item.path}-${i}`} className="changes-timeline-row">
                  {opIcon(item.op)}
                  <button
                    type="button"
                    className="changes-file-path"
                    onClick={() => onFileClick?.(item.path)}
                    title={item.path}
                  >
                    {item.path}
                  </button>
                  <span className={`changes-timeline-source source-${item.source}`}>{item.source}</span>
                  {item.tier && <span className="changes-timeline-tier">{item.tier}</span>}
                  <span className="changes-timeline-time">{formatRelativeTime(item.timestamp)}</span>
                  <div className="changes-file-actions">
                    <button
                      type="button"
                      className="changes-action-btn"
                      onClick={() => openDiff(item.path)}
                      title={copy('view.diff')}
                      aria-label={copy('view.diff')}
                    >
                      <Eye size={14} />
                    </button>
                    <button
                      type="button"
                      className="changes-action-btn"
                      onClick={() => revertOne(item.path)}
                      disabled={item.recoverable === false}
                      title={
                        item.recoverable === false
                          ? copy('original.content.was.pruned.or.not.captured')
                          : copy('revert.this.file')
                      }
                      aria-label={copy('revert.this.file')}
                    >
                      <Undo2 size={14} />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {tab === 'project' && timeline && timeline.length > 0 && (
        <div className="changes-project-timeline">
          <ProjectTimeline
            entries={timeline ?? []}
            order={timelineOrder}
            onRestore={onRestoreCheckpoint}
            onOpen={onOpenTimelineEntry}
          />
        </div>
      )}

      {diffOpen && (
        <div className="changes-diff-overlay" onClick={() => setDiffOpen(false)} role="presentation">
          <div
            className="changes-diff-modal"
            onClick={(e) => e.stopPropagation()}
            role="dialog"
            aria-modal="true"
            aria-label={`Diff for ${diffPath}`}
          >
            <div className="changes-diff-header">
              <FileText size={14} /> <span title={diffPath}>{diffPath}</span>
              {diffOp && <span className={`changes-op-chip op-${diffOp}`}>{diffOp}</span>}
              {diffTool && <span className="changes-tool-chip">{diffTool}</span>}
              <div style={{ flex: 1 }} />
              <button
                type="button"
                className="changes-action-btn"
                onClick={() => void handleCopyDiff()}
                disabled={diffLoading}
                title={copy('copy.diff')}
                aria-label={copy('copy.diff')}
              >
                {diffCopied ? <Check size={14} /> : <Copy size={14} />}
              </button>
              <button type="button" className="changes-action-btn" onClick={() => setDiffOpen(false)}>
                Close
              </button>
            </div>
            <div className="changes-diff-body">
              {diffLoading ? <div className="changes-loading">Loading…</div> : <DiffView diff={diffText} />}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default AgentChangesPanel;
