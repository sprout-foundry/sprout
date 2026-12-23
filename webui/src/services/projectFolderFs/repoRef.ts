/**
 * Pure repository reference parsing — no git transport, no filesystem.
 *
 * `parseRepoRef` and `repoDir` only manipulate strings. They used to live
 * in `projectFolderGit.ts` (which statically imports isomorphic-git), so
 * any module importing just a parser dragged the whole git stack in.
 * Split out here so the chat graph can use them; the git module re-exports
 * them.
 */

/** Standard repo directory for owner/name. */
export function repoDir(repo: string): string {
  const parts = repo.split('/');
  if (parts.length < 2 || parts.some((p) => !p || p === '.' || p === '..')) {
    throw new Error('repo must be in owner/name format');
  }
  return `repos/${parts.join('/')}`;
}

/**
 * Hosts whose repositories are always owner/name; anything deeper in their
 * URLs is a view inside the repo (…/tree/main). Other hosts (GitLab,
 * self-managed instances) nest repos under groups and subgroups.
 */
const TWO_SEGMENT_HOSTS = new Set(['github.com', 'bitbucket.org']);

const SEGMENT = /^[A-Za-z0-9_.-]+$/;

/**
 * Parse a repository from an https URL or `owner/name` shorthand (GitHub).
 * `owner` is everything before the last path segment, so a GitLab subgroup
 * repo gives owner "group/sub". `url` is the canonical clone URL.
 */
export function parseRepoRef(input: string): { owner: string; name: string; url: string; host: string } {
  let raw = input.trim();
  if (!/^https:\/\//.test(raw)) {
    if (/^[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+$/.test(raw)) {
      raw = 'https://github.com/' + raw;
    } else {
      throw new Error('Repository must be an https URL or owner/name');
    }
  }
  let parsed: URL;
  try {
    parsed = new URL(raw);
  } catch {
    throw new Error('Cannot parse owner/name from URL');
  }
  const host = parsed.host.toLowerCase();
  let path = parsed.pathname.replace(/^\/+|\/+$/g, '');
  const viewAt = path.indexOf('/-/');
  if (viewAt >= 0) path = path.slice(0, viewAt);
  path = path.replace(/\.git$/, '');
  let segments = path.split('/').filter(Boolean);
  if (TWO_SEGMENT_HOSTS.has(host)) segments = segments.slice(0, 2);
  if (segments.length < 2 || !segments.every((seg) => SEGMENT.test(seg) && seg !== '.' && seg !== '..')) {
    throw new Error('Cannot parse owner/name from URL');
  }
  const name = segments[segments.length - 1];
  const owner = segments.slice(0, -1).join('/');
  return { owner, name, url: `${parsed.protocol}//${parsed.host}/${segments.join('/')}.git`, host };
}
