/**
 * Sprout webui MenuBar wrapper
 *
 * Thin adapter that wires up webui-specific contexts, hooks, and
 * custom-event dispatching to the pure @sprout/ui MenuBar component.
 *
 * All menu definitions and command routing live here; the pure
 * @sprout/ui MenuBar handles keyboard navigation, mnemonics, and
 * portal-based dropdown rendering.
 */
import { MenuBar, type MenuDefinition, type MenuBarItem } from '@sprout/ui';
import { useMemo, useCallback } from 'react';
import { getBootstrapConfig } from '../bootstrapAdapter';
import { capability } from '../config/mode';
import { useOptionalEditorManager } from '../contexts/EditorManagerContext';
import { useHotkeys } from '../contexts/HotkeyContext';
import { isLinkedScrollEnabled } from '../extensions/linkedScroll';
import { getActiveHost } from '../host';
import { useHost } from '../host/useHost';
import { hasCommandHandler, hasEventHandler, isAppShell, useCommandHandlerVersion } from '../services/commandHandlers';
import { collectBugReportEnvironment } from '../services/reportBug';
import { copy, formatCopy } from '../config/copy';

/* ------------------------------------------------------------------ */
/*  Menu definitions (identical to the original component)             */
/* ------------------------------------------------------------------ */

/**
 * What the File and Edit items act on. Save and the editing commands go to
 * the active text editor (useEditorEvents), close and save-all to the open
 * buffers, so each item is enabled only when its target exists.
 */
interface EditorMenuState {
  /** A buffer is active in the editor. */
  hasActiveBuffer: boolean;
  /** The active buffer is a text file in a code editor. */
  hasActiveTextEditor: boolean;
  openBufferCount: number;
  hasUnsavedBuffers: boolean;
}

const NO_EDITOR: EditorMenuState = {
  hasActiveBuffer: false,
  hasActiveTextEditor: false,
  openBufferCount: 0,
  hasUnsavedBuffers: false,
};

function buildMenus(editor: EditorMenuState): MenuDefinition[] {
  const noTextEditor = !editor.hasActiveTextEditor;

  // ── File menu ─────────────────────────────────────────────────
  const fileItems: MenuBarItem[] = [
    { label: copy('new.file'), commandId: 'new_file' },
    { label: copy('open.file.2'), commandId: 'quick_open' },
    { label: copy('save'), commandId: 'save_file', disabled: noTextEditor },
    { label: copy('save.all'), commandId: 'save_all_files', disabled: !editor.hasUnsavedBuffers },
    { divider: true },
    { label: copy('close.editor.2'), commandId: 'close_editor', disabled: !editor.hasActiveBuffer },
    { label: copy('close.all.editors'), commandId: 'close_all_editors', disabled: editor.openBufferCount === 0 },
    {
      label: copy('close.other.editors'),
      commandId: 'close_other_editors',
      disabled: !editor.hasActiveBuffer || editor.openBufferCount < 2,
    },
  ];

  // ── Edit menu ─────────────────────────────────────────────────
  const editItems: MenuBarItem[] = [
    { label: copy('undo'), commandId: 'undo', disabled: noTextEditor },
    { label: copy('redo'), commandId: 'redo', disabled: noTextEditor },
    { divider: true },
    { label: copy('cut'), commandId: 'editor_cut', disabled: noTextEditor },
    { label: copy('copy'), commandId: 'editor_copy', disabled: noTextEditor },
    { label: copy('paste'), commandId: 'editor_paste', disabled: noTextEditor },
    { divider: true },
    { label: copy('find'), commandId: 'editor_find', disabled: noTextEditor },
    { label: copy('find.and.replace'), commandId: 'editor_replace', disabled: noTextEditor },
    { label: copy('select.all'), commandId: 'editor_select_all', disabled: noTextEditor },
    { divider: true },
    { label: copy('command.palette'), commandId: 'command_palette' },
    { label: copy('toggle.file.explorer'), commandId: 'toggle_explorer' },
    { label: copy('toggle.sidebar'), commandId: 'toggle_sidebar' },
    { label: copy('toggle.terminal'), commandId: 'toggle_terminal' },
  ];

  // ── View menu ─────────────────────────────────────────────────
  // Local editor preferences: no signed-in user needed.
  const viewItems: MenuBarItem[] = [
    { label: copy('toggle.word.wrap'), commandId: 'editor_toggle_word_wrap', isToggle: true },
    { label: copy('toggle.minimap'), commandId: 'toggle_minimap', isToggle: true },
    { label: copy('toggle.linked.scrolling'), commandId: 'toggle_linked_scroll', isToggle: true },
  ];

  // ── Terminal menu ─────────────────────────────────────────────
  const terminalItems: MenuBarItem[] = [
    { label: copy('split.terminal.vertically.2'), commandId: 'split_terminal_vertical' },
    { label: copy('split.terminal.horizontally.2'), commandId: 'split_terminal_horizontal' },
  ];

  // ── Help menu ─────────────────────────────────────────────────
  const helpItems: MenuBarItem[] = [
    { label: copy('keyboard.shortcuts'), commandId: 'keyboard_shortcuts' },
    { divider: true },
    { label: copy('report.issue'), commandId: 'report_issue' },
    { divider: true },
    { label: copy('about.sprout'), commandId: 'about' },
  ];

  const menus: MenuDefinition[] = [
    { title: copy('file'), mnemonic: 'F', items: fileItems },
    { title: copy('edit'), mnemonic: 'E', items: editItems },
    { title: copy('view'), mnemonic: 'V', items: viewItems },
    { title: copy('help'), mnemonic: 'H', items: helpItems },
  ];

  // Append Terminal menu only when supported. buildMenus is a plain function
  // (not a component/hook), so it reads the capability through the non-React
  // host accessor at use time — the same host-or-fallback value the live mode
  // binding carries — rather than a module-scope snapshot.
  const supportsLocalTerminal =
    getActiveHost()?.capabilities.localTerminal ?? capability('supportsLocalTerminal', true, false);
  if (supportsLocalTerminal) {
    menus.splice(3, 0, { title: copy('terminal'), mnemonic: 'T', items: terminalItems });
  }

  return menus;
}

