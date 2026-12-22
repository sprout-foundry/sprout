import type { CloneResult } from './projectFolderFs/cloneResult';

/** Fired on window after a clone replaces or adds a repository. */
export const GIT_REPO_CHANGED_EVENT = 'sprout:git-repo-changed';

function announceRepoChanged(): void {
  if (typeof window !== 'undefined') window.dispatchEvent(new Event(GIT_REPO_CHANGED_EVENT));
}

/**
 * Clone a repository into the project folder the way this build stores git.
 *
 * The hosted browser IDE keeps git objects in lightning-fs (IndexedDB is
 * binary-safe; the WASM VFS is string-backed) and mirrors the working tree
 * into the VFS, with the project folder as the repository — the model the
 * Git panel and terminal git use. Other builds (native shells, local daemon)
 * clone through the projectFolderFs seam into repos/<owner>/<name>/.
 */
export async function cloneIntoProjectFolder(url: string, opts: { token?: string } = {}): Promise<CloneResult> {
  const [repoRef, proxy] = await Promise.all([
    import('./projectFolderFs/repoRef'),
    import('./gitCorsProxy'),
  ]);
  const { parseRepoRef } = repoRef;
  const { gitCorsProxy } = proxy;
  if (!gitCorsProxy()) {
    const { cloneRepo } = await import('./projectFolderFs/projectFolderGit');
    const cloned = await cloneRepo(url, opts);
    announceRepoChanged();
    return cloned;
  }

  const { owner, name } = parseRepoRef(url);
  // Via a thin wrapper so the lazy import stays lazy (see
  // `projectFolderCloneBrowserGit.ts`).
  const { gitClone } = await import('./projectFolderCloneBrowserGit');
  const result = await gitClone(url, opts);
  announceRepoChanged();
  return { repo: `${owner}/${name}`, dir: '', entries: result.files, defaultBranch: result.branch };
}
