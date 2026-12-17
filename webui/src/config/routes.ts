/**
 * Client-route detection for the single-page app.
 *
 * The daemon answers every non-asset path with index.html (SPA fallback), so
 * the client is the only place that can tell a real app route from a typo'd
 * URL. The app has no router: the only paths it serves are the root (`/`) and
 * the SSH proxy base (`/ssh/{sessionKey}/...`, which ChatView,
 * useProjectFolderData and appStatePersistence key off), plus the terminal-only
 * view (`/full-terminal`). Everything else is an unknown route and gets the
 * not-found screen.
 *
 * A deployment may mount the app under a base path (`/webui/`, a studio
 * host's prefix); the browser's pathname carries it. The optional `basePath`
 * — the entry point's SSH-proxy base (`SPROUT_PROXY_BASE`) or the build's
 * base path (`import.meta.env.BASE_URL`) — is stripped before matching, so
 * `/webui/` still resolves to the app root.
 */

/** The SSH proxy base. Paths under it are real app routes, not unknown ones. */
export const SSH_ROUTE_PREFIX = '/ssh/';

/**
 * The terminal-only route: the full-viewport terminal view. Known to the SPA
 * (so it does not fall through to the not-found screen) and served by the
 * daemon's SPA fallback, which answers it with index.html.
 *
 * Not a prefix or sibling of `/terminal`: that path is the PTY WebSocket
 * endpoint, so this path must not start with it.
 */
export const TERMINAL_VIEW_PATH = '/full-terminal';

/** Strip a trailing slash (except for the root itself). */
function stripTrailingSlash(path: string): string {
  return path.length > 1 && path.endsWith('/') ? path.replace(/\/+$/, '') || '/' : path;
}

/**
 * The pathname relative to the app's mount point. An empty `basePath` leaves
 * the pathname untouched; a path that does not carry the base is returned
 * as-is (the server also accepts unprefixed requests).
 */
export function routePath(pathname: string, basePath = ''): string {
  const path = stripTrailingSlash(pathname || '/');
  const base = stripTrailingSlash(basePath || '');
  if (base === '/' || base === '') return path;
  if (path === base) return '/';
  if (path.startsWith(base + '/')) return path.slice(base.length);
  return path;
}

/**
 * True when `pathname` names a route the app actually renders: the root, the
 * terminal-only view, or anything under the SSH proxy base. Every other path
 * is an unknown route.
 */
export function isKnownRoute(pathname: string, basePath = ''): boolean {
  const path = routePath(pathname, basePath);
  return path === '/' || path === TERMINAL_VIEW_PATH || path.startsWith(SSH_ROUTE_PREFIX);
}

/** True when `pathname` names the terminal-only view — the full-viewport terminal. */
export function isTerminalViewRoute(pathname: string, basePath = ''): boolean {
  return routePath(pathname, basePath) === TERMINAL_VIEW_PATH;
}
