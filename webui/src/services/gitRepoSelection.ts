/**
 * The repository the Source Control panel acts on when the project folder
 * holds several side by side instead of being one: a folder under the
 * project folder ('' = none open). Git operations use it ahead of the
 * session working directory (projectFolderCwd.ts).
 */

import { getProjectFolderCwd } from './projectFolderCwd';

let selected = '';
const listeners = new Set<() => void>();

export function getGitRepoSelection(): string {
  return selected;
}

export function setGitRepoSelection(dir: string): void {
  if (dir === selected) return;
  selected = dir;
  listeners.forEach((l) => l());
}

export function subscribeGitRepoSelection(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

/** The folder git operations act on: the open repository, else the session working directory. */
export function getGitDir(): string {
  return selected || getProjectFolderCwd();
}

/** A path inside the open repository, as a path inside the project folder. */
export function projectFolderPathInGitDir(path: string): string {
  const dir = getGitDir().replace(/\/+$/, '');
  return dir ? `${dir}/${path.replace(/^\/+/, '')}` : path;
}
