/**
 * useEditorContextMenu — manages context menu state and handlers.
 *
 * Extracts context menu logic from EditorPane:
 * - State: contextMenu, projectFolder
 * - Handlers: handleEditorContextMenu, handleCopySelection, handleRevealInExplorer
 * - Handlers: handleCopyRelativePath, handleCopyAbsolutePath
 * - Handlers: handleGoToDefinitionFromMenu, handleFindAllReferencesFromMenu
 * - Workspace root fetch effect
 * - Prettier config fetcher setup
 *
 * Target: ~250 lines
 */

import type { EditorView } from '@codemirror/view';
import { useState, useEffect, useCallback, useRef } from 'react';
import { resolveLanguageId } from '../extensions/languageRegistry';
import { ApiService } from '../services/api';
import { useProjectFolder } from '../services/projectFolderStore';
import type { EditorBuffer } from '../types/editor';
import { copyToClipboard } from '../utils/clipboard';
import { debugLog, warn } from '../utils/log';

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

export interface ContextMenuState {
  x: number;
  y: number;
  hasSelection: boolean;
  languageId: string;
}

export interface UseEditorContextMenuReturn {
  contextMenu: ContextMenuState | null;
  projectFolder: string;
  hideContextMenu: () => void;
  handleEditorContextMenu: (e: React.MouseEvent) => void;
  handleCopySelection: () => void;
  handleRevealInExplorer: () => void;
  handleCopyRelativePath: () => void;
  handleCopyAbsolutePath: () => void;
  handleGoToDefinitionFromMenu: () => void;
  handleFindAllReferencesFromMenu: () => void;
}

export interface UseEditorContextMenuCallbacks {
  onGoToDefinition?: () => void;
  onFindAllReferences?: () => void;
}

/**
 * Hook that manages context menu state and handlers.
 *
 * @param buffer - Current buffer (kept for legacy compatibility but not used in deps)
 * @param bufferRef - Ref to current buffer (avoids callback instability on content changes)
 * @param viewRef - Ref to CodeMirror EditorView
 * @param callbacks - Optional callbacks for semantic actions
 */
export function useEditorContextMenu(
  _buffer: EditorBuffer | null | undefined,
  bufferRef: React.RefObject<EditorBuffer | null | undefined>,
  viewRef: React.MutableRefObject<EditorView | null>,
  callbacks?: UseEditorContextMenuCallbacks,
): UseEditorContextMenuReturn {
  // ---------------------------------------------------------------------------
  // Destructure callbacks for stable dependency arrays
  // ---------------------------------------------------------------------------
  const { onGoToDefinition, onFindAllReferences } = callbacks ?? {};

  // ---------------------------------------------------------------------------
  // State
  // ---------------------------------------------------------------------------

  const [contextMenu, setContextMenu] = useState<ContextMenuState | null>(null);
  const projectFolder = useProjectFolder();

  // ---------------------------------------------------------------------------
  // Helpers
  // ---------------------------------------------------------------------------

  const apiService = useRef(ApiService.getInstance()).current;

  const hideContextMenu = useCallback(() => {
    setContextMenu(null);
  }, []);

  const getLanguageId = useCallback((): string => {
    const buf = bufferRef.current;
    if (!buf || !buf.file || buf.file.isDir) return '';
    if (buf.kind !== 'file') return '';
    const langId =
      resolveLanguageId(buf.languageOverride, buf.file.ext?.replace(/^\./, ''), buf.file.name).languageId ?? '';
    return langId;
  }, []);

  // ---------------------------------------------------------------------------
  // Context menu handlers
  // ---------------------------------------------------------------------------

  const handleEditorContextMenu = useCallback(
    (e: React.MouseEvent) => {
      e.preventDefault();
      e.stopPropagation();
      const buf = bufferRef.current;
      if (!buf || !buf.file || buf.file.isDir) return;
      if (buf.kind !== 'file') return;
      const hasSelection = !!viewRef.current && !viewRef.current.state.selection.main.empty;
      const langId = getLanguageId();
      setContextMenu({ x: e.clientX, y: e.clientY, hasSelection, languageId: langId });
    },
    [viewRef, getLanguageId],
  );

  const handleCopySelection = useCallback(() => {
    if (!viewRef.current) return;
    const state = viewRef.current.state;
    const text = state.sliceDoc(state.selection.main.from, state.selection.main.to);
    copyToClipboard(text).catch((err) => {
      debugLog('Clipboard write failed for selection:', err);
    });
    hideContextMenu();
  }, [viewRef, hideContextMenu]);

  const handleRevealInExplorer = useCallback(() => {
    const buf = bufferRef.current;
    if (!buf || !buf.file) return;
    window.dispatchEvent(
      new CustomEvent('sprout:reveal-in-explorer', {
        detail: { path: buf.file.path },
      }),
    );
    hideContextMenu();
  }, [hideContextMenu]);

  const handleCopyRelativePath = useCallback(() => {
    const buf = bufferRef.current;
    if (!buf || !buf.file) return;
    copyToClipboard(buf.file.path).catch((err) => {
      debugLog('Clipboard write failed for relative path:', err);
    });
    hideContextMenu();
  }, [hideContextMenu]);

  const handleCopyAbsolutePath = useCallback(() => {
    const buf = bufferRef.current;
    if (!buf || !buf.file) return;
    const root = projectFolder.replace(/\/+$/, '');
    copyToClipboard(`${root}/${buf.file.path}`).catch((err) => {
      debugLog('Clipboard write failed for absolute path:', err);
    });
    hideContextMenu();
  }, [projectFolder, hideContextMenu]);

  const handleGoToDefinitionFromMenu = useCallback(() => {
    hideContextMenu();
    onGoToDefinition?.();
  }, [hideContextMenu, onGoToDefinition]);

  const handleFindAllReferencesFromMenu = useCallback(() => {
    hideContextMenu();
    onFindAllReferences?.();
  }, [hideContextMenu, onFindAllReferences]);

  // ---------------------------------------------------------------------------
  // Formatter config
  // ---------------------------------------------------------------------------

  useEffect(() => {
    // The formatter module is loaded lazily (Prettier stays out of the
    // static graph), so register the fetcher when it arrives; a failed
    // chunk load must not surface as an unhandled rejection, and a format
    // that ran first may already have cached the empty default config.
    void import('../services/formatterLazy')
      .then(({ setConfigFetcher }) =>
        setConfigFetcher(async (filePath: string) => {
          return apiService.getPrettierConfig(filePath);
        }),
      )
      .catch((err) => debugLog(`Formatter config fetcher registration failed: ${String(err)}`));
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  return {
    contextMenu,
    projectFolder,
    hideContextMenu,
    handleEditorContextMenu,
    handleCopySelection,
    handleRevealInExplorer,
    handleCopyRelativePath,
    handleCopyAbsolutePath,
    handleGoToDefinitionFromMenu,
    handleFindAllReferencesFromMenu,
  };
}
