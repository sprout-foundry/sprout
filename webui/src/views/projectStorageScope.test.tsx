/**
 * The spaces keep each hosted project's saved editor layout apart: a host
 * that embeds them for a project (no local folder) scopes storage to it; the
 * app's own ambient mount keeps the unscoped keys.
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

import { HostProvider, headlessHost } from '../host/HostProvider';
import { SproutProviders } from '../providers';
import { getLayoutStorageKey } from '../services/layoutPersistence';
import { __setRepoScopeForTests, repoScope } from '../services/repoScope';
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

  it('leaves a local identification without root on its own keys', () => {
    render(<SproutSpaces project={{ id: '/Users/dev/project', name: 'project' }} space="code" host={headlessHost()} />);
    expect(repoScope()).toBe('');
    expect(getLayoutStorageKey()).not.toContain('@');
  });

  it('leaves a Windows-drive id on its own keys', () => {
    render(
      <SproutSpaces project={{ id: 'C:\\Users\\dev\\project', name: 'project' }} space="code" host={headlessHost()} />,
    );
    expect(repoScope()).toBe('');
    expect(getLayoutStorageKey()).not.toContain('@');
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

  it("leaves the app's own ambient mount on its unscoped keys, even after a hosted one", () => {
    const hosted = render(
      <SproutSpaces
        project={{ id: 'p1', repoUrl: 'https://github.com/acme/api' }}
        space="code"
        host={headlessHost()}
      />,
    );
    hosted.unmount();
    render(
      <HostProvider host={headlessHost()}>
        <SproutProviders eventsProvider={makeEvents()} isConnected>
          <SproutSpaces providers="ambient" project={{ id: '/workspace/project' }} space="code" />
        </SproutProviders>
      </HostProvider>,
    );
    expect(repoScope()).toBe('');
    expect(getLayoutStorageKey()).not.toContain('@');
  });

  it('clears the scope on unmount, but not one a newer mount set', () => {
    const api = render(
      <SproutSpaces
        project={{ id: 'p1', repoUrl: 'https://github.com/acme/api' }}
        space="code"
        host={headlessHost()}
      />,
    );
    api.unmount();
    expect(repoScope()).toBe('');

    const { rerender } = render(
      <SproutSpaces
        key="api"
        project={{ id: 'p1', repoUrl: 'https://github.com/acme/api' }}
        space="code"
        host={headlessHost()}
      />,
    );
    rerender(
      <SproutSpaces
        key="web"
        project={{ id: 'p2', repoUrl: 'https://github.com/acme/web' }}
        space="code"
        host={headlessHost()}
      />,
    );
    expect(repoScope()).toBe('github.com/acme/web');
  });
});

function makeEvents() {
  return {
    connect: () => undefined,
    disconnect: () => undefined,
    onEvent: () => undefined,
    removeEvent: () => undefined,
    sendEvent: () => undefined,
    isConnected: () => true,
    onReconnect: () => undefined,
    freeze: () => undefined,
    resume: () => undefined,
    resetAndReconnect: () => undefined,
    getQueuedMessageCount: () => 0,
  } as unknown as Parameters<typeof SproutProviders>[0]['eventsProvider'];
}