/* ------------------------------------------------------------------ */
/*  Handled-command filtering                                          */
/* ------------------------------------------------------------------ */

/** Commands the wrapper runs itself, whoever else is mounted. */
const SELF_HANDLED_COMMANDS = new Set(['about', 'report_issue']);
/** Commands the wrapper turns into a dedicated window event. */
const EVENT_COMMANDS: Record<string, string> = { keyboard_shortcuts: 'sprout:open-hotkeys-config' };

/**
 * Where each View toggle's current state lives, for the menu's check mark.
 * Word wrap and minimap are persisted editor settings; linked scrolling is
 * held by the linked-scroll extension.
 */
const TOGGLE_STATE: Record<string, () => boolean> = {
  editor_toggle_word_wrap: () => readStoredBoolean('editor:word-wrap-enabled', true),
  toggle_minimap: () => readStoredBoolean('editor:minimap-enabled', true),
  toggle_linked_scroll: isLinkedScrollEnabled,
};

function readStoredBoolean(key: string, defaultValue: boolean): boolean {
  try {
    const stored = localStorage.getItem(key);
    return stored === null ? defaultValue : stored === 'true';
  } catch {
    return defaultValue;
  }
}

/** Whether something acts on the menu item (always true in the standalone app). */
function isItemHandled(item: MenuBarItem): boolean {
  if (!item.commandId) return true;
  if (SELF_HANDLED_COMMANDS.has(item.commandId)) return true;
  const eventName = EVENT_COMMANDS[item.commandId];
  if (eventName) return hasEventHandler(eventName);
  return hasCommandHandler(item.commandId);
}

/** Drop leading, trailing and repeated dividers left behind by filtering. */
function tidyDividers(items: MenuBarItem[]): MenuBarItem[] {
  const out: MenuBarItem[] = [];
  for (const item of items) {
    if (item.divider && (out.length === 0 || out[out.length - 1].divider)) continue;
    out.push(item);
  }
  while (out.length > 0 && out[out.length - 1].divider) out.pop();
  return out;
}

