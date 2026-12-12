// Thin shell: wraps @sprout/ui StatusBar with local webui-specific prop computation
import { StatusBar as SproutStatusBar, detectLineEnding } from '@sprout/ui';
import { FolderOpen, Zap } from 'lucide-react';
import { useCallback, useMemo, useRef, useState } from 'react';
import { getBootstrapConfig } from '../bootstrapAdapter';
import { useNotifications } from '../contexts/NotificationContext';
import { allLanguageEntries, resolveLanguageId } from '../extensions/languageRegistry';
import { useHost, useHostCapabilities } from '../host';
import { repoName as repoNameFromURL, repoSlug as repoSlugFromURL } from '../host/repoName';
import { useActiveRepoURL } from '../services/activeRepo';
import NotificationHistoryPanel from './NotificationHistoryPanel';
import { ReportBugButton } from './ReportBugButton';
import './StatusBar.css';
import { copy } from '../config/copy';

interface StatusBarBufferInfo {
  kind: string;
  file?: { name: string; ext?: string };
  content?: string;
  cursorPosition?: { line: number; column: number };
  languageOverride?: string | null;
}

interface WebuiStatusBarProps {
  branch?: string;
  buffer?: StatusBarBufferInfo | null;
  encoding?: string;
  indentation?: string;
  /**
   * SP-022-W2.3: Dev space directory path. When provided, the
   * project folder basename is shown as a clickable indicator on the left
   * side of the status bar (before the SproutStatusBar content).
   */
  projectFolderPath?: string;
  /**
   * Overrides the project folder indicator's label. An embedding host's project
   * name, shown instead of a basename derived from `projectFolderPath`.
   */
  projectName?: string;
  /**
   * SP-022-W2.3: Callback fired when the project folder indicator is clicked.
   * Typically used to open a project folder picker or focus the sidebar.
   */
  onProjectFolderClick?: () => void;
}

// Simple SVG icon for notification bell (similar to existing inline SVGs)
function BellIcon(): JSX.Element {
  return (
    <svg
      width={12}
      height={12}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9" />
      <path d="M10.3 21a1.94 1.94 0 0 0 3.4 0" />
    </svg>
  );
}

/**
 * Webui-specific StatusBar that derives language name and line ending
 * from the buffer prop, then delegates rendering to @sprout/ui StatusBar.
 * Also adds a notification bell icon with badge count.
 */
