/**
 * resolveCopy — the host-pack-aware resolver.
 *
 * A test asserting the override wins and the built-in default is used when
 * a host does not carry the key. The shipped defaults are also asserted here
 * (byte-for-byte) so a future edit fails loudly instead of silently changing
 * the shipped UI.
 */
import { afterEach, describe, expect, it } from 'vitest';
import { getActiveHost, setActiveHost } from '../host/accessor';
import { headlessHost } from '../host/HostProvider';
import { DEFAULT_COPY, COPY_KEYS, resolveCopy, type CopyKey } from './index';

const EXPECTED: Record<CopyKey, string> = {
  'safety.footerText': 'Report a bug',
  'safety.linkLabel': 'Report a bug',
  'agent.name': 'Sprout',
  'error.heading': 'Something went wrong',
  'error.body': 'An unexpected error occurred.',
  'nav.signOut': 'Sign out',
  'nav.account': 'Account',
  'nav.help': 'Help',
  'project.emptyState': 'Start a new project to get going',
};

afterEach(() => {
  // Reset the module singleton so tests do not leak into one another.
  setActiveHost(headlessHost());
});

describe('resolveCopy', () => {
  it('covers every declared key', () => {
    expect([...COPY_KEYS].sort()).toEqual(Object.keys(EXPECTED).sort());
  });

  it.each(Object.entries(EXPECTED))('%s resolves to its built-in default', (key, text) => {
    expect(resolveCopy(key as CopyKey)).toBe(text);
    expect(DEFAULT_COPY[key as CopyKey]).toBe(text);
  });

  it('returns the host override when one is present', () => {
    setActiveHost({
      ...headlessHost(),
      copy: {
        'agent.name': 'Acme Agent',
        'safety.linkLabel': 'Report a problem',
        'nav.signOut': 'Log out',
      },
    });
    expect(resolveCopy('agent.name')).toBe('Acme Agent');
    expect(resolveCopy('safety.linkLabel')).toBe('Report a problem');
    expect(resolveCopy('nav.signOut')).toBe('Log out');
  });

  it('keeps the built-in default for keys the host does not carry', () => {
    setActiveHost({
      ...headlessHost(),
      copy: { 'agent.name': 'Acme Agent' },
    });
    expect(resolveCopy('error.heading')).toBe('Something went wrong');
    expect(resolveCopy('safety.footerText')).toBe('Report a bug');
    expect(resolveCopy('project.emptyState')).toBe('Start a new project to get going');
  });

  it('falls back to the built-in default for a blank override', () => {
    setActiveHost({
      ...headlessHost(),
      copy: { 'safety.linkLabel': '   ', 'agent.name': '' },
    });
    expect(resolveCopy('safety.linkLabel')).toBe('Report a bug');
    expect(resolveCopy('agent.name')).toBe('Sprout');
  });

  it('keeps the built-in default when the host carries no copy pack at all', () => {
    // The headless host (and every existing host) declares no copy: the
    // resolver must return the shipped wording, never blank.
    setActiveHost(headlessHost());
    expect(getActiveHost()).toBeDefined();
    expect(resolveCopy('agent.name')).toBe('Sprout');
    expect(resolveCopy('safety.footerText')).toBe('Report a bug');
  });

  it('resolves an unknown key to the key text instead of throwing', () => {
    expect(resolveCopy('does.not.exist' as never)).toBe('does.not.exist');
  });
});