/**
 * The menus with only the items something handles. The menu's commands are
 * handled by the app root; a host embedding the project folder without it gets the
 * items its own mounted listeners answer, and no menu bar at all when none of
 * the routed commands has a handler (the self-handled Help items alone do not
 * justify one).
 */
function handledMenus(menus: MenuDefinition[]): MenuDefinition[] {
  // The standalone app handles every command: keep the memoized menus as-is.
  if (isAppShell()) return menus;
  const anyRouted = menus.some((menu) =>
    menu.items.some((item) => item.commandId && !SELF_HANDLED_COMMANDS.has(item.commandId) && isItemHandled(item)),
  );
  if (!anyRouted) return [];
  return menus
    .map((menu) => ({ ...menu, items: tidyDividers(menu.items.filter(isItemHandled)) }))
    .filter((menu) => menu.items.length > 0);
}

/* ------------------------------------------------------------------ */
/*  Wrapper component                                                  */
/* ------------------------------------------------------------------ */

const MenuBarWrapper = (): JSX.Element | null => {
  const { hotkeys, hotkeyForCommand, isLoaded } = useHotkeys();
  const host = useHost();
  const editorManager = useOptionalEditorManager();

  const activeBuffer = editorManager?.activeBufferId ? editorManager.buffers.get(editorManager.activeBufferId) : null;
  const hasActiveBuffer = !!activeBuffer;
  const hasActiveTextEditor = activeBuffer?.kind === 'file';
  const openBufferCount = editorManager?.buffers.size ?? 0;
  let hasUnsavedBuffers = false;
  for (const buffer of editorManager?.buffers.values() ?? []) {
    if (buffer.isModified) {
      hasUnsavedBuffers = true;
      break;
    }
  }

  const allMenus = useMemo(
    () =>
      editorManager
        ? buildMenus({ hasActiveBuffer, hasActiveTextEditor, openBufferCount, hasUnsavedBuffers })
        : buildMenus(NO_EDITOR),
    [editorManager, hasActiveBuffer, hasActiveTextEditor, openBufferCount, hasUnsavedBuffers],
  );
  // Re-render (and re-filter) as command handlers mount and unmount.
  useCommandHandlerVersion();
  const menus = handledMenus(allMenus);

  /* ── Toggle state resolver ─────────────────────────────────── */
  const getToggleState = useCallback((commandId: string) => TOGGLE_STATE[commandId]?.() ?? false, []);

  /* ── Command execution ─────────────────────────────────────── */
  const handleCommandExecute = useCallback(
    (commandId: string) => {
      switch (commandId) {
        case 'keyboard_shortcuts':
          window.dispatchEvent(new CustomEvent('sprout:open-hotkeys-config'));
          break;
        case 'about': {
          const version = getBootstrapConfig().buildVersion || 'dev';
          alert(formatCopy('about.alert', { version }));
          break;
        }
        case 'report_issue':
          // The host resolves the intent: the local host opens the public
          // repository's prefilled new-issue page; a hosted platform resolves
          // it to its own support flow. No component hardcodes the URL.
          void host.navigation.open({ type: 'reportBug', environment: collectBugReportEnvironment() });
          break;
        default:
          window.dispatchEvent(new CustomEvent('sprout:hotkey', { detail: { commandId } }));
          break;
      }
    },
    [host],
  );

  /* ── Toggle command handler ────────────────────────────────── */
  // Toggles are ordinary hotkey commands: the app's hotkey command handler
  // forwards them to the editor (editor-toggle-* events), the same path
  // their keyboard shortcuts and the command palette take.
  const handleToggleCommand = useCallback((commandId: string) => {
    window.dispatchEvent(new CustomEvent('sprout:hotkey', { detail: { commandId } }));
  }, []);

  if (menus.length === 0) return null;

  return (
    <MenuBar
      menus={menus}
      onCommandExecute={handleCommandExecute}
      onToggleCommand={handleToggleCommand}
      hotkeyForCommand={hotkeys && isLoaded ? hotkeyForCommand : undefined}
      getToggleState={getToggleState}
    />
  );
};

export default MenuBarWrapper;
