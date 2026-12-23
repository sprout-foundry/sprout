/**
 * Clone/list/remove git repos THROUGH the projectFolderFs seam.
 *
 * `cloneRepo(url, opts)` — shallow clone into repos/<owner>/<name>, landing
 * natively on device (native fs backend) or in the daemon's project folder
 * on desktop. No sidecar filesystem, no fan-out sync.
 * `listRepos()` — the repos/ directory from the same seam.
 * `removeRepo(repo)` — recursive delete via the seam.
 *
 * Auth: optional PAT (GitHub or any git host) attached via isomorphic-git's
 * onAuth. Tokens never leave the app: they come from the native keychain
 * (git-credential conventions) or the login sheet, and are passed straight
 * into the git transport.
 *
 * The git transport itself is loaded lazily so a host that never clones or
 * edits git state through this seam does not pay for isomorphic-git. The
 * repo listing/removal paths need no transport at all.
 */

import '../bufferGlobal'; // isomorphic-git needs a global Buffer
import { gitCorsProxy } from '../gitCorsProxy';
import { createGitFs } from './gitFs';
import { normalizeFsPath } from './types';
import type { ProjectFolderFs } from './types';
import { parseRepoRef, repoDir } from './repoRef';
import type { CloneResult } from './cloneResult';

export { parseRepoRef, repoDir } from './repoRef';
export type { CloneResult } from './cloneResult';

export interface CloneProgress {
  phase: string;
  loaded: number;
  total: number;
}

export interface CloneOpts {
  fs?: ProjectFolderFs;
  token?: string;
  depth?: number;
  branch?: string;
  onProgress?: (p: CloneProgress) => void;
}

interface GitModule {
  clone: (opts: Record<string, unknown>) => Promise<unknown>;
  currentBranch: (opts: Record<string, unknown>) => Promise<string | null>;
}

let gitModulePromise: Promise<{ git: GitModule; http: unknown }> | null = null;

async function loadGit(): Promise<{ git: GitModule; http: unknown }> {
  if (!gitModulePromise) {
    gitModulePromise = Promise.all([import('isomorphic-git'), import('isomorphic-git/http/web')])
      .then(([gitMod, httpMod]) => ({ git: gitMod.default as unknown as GitModule, http: httpMod.default }))
      // A failed chunk load (offline, stale deploy) must not poison the
      // cache for the life of the page: clear the rejected promise so the
      // next caller retries the import.
      .catch((err) => {
        gitModulePromise = null;
        throw err;
      });
  }
  return gitModulePromise;
}

/** Clone `urlOrRef` into repos/<owner>/<name>/ through the seam. */
export async function cloneRepo(urlOrRef: string, opts: CloneOpts = {}): Promise<CloneResult> {
  const { owner, name, url, host } = parseRepoRef(urlOrRef);
  const fs = opts.fs ?? (await import('./index')).getProjectFolderFs();
  const dir = repoDir(`${owner}/${name}`);

  // Refuse to clobber an existing checkout (caller deletes first to re-clone).
  const existing = await fs.stat(dir);
  if (existing.ok) {
    throw new Error(`${dir} already exists — remove it first to re-clone`);
  }

  const gitFs = createGitFs(fs);
  const { git, http } = await loadGit();
  try {
    await fs.mkdir(dir);
    await git.clone({
      fs: gitFs as unknown as Record<string, unknown>,
      http,
      corsProxy: gitCorsProxy(),
      dir,
      url,
      depth: opts.depth ?? 1,
      singleBranch: true,
      ref: opts.branch,
      // The token is a GitHub token: never offer it to another host.
      onAuth: opts.token && host === 'github.com' ? () => ({ username: 'git', token: opts.token }) : undefined,
      onProgress: opts.onProgress,
    } as Record<string, unknown>);
  } catch (err) {
    // Don't leave a half-written checkout in the project folder: remove the
    // repos/<owner>/<name> directory so a retry starts clean and the
    // project folder never shows a broken repo.
    try {
      await fs.remove(dir);
    } catch {
      /* best-effort cleanup */
    }
    throw err;
  }

  const listing = await fs.list(dir, 1);
  const entries = listing.ok ? listing.files.length : 0;
  let defaultBranch: string | null = null;
  try {
    const currentBranch = await git.currentBranch({
      fs: gitFs as unknown as Record<string, unknown>,
      dir,
    } as Record<string, unknown>);
    defaultBranch = currentBranch ?? null;
  } catch {
    // best-effort: detached or missing HEAD — report no default branch.
  }
  return { repo: `${owner}/${name}`, dir, entries, defaultBranch };
}

/**
 * List cloned repos: directories under repos/ that contain .git, as their
 * path below repos/ ("owner/name", or "group/sub/name" for nested hosts).
 */
export async function listRepos(fs?: ProjectFolderFs): Promise<string[]> {
  const seam = fs ?? (await import('./index')).getProjectFolderFs();
  const repos: string[] = [];
  // owner/name is depth 2; subgroups nest deeper. A repo's own directory is
  // never searched further.
  const MAX_DEPTH = 5;
  const walk = async (dir: string, depth: number): Promise<void> => {
    if (depth > MAX_DEPTH) return;
    const listing = await seam.list(dir, 1);
    if (!listing.ok) return;
    // Group and owner directories hold only directories; a folder with files
    // in it is someone's own content, not more namespace to search.
    if (depth > 1 && listing.files.some((f) => !f.isDir)) return;
    for (const child of listing.files.filter((f) => f.isDir)) {
      if (depth >= 2) {
        const dotGit = await seam.stat(`${child.path}/.git`);
        if (dotGit.ok && dotGit.isDir) {
          repos.push(child.path.replace(/^repos\//, ''));
          continue;
        }
      }
      await walk(child.path, depth + 1);
    }
  };
  await walk('repos', 1);
  return repos.sort();
}

/** Remove a cloned repo (recursive) via the seam. */
export async function removeRepo(repo: string, fs?: ProjectFolderFs): Promise<boolean> {
  const seam = fs ?? (await import('./index')).getProjectFolderFs();
  const dir = normalizeFsPath(repoDir(repo));
  const stat = await seam.stat(dir);
  if (!stat.ok) return false;
  const r = await seam.remove(dir);
  return r.ok;
}
