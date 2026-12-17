import { useEffect } from 'react';
import { SproutProviders } from './providers';
import { SpacesTerminalView } from './views/SpacesTerminalView';
import './terminal-only.css';

/**
 * The terminal-only shell: just the terminal, full-viewport — no editor,
 * sidebar, chat or header. Rendered for the `/full-terminal` route, e.g. a
 * dev space the person wants to open as a terminal instead of the IDE.
 *
 * The terminal is the shared full-viewport surface (`SpacesTerminalView`):
 * the same tabs, splits and shell picker as the arranged terminal, always
 * expanded, so its sessions start when it mounts and persist server-side.
 */
export function TerminalOnlyApp(): JSX.Element {
  useEffect(() => {
    document.title = 'Sprout Terminal';
  }, []);
  return (
    <SproutProviders>
      <div className="terminal-only" data-testid="terminal-only">
        <SpacesTerminalView />
      </div>
    </SproutProviders>
  );
}

export default TerminalOnlyApp;
