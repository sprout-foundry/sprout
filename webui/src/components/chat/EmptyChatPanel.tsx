import { Settings, CloudOff } from 'lucide-react';
import { forwardRef } from 'react';
import { copy } from '../../config/copy';
import { useHost } from '../../host/useHost';
import { useActiveRepoURL } from '../../services/activeRepo';
import SproutLogo from '../SproutLogo';
import { OpenRepositoryPanel } from './OpenRepositoryPanel';
import { ProjectRepoPanel, useHostProjectRepoStatus } from './ProjectRepoPanel';

interface EmptyChatPanelProps {
  /** Show offline panel when backend requires health check and is unreachable */
  showOffline?: boolean;
  /** Show "no provider configured" state */
  providerAvailable?: boolean;
  onRetryConnection?: () => void;
  onRequestProviderSetup?: () => void;
}

export const EmptyChatPanel = forwardRef<HTMLDivElement, EmptyChatPanelProps>(function EmptyChatPanel(
  { showOffline = false, providerAvailable, onRetryConnection, onRequestProviderSetup },
  ref,
) {
  const activeRepo = useActiveRepoURL();
  // The hosted build's repo is cloned from GitHub, so an empty chat offers the
  // "open a repository" panel; the local build already has a filesystem.
  // host.8: the hosted transport authenticates against a platform
  // (authMode 'bearer') — the former isCloud branch.
  const host = useHost();
  const hosted = host.transport.authMode === 'bearer';
  // A daemon backend has the project's checkout already, so there is nothing
  // for the user to open: the panel's picker would offer to clone a repository
  // into a project folder that already has one. Only a host whose agent runs in the
  // page has no checkout of its own, which is what the panel is for.
  const daemonBackend = host.transport.agent?.kind === 'daemon';
  // A space bound to a project opens that project's repository: no picker.
  const projectRepo = useHostProjectRepoStatus();
  if (showOffline) {
    return (
      <div className="chat-container chat-container--empty" ref={ref}>
        <div className="chat-offline-panel" role="status" data-testid="chat-offline-panel">
          <CloudOff size={48} className="chat-offline-icon" aria-hidden="true" />
          <h3 className="chat-offline-title">{copy('chat.offlineTitle')}</h3>
          <p className="chat-offline-description">{copy('chat.offlineDescription')}</p>
          <button
            className="chat-offline-retry-btn"
            onClick={onRetryConnection}
            type="button"
            aria-label={copy('retry.connection')}
            data-testid="chat-offline-retry"
          >
            {copy('action.retryConnection')}
          </button>
        </div>
      </div>
    );
  }

  if (providerAvailable === false) {
    return (
      <div className="chat-container chat-container--empty" ref={ref}>
        <div className="welcome-message no-provider-state" data-testid="chat-no-provider">
          <div className="welcome-icon">
            <SproutLogo showWordmark={false} />
          </div>
          <div className="welcome-text">{copy('chat.noProvider')}</div>
          <div className="welcome-hint">{copy('chat.noProviderHint')}</div>
          {onRequestProviderSetup && (
            <button
              type="button"
              className="provider-setup-btn"
              onClick={onRequestProviderSetup}
              aria-label={copy('open.provider.setup')}
              data-testid="chat-provider-setup"
            >
              <Settings size={14} />
              {copy('action.configureProvider')}
            </button>
          )}
        </div>
      </div>
    );
  }

  if (!daemonBackend && !activeRepo && projectRepo && projectRepo.state !== 'open') {
    return (
      <div className="chat-container chat-container--empty" ref={ref}>
        <ProjectRepoPanel status={projectRepo} />
      </div>
    );
  }

  if (hosted && !daemonBackend && !activeRepo) {
    return (
      <div className="chat-container chat-container--empty" ref={ref}>
        <OpenRepositoryPanel />
      </div>
    );
  }

  // Default welcome
  return (
    <div className="chat-container chat-container--empty" ref={ref}>
      <div className="welcome-message" data-testid="chat-welcome">
        <div className="welcome-icon">
          <SproutLogo showWordmark={false} />
        </div>
        <div className="welcome-text">{copy('chat.welcome')}</div>
        <div className="welcome-hint">{copy('chat.welcomeHint')}</div>
      </div>
    </div>
  );
});