function StatusBar({
  branch,
  buffer,
  encoding,
  indentation,
  projectFolderPath,
  projectName,
  onProjectFolderClick,
}: WebuiStatusBarProps): JSX.Element {
  const { git: supportsGit, projectFolderSwitching, localTerminal } = useHostCapabilities();
  // The hosted build's platform chooses the model for lower tiers; the badge
  // names that. host.8: the hosted transport authenticates against a platform
  // (authMode 'bearer') — the former isCloud branch.
  const hosted = useHost().transport.authMode === 'bearer';
  // Notification context — derive unread count for the bell badge
  const { notifications } = useNotifications();
  const unreadCount = useMemo(() => notifications.filter((n) => !n.read).length, [notifications]);

  // Internal notification panel state
  const [isNotificationCenterOpen, setIsNotificationCenterOpen] = useState(false);
  const bellIconRef = useRef<HTMLButtonElement>(null);

  const toggleNotificationCenter = useCallback(() => {
    setIsNotificationCenterOpen((prev) => !prev);
  }, []);

  const closeNotificationCenter = useCallback(() => {
    setIsNotificationCenterOpen(false);
  }, []);

  // The hosted editor's project folder is a fixed virtual folder, so the
  // open repository names it instead.
  const activeRepoURL = useActiveRepoURL();
  const repoSlug = repoSlugFromURL(activeRepoURL);
  const projectFolderLabel = !projectFolderSwitching ? repoSlug : projectFolderPath;

  // SP-022-W2.3: derive project folder basename from the full path
  const hostProjectName = projectName?.trim() || '';
  const projectFolderName = useMemo(() => {
    if (hostProjectName) return hostProjectName;
    if (!projectFolderSwitching) return repoNameFromURL(activeRepoURL) ?? '';
    if (!projectFolderPath || projectFolderPath.trim() === '') return '';
    // Handle trailing slashes and extract last non-empty segment
    const trimmed = projectFolderPath.replace(/\/+$/, '');
    const segments = trimmed.split('/');
    return segments[segments.length - 1] || '';
  }, [hostProjectName, projectFolderPath, repoSlug, projectFolderSwitching]);

  // Language name — derived from buffer metadata using local language registry
  const language = useMemo(() => {
    if (!buffer) return undefined;
    if (buffer.kind === 'file' && buffer.file) {
      const { languageId } = resolveLanguageId(
        buffer.languageOverride,
        buffer.file.ext?.replace(/^\./, ''),
        buffer.file.name,
      );
      if (languageId) {
        const entry = allLanguageEntries.find((e) => e.id === languageId);
        if (entry) return entry.name;
      }
    }
    return buffer.kind.charAt(0).toUpperCase() + buffer.kind.slice(1);
  }, [buffer]);

  // Line ending — detected from buffer content.
  // Depends on `buffer?.file` reference (stable across keystrokes, changes on file
  // switch or external reload) rather than `buffer?.content` (changes every keystroke).
  const lineEnding = useMemo(() => {
    const result = detectLineEnding(buffer?.content || '');
    return result.lineEnding;
  }, [buffer?.file, buffer?.kind]);

  return (
    <div className="statusbar-wrapper" data-testid="status-bar">
      {projectFolderName && (
        <div
          className="statusbar-item statusbar-item-project-folder"
          onClick={onProjectFolderClick}
          role="button"
          tabIndex={0}
          title={
            hostProjectName
              ? `Project: ${hostProjectName}`
              : !projectFolderSwitching
                ? `Repository: ${projectFolderLabel}`
                : `Project folder: ${projectFolderPath}`
          }
          aria-label={
            hostProjectName
              ? `Project: ${hostProjectName}`
              : !projectFolderSwitching
                ? `Repository: ${projectFolderName}`
                : `Project folder: ${projectFolderName}`
          }
          data-testid="status-bar-project-folder"
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault();
              onProjectFolderClick?.();
            }
          }}
        >
          <FolderOpen size={12} />
          <span className="statusbar-text">{projectFolderName}</span>
        </div>
      )}
      {hosted &&
        (() => {
          const cfg = getBootstrapConfig();
          if (['pro', 'team', 'runner'].includes(cfg.user?.tier ?? '')) return null;
          return (
            <div
              className="statusbar-item statusbar-item-auto-tier"
              title={copy('auto.the.platform.chooses.the.model')}
              data-testid="status-bar-auto-tier"
            >
              <Zap size={12} />
              <span className="statusbar-text">Auto</span>
            </div>
          );
        })()}
      <SproutStatusBar
        branch={supportsGit ? branch || (!localTerminal ? 'No repository' : undefined) : 'Browser IDE'}
        cursorPosition={buffer?.cursorPosition}
        language={language}
        encoding={encoding}
        lineEnding={lineEnding}
        indentation={indentation}
        showRightSection={buffer != null}
      />
      <button
        type="button"
        ref={bellIconRef}
        className="statusbar-item statusbar-item-notification"
        onClick={toggleNotificationCenter}
        aria-label={`Notifications${unreadCount > 0 ? ` (${unreadCount} unread)` : ''}`}
        aria-haspopup="dialog"
        aria-expanded={isNotificationCenterOpen}
        data-testid="status-bar-notification"
      >
        <BellIcon />
        {unreadCount > 0 && (
          <span className="statusbar-notification-badge">{unreadCount > 99 ? '99+' : unreadCount}</span>
        )}
      </button>
      <ReportBugButton className="statusbar-item statusbar-item-report-bug" testId="status-bar-report-bug" />
      {isNotificationCenterOpen && (
        <NotificationHistoryPanel anchorRef={bellIconRef} onClose={closeNotificationCenter} />
      )}
    </div>
  );
}

export default StatusBar;
