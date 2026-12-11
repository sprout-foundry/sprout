/**
 * Storage scope for per-repository browser state (chat list, current
 * transcript, editor layout) in the hosted editor.
 *
 * Switching repositories reloads the editor onto ?repo=, so the scope is read
 * once from the URL and stays fixed for the page: everything saved during the
 * page lands under the repo it was opened for. A host that mounts the spaces
 * for a project without ?repo= (setHostProjectScope) scopes them to that
 * project. Without either the scope is empty and the unscoped keys are used,
 * as before.
 */

function normalize(repoURL: string): string {
  let s = repoURL.trim().toLowerCase();
  const scp = /^git@([^:]+):(.+)$/.exec(s);
  if (scp) s = `${scp[1]}/${scp[2]}`;
  s = s.replace(/^[a-z][a-z0-9+.-]*:\/\//, '');
  s = s.replace(/^[^@/]+@/, '');
  return s.replace(/\/+$/, '').replace(/\.git$/, '');
}

function readScope(): string {
  if (typeof window === 'undefined') return '';
  const repo = new URLSearchParams(window.location.search).get('repo');
  return repo && repo.trim() ? normalize(repo) : '';
}

const urlScope = readScope();
let scope = urlScope;

/** Scopes storage to the project a host mounted the spaces for: its
 * repository, else its id. ?repo= in the URL still wins. beforeChange runs
 * first when the scope changes, so pending writes land under the old one. */
export function setHostProjectScope(project: string, beforeChange?: () => void): void {
  if (urlScope) return;
  const next = project.trim() ? normalize(project) : '';
  if (next === scope) return;
  beforeChange?.();
  scope = next;
}

/** Clears the host scope when the project unmounts, unless another
 * project's mount has already replaced it. */
export function releaseHostProjectScope(project: string, beforeChange?: () => void): void {
  if (urlScope || !project.trim() || scope !== normalize(project)) return;
  beforeChange?.();
  scope = '';
}

/** The normalized repo this page was opened for ("host/owner/name"), or ''. */
export function repoScope(): string {
  return scope;
}

/** `base` suffixed with the repo scope, or `base` itself when unscoped. */
export function repoScopedKey(base: string): string {
  return scope ? `${base}@${scope}` : base;
}

export function __setRepoScopeForTests(repoURL: string | null): void {
  scope = repoURL ? normalize(repoURL) : '';
}
