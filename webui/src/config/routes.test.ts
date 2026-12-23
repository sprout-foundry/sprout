import { describe, expect, it } from 'vitest';
import { isKnownRoute, isTerminalViewRoute, routePath } from './routes';

describe('routePath', () => {
  it('leaves the root alone', () => {
    expect(routePath('/')).toBe('/');
    expect(routePath('')).toBe('/');
  });

  it('strips a trailing slash', () => {
    expect(routePath('/ssh/abc/')).toBe('/ssh/abc');
    expect(routePath('/ssh/abc///')).toBe('/ssh/abc');
  });

  it('strips a mount base path', () => {
    expect(routePath('/webui/', '/webui')).toBe('/');
    expect(routePath('/webui', '/webui')).toBe('/');
    expect(routePath('/webui/ssh/abc', '/webui')).toBe('/ssh/abc');
  });

  it('ignores a base the path does not carry', () => {
    expect(routePath('/ssh/abc', '/webui')).toBe('/ssh/abc');
    expect(routePath('/', '/webui')).toBe('/');
  });
});

describe('isTerminalViewRoute', () => {
  it('matches only the terminal-only path', () => {
    expect(isTerminalViewRoute('/full-terminal')).toBe(true);
    expect(isTerminalViewRoute('/full-terminal/')).toBe(true);
    expect(isTerminalViewRoute('/webui/full-terminal', '/webui')).toBe(true);
    expect(isTerminalViewRoute('/')).toBe(false);
    expect(isTerminalViewRoute('/full-terminal-extra')).toBe(false);
    expect(isTerminalViewRoute('/full-terminal/nested')).toBe(false);
    expect(isTerminalViewRoute('/terminal')).toBe(false);
  });
});

describe('isKnownRoute', () => {
  it('treats the app root as known', () => {
    expect(isKnownRoute('/')).toBe(true);
    expect(isKnownRoute('')).toBe(true);
  });

  it('treats the terminal-only view as known', () => {
    expect(isKnownRoute('/full-terminal')).toBe(true);
    expect(isKnownRoute('/full-terminal/')).toBe(true);
    expect(isKnownRoute('/webui/full-terminal', '/webui')).toBe(true);
  });

  it('treats SSH proxy paths as known', () => {
    expect(isKnownRoute('/ssh/abc')).toBe(true);
    expect(isKnownRoute('/ssh/abc/')).toBe(true);
    expect(isKnownRoute('/ssh/abc/some/deep/path')).toBe(true);
  });

  it('treats the root under a mount base as known', () => {
    expect(isKnownRoute('/webui/', '/webui')).toBe(true);
    expect(isKnownRoute('/webui', '/webui')).toBe(true);
    expect(isKnownRoute('/webui/ssh/abc', '/webui')).toBe(true);
  });

  it('treats any other path as unknown', () => {
    expect(isKnownRoute('/definitely-not-a-page')).toBe(false);
    expect(isKnownRoute('/definitely-not-a-page/')).toBe(false);
    expect(isKnownRoute('/ssh')).toBe(false); // no trailing slash — not the proxy base
    expect(isKnownRoute('/webui/definitely-not-a-page', '/webui')).toBe(false);
    expect(isKnownRoute('/webui/definitely-not-a-page/')).toBe(false);
  });
});
