import { useEffect, useState } from 'react';
import { TerminalCollapseButton, TerminalCollapsedStrip } from '../components/TerminalDockControls';
import {
  TERMINAL_HEIGHT_STORAGE_KEY,
  clampTerminalHeight,
  defaultTerminalHeight,
  parseTerminalHeight,
} from '../components/terminalPref';
import { TerminalWorkbench } from '../components/TerminalWorkbench';
import { usePersistedNumber } from '../hooks/usePersistedPref';
import { useTerminalWorkbench } from '../hooks/useTerminalWorkbench';
import { useVerticalDragResize } from '../hooks/useVerticalDragResize';
import { useCommandHandler } from '../services/commandHandlers';
import { copy } from '../config/copy';
import type { SpacesTerminalBackend } from './SpacesTerminalView';
import '../components/Terminal.css';

const TERMINAL_COMMANDS: readonly string[] = ['toggle_terminal'];
const PTY_TERMINAL_COMMANDS: readonly string[] = [
  'toggle_terminal',
  'split_terminal_vertical',
  'split_terminal_horizontal',
  'clear_terminal',
  'kill_terminal',
];
const NO_COMMANDS: readonly string[] = [];

export interface SpacesDockedTerminalProps {
  backend: Exclude<SpacesTerminalBackend, 'none'>;
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
}

/**
 * The composed space shell's terminal: the app's docked terminal (the same
 * workbench — tabs, splits, shell picker, background sessions — the same
 * persisted height, resize handle and collapse controls), docked at the
 * bottom of the spaces in flow rather than fixed to the viewport, so it
 * never covers the host page around the spaces.
 *
 * As in the app, the terminal collapses to a strip along the bottom that
 * expands it — on either backend, so the terminal is always one click away
 * (besides Ctrl+`, the palette and the sidebar's Terminal entry). No session
 * starts until it is first opened, and the workbench stays mounted while
 * collapsed, so sessions survive a toggle.
 */
export function SpacesDockedTerminal({ backend, expanded, onExpandedChange }: SpacesDockedTerminalProps): JSX.Element {
  const [height, setHeight] = usePersistedNumber(
    TERMINAL_HEIGHT_STORAGE_KEY,
    defaultTerminalHeight(),
    parseTerminalHeight,
    clampTerminalHeight,
  );
  const [isResizingVertical, setIsResizingVertical] = useState(false);
  const [hasActivated, setHasActivated] = useState(expanded);
  const workbench = useTerminalWorkbench({ isExpanded: expanded, terminalHeight: height, setIsResizingVertical });
  const startResize = useVerticalDragResize({ currentHeight: height, onResize: setHeight });

  useEffect(() => {
    if (!expanded) return;
    setHasActivated(true);
    // The panes refit to the size they are shown at.
    window.dispatchEvent(new CustomEvent('sprout-terminal-expand'));
  }, [expanded]);

  const className = [
    'sprout-spaces-shell__terminal',
    expanded ? 'sprout-spaces-shell__terminal--expanded' : '',
    isResizingVertical ? 'resizing' : '',
  ]
    .filter(Boolean)
    .join(' ');

  return (
    <div
      className={className}
      style={expanded ? { height: `${height}px` } : undefined}
      data-testid="spaces-docked-terminal"
      data-backend={backend}
      data-expanded={String(expanded)}
    >
      <div
        className={`terminal-container ${expanded ? 'expanded' : 'collapsed'}${isResizingVertical ? ' resizing' : ''}`}
      >
        {expanded && (
          <div
            className="terminal-resize-handle"
            onPointerDown={startResize}
            onKeyDown={(e) => {
              if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return;
              e.preventDefault();
              const step = e.shiftKey ? 50 : 10;
              setHeight((h) => h + (e.key === 'ArrowUp' ? step : -step));
            }}
            tabIndex={0}
            role="separator"
            aria-orientation="horizontal"
            aria-label={copy('resize.terminal')}
            aria-valuenow={Math.round(height)}
            title={copy('drag.to.resize.terminal')}
          />
        )}
        {!expanded && (
          <TerminalCollapsedStrip
            onExpand={() => onExpandedChange(true)}
            sessionName={workbench.focusedSession?.name}
            totalSessions={workbench.totalSessions}
          />
        )}
        {/* `isConnected` selects the pane transport: the PTY socket, or the
            in-browser WASM shell. */}
        <TerminalWorkbench
          workbench={workbench}
          isConnected={backend === 'pty'}
          isExpanded={expanded}
          isActive={hasActivated || expanded}
          trailingActions={<TerminalCollapseButton onCollapse={() => onExpandedChange(false)} expanded={expanded} />}
        />
      </div>
    </div>
  );
}

/**
 * Handle `toggle_terminal` (Ctrl+` and the palette's Toggle Terminal) — and,
 * for a PTY terminal, the split/clear/kill commands the app's hotkey handler
 * forwards to it — registered so the scoped hotkeys, the menu and the palette
 * offer them from inside the spaces. Nothing registers without a terminal.
 */
export function useToggleTerminalCommand(
  setExpanded: (update: (expanded: boolean) => boolean) => void,
  backend: SpacesTerminalBackend,
): void {
  useCommandHandler(backend === 'pty' ? PTY_TERMINAL_COMMANDS : backend === 'wasm' ? TERMINAL_COMMANDS : NO_COMMANDS);
  const enabled = backend !== 'none';
  useEffect(() => {
    if (!enabled) return;
    const handle = (event: Event) => {
      if ((event as CustomEvent<{ commandId?: string }>).detail?.commandId !== 'toggle_terminal') return;
      setExpanded((expanded) => !expanded);
    };
    window.addEventListener('sprout:hotkey', handle);
    return () => window.removeEventListener('sprout:hotkey', handle);
  }, [enabled, setExpanded]);
}
