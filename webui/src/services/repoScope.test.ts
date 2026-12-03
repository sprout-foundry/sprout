import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  __setRepoScopeForTests,
  releaseHostProjectScope,
  repoScope,
  repoScopedKey,
  setHostProjectScope,
} from './repoScope';

afterEach(() => __setRepoScopeForTests(null));

describe('setHostProjectScope', () => {
  it('scopes storage to the project a host mounts', () => {
    setHostProjectScope('https://github.com/acme/api.git');
    expect(repoScope()).toBe('github.com/acme/api');
    expect(repoScopedKey('sprout.editor.layoutState:_default')).toBe(
      'sprout.editor.layoutState:_default@github.com/acme/api',
    );
    setHostProjectScope('workspace-wsp-1');
    expect(repoScope()).toBe('workspace-wsp-1');
  });

  it('runs beforeChange only when the scope changes, before it does', () => {
    setHostProjectScope('https://github.com/acme/api');
    const seen: string[] = [];
    const before = vi.fn(() => seen.push(repoScope()));
    setHostProjectScope('https://github.com/acme/api', before);
    expect(before).not.toHaveBeenCalled();
    setHostProjectScope('https://github.com/acme/web', before);
    expect(seen).toEqual(['github.com/acme/api']);
    expect(repoScope()).toBe('github.com/acme/web');
  });
});

describe('releaseHostProjectScope', () => {
  it('clears only the scope it set', () => {
    setHostProjectScope('https://github.com/acme/web');
    releaseHostProjectScope('https://github.com/acme/api');
    expect(repoScope()).toBe('github.com/acme/web');
    const before = vi.fn();
    releaseHostProjectScope('https://github.com/acme/web', before);
    expect(before).toHaveBeenCalledOnce();
    expect(repoScope()).toBe('');
  });
});
