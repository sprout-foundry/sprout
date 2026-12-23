/**
 * Editor file paths — the project folder seam and the pure path helpers.
 *
 * The LSP client caches the project folder synchronously so path resolution
 * works before anything else asks (layout restore and the first LSP connect
 * both seed it). It used to live inside the LSP client service, which dragged
 * the whole CodeMirror graph in behind any importer of the path helpers.
 * This module is that cache plus the path logic, kept free of any heavy
 * dependencies so the chat and provider stacks can use it; the LSP service
 * delegates to it for its own reads.
 */

import { getProjectFolderCwd, normalizeProjectFolderCwd, resolveProjectFolderPath } from './projectFolderCwd';
import { getProjectFolder } from './projectFolderStore';

/** The cached project folder, seeded by layout restore / project folder change. */
let cachedProjectFolder = '';

/** The cached project folder as the path resolvers see it. */
export function getEditorFilePathProjectFolder(): string {
  return cachedProjectFolder;
}

/** Seed the cached project folder (layout restore, project folder change). */
export function setEditorFilePathProjectFolder(path: string): void {
  cachedProjectFolder = path;
}

/**
 * The project folder, from whichever source knows it.
 *
 * The cached value is the fast path but is only seeded by layout restore and
 * the first LSP connect, so it is empty for a while after boot (and stays
 * empty in a host shell that never restores a layout). The project folder
 * store is populated by the app's own project folder fetch, so it covers that
 * window. Callers that resolve or strip a workspace-relative path must use
 * this rather than the cache alone: an empty root silently turns a relative
 * path into an absolute one (or leaves an absolute path unstripped), which is
 * how a path comparison against the file tree's relative node paths stops
 * matching.
 */
export function getProjectFolderPath(): string {
  return cachedProjectFolder || getProjectFolder();
}

/**
 * Resolve a path that may be workspace-relative (or session-cwd-relative)
 * to an absolute filesystem path.
 *
 * Buffer paths arrive from many entry points (file tree, chat links,
 * terminal links, deep links, semantic go-to-definition) and not all of
 * them produce absolute paths. The LSP document URI must point at the real
 * on-disk location or the language server cannot resolve node_modules /
 * module paths, so every import shows "Cannot find module …".
 *
 * Passes through absolute paths, file:// URIs, and virtual paths
 * (`__workspace/…`) unchanged; resolves relative paths against the session
 * cwd (when one is set) and then the project folder. When the project folder
 * root is not yet cached the path is returned as-is rather than guessed.
 */
export function resolveEditorFilePath(path: string): string {
  if (!path) return path;
  if (path.startsWith('file://')) return uriToFilePath(path);

  const normalized = path.replace(/\\/g, '/');
  if (normalized.startsWith('/') || /^[A-Za-z]:\//.test(normalized)) {
    return normalized;
  }

  // Virtual buffers (untitled files from Ctrl+N, chat tabs, compare/diff
  // views) live under the synthetic `__workspace/` prefix and have no
  // on-disk counterpart. Resolving them against the project folder would
  // make `<root>/__workspace/untitled-123` look like a real file path: the
  // save path's virtual-buffer branch and every `startsWith('__workspace/')`
  // guard downstream would miss, and a save would write the synthetic name
  // to disk as a literal `__workspace/` directory inside the project folder.
  if (normalized.startsWith('__workspace/')) return normalized;

  // Resolve cwd-relative paths (terminal links, agent output under a
  // session cwd) to workspace-relative first.
  let projectFolderRelative = normalized;
  const cwdNormalized = normalizeProjectFolderCwd(normalized);
  if (cwdNormalized !== null && cwdNormalized !== '') {
    const cwd = getProjectFolderCwd();
    if (cwd) {
      projectFolderRelative = resolveProjectFolderPath(normalized, cwd);
    }
  }

  const root = getProjectFolderPath();
  if (!root) return projectFolderRelative;
  return `${root.replace(/\/+$/, '')}/${projectFolderRelative.replace(/^\//, '')}`;
}

/**
 * Convert a project folder path to a file:// URI.
 *
 * Relative paths are resolved against the project folder first (see
 * resolveEditorFilePath) so the resulting URI always points at the real
 * on-disk location.
 */
export function getFileURI(filePath: string): string {
  if (!filePath) return '';

  const resolved = resolveEditorFilePath(filePath);

  let normalized = resolved.replace(/\\/g, '/');
  if (!normalized.startsWith('/')) {
    // Windows path - add leading slash
    normalized = '/' + normalized;
  }

  return `file://${normalized}`;
}

/**
 * Convert a file:// URI back to a file path.
 */
export function uriToFilePath(uri: string): string {
  if (uri.startsWith('file://')) {
    const pathPart = uri.replace(/^file:\/?\/+/, '/');
    return decodeURIComponent(pathPart);
  }
  return uri;
}
