/**
 * The spaces keep each hosted project's saved editor layout apart: a host
 * that mounts them for a project (no local folder) scopes storage to it.
 */
import { render } from '@testing-library/react';
import { afterEach, beforeAll, describe, expect, it, vi } from 'vitest';
vi.mock('../services/localEventsProvider', () => ({
  LocalEventsProvider: class {
    connect = vi.fn();
    disconnect = vi.fn();
    onEvent = vi.fn();
    removeEvent = vi.fn();
    sendEvent = vi.fn();
    isConnected = vi.fn(() => true);
    onReconnect = vi.fn();
    freeze = vi.fn();
    resume = vi.fn();
    resetAndReconnect = vi.fn();
    getQueuedMessageCount = vi.fn(() => 0);
  },
}));
vi.mock('../spaces/CodeShell', () => ({
  default: () => <div data-testid="sprout-spaces-code-shell" />,
}));
vi.mock('../services/api', () => {
  class MockApiService {
    private static instance: MockApiService;
    static getInstance() {
      if (!MockApiService.instance) MockApiService.instance = new MockApiService();
      return MockApiService.instance;
    }
    async getHotkeys() {
      return { hotkeys: [], platform: 'test' };
    }
    async applyHotkeyPreset() {
      return { hotkeys: [] };
    }
    async getProjectFolder() {
      return { project_folder: '' };
    }
  }
  return { ApiService: MockApiService };
});

import { headlessHost } from '../host/HostProvider';
import { getLayoutStorageKey } from '../services/layoutPersistence';
import { __setRepoScopeForTests } from '../services/repoScope';
import { SproutSpaces } from './SproutSpaces';

beforeAll(() => {
  // @ts-expect-error — declare the React act-environment flag for act() mode
  globalThis.IS_REACT_ACT_ENVIRONMENT = true;
});
afterEach(() => __setRepoScopeForTests(null));

describe('SproutSpaces scopes saved state to its project', () => {
  it('keys a hosted project by its repository, and another project apart', () => {
    const { unmount } = render(
      <SproutSpaces
        project={{ id: 'p1', name: 'api', repoUrl: 'https://github.com/acme/api' }}
        space="code"
        host={headlessHost()}
      />,
    );
    const api = getLayoutStorageKey();
    expect(api).toContain('@github.com/acme/api');
    unmount();
    render(<SproutSpaces project={{ id: 'workspace-wsp-1', name: 'Shop' }} space="code" host={headlessHost()} />);
    expect(getLayoutStorageKey()).toContain('@workspace-wsp-1');
    expect(getLayoutStorageKey()).not.toBe(api);
  });

  it('leaves a local project folder on its own keys', () => {
    render(
      <SproutSpaces
        project={{ id: '/Users/dev/project', name: 'project', root: '/Users/dev/project' }}
        space="code"
        host={headlessHost()}
      />,
    );
    expect(getLayoutStorageKey()).not.toContain('@');
  });
});
