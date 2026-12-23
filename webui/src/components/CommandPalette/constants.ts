import { capability } from '../../config/mode';
import { getActiveHost } from '../../host';
import { isAppShell } from '../../services/commandHandlers';
import type { CommandDef } from './CommandPalette';
import { copy, type CopyKey } from '../../config/copy';

// ── Command definitions ────────────────────────────────────────────────────

interface CmdDefEntry {
  id: string;
  labelKey: CopyKey;
  categoryKey: CopyKey;
}

export const COMMAND_DEFINITIONS: CmdDefEntry[] = [
  { id: 'quick_open', labelKey: 'go.to.file', categoryKey: 'file' },
  { id: 'new_file', labelKey: 'new.file', categoryKey: 'file' },
  { id: 'save_file', labelKey: 'save.file', categoryKey: 'file' },
  { id: 'save_all_files', labelKey: 'save.all.files.2', categoryKey: 'file' },
  { id: 'close_editor', labelKey: 'close.editor.2', categoryKey: 'file' },
  { id: 'close_all_editors', labelKey: 'close.all.editors', categoryKey: 'file' },
  { id: 'close_other_editors', labelKey: 'close.other.editors', categoryKey: 'file' },
  { id: 'toggle_pin_tab', labelKey: 'toggle.pin.tab', categoryKey: 'file' },
  { id: 'command_palette', labelKey: 'show.all.commands', categoryKey: 'general' },
  { id: 'toggle_explorer', labelKey: 'toggle.file.explorer', categoryKey: 'view' },
  { id: 'toggle_sidebar', labelKey: 'toggle.sidebar', categoryKey: 'view' },
  { id: 'toggle_terminal', labelKey: 'toggle.terminal', categoryKey: 'view' },
  { id: 'toggle_preview', labelKey: 'toggle.preview.panel.2', categoryKey: 'view' },
  { id: 'split_editor_vertical', labelKey: 'split.editor.vertical', categoryKey: 'view' },
  { id: 'split_editor_horizontal', labelKey: 'split.editor.horizontal', categoryKey: 'view' },
  { id: 'focus_split_1', labelKey: 'focus.editor.split.1', categoryKey: 'view' },
  { id: 'focus_split_2', labelKey: 'focus.editor.split.2', categoryKey: 'view' },
  { id: 'focus_split_3', labelKey: 'focus.editor.split.3', categoryKey: 'view' },
  { id: 'focus_split_4', labelKey: 'focus.editor.split.4', categoryKey: 'view' },
  { id: 'focus_split_5', labelKey: 'focus.editor.split.5', categoryKey: 'view' },
  { id: 'focus_split_6', labelKey: 'focus.editor.split.6', categoryKey: 'view' },
  { id: 'split_terminal_vertical', labelKey: 'split.terminal.vertical', categoryKey: 'view' },
  { id: 'split_terminal_horizontal', labelKey: 'split.terminal.horizontal', categoryKey: 'view' },
  { id: 'editor_toggle_word_wrap', labelKey: 'toggle.word.wrap', categoryKey: 'view' },
  { id: 'toggle_minimap', labelKey: 'toggle.minimap', categoryKey: 'view' },
  { id: 'editor_cycle_whitespace_rendering', labelKey: 'cycle.whitespace.rendering', categoryKey: 'view' },
  { id: 'editor_toggle_relative_line_numbers', labelKey: 'toggle.relative.line.numbers', categoryKey: 'view' },
  { id: 'editor_toggle_inlay_hints', labelKey: 'toggle.inlay.hints', categoryKey: 'view' },
  { id: 'editor_toggle_code_lens', labelKey: 'toggle.reference.counts', categoryKey: 'view' },
  { id: 'editor_toggle_signature_help', labelKey: 'toggle.signature.help', categoryKey: 'view' },
  { id: 'editor_cycle_tab_size', labelKey: 'cycle.indent.size', categoryKey: 'view' },
  { id: 'editor_zoom_in', labelKey: 'editor.zoom.in', categoryKey: 'view' },
  { id: 'editor_zoom_out', labelKey: 'editor.zoom.out', categoryKey: 'view' },
  { id: 'editor_reset_zoom', labelKey: 'editor.reset.zoom', categoryKey: 'view' },
  { id: 'toggle_linked_scroll', labelKey: 'toggle.linked.scrolling', categoryKey: 'view' },
  { id: 'editor_toggle_format_on_save', labelKey: 'toggle.format.on.save', categoryKey: 'editor' },
  { id: 'editor_reveal_in_explorer', labelKey: 'reveal.active.file.in.explorer', categoryKey: 'editor' },
  { id: 'editor_copy_relative_path', labelKey: 'copy.active.file.path.relative', categoryKey: 'editor' },
  { id: 'editor_copy_absolute_path', labelKey: 'copy.active.file.path.absolute', categoryKey: 'editor' },
  { id: 'editor_open_live_preview', labelKey: 'open.live.preview.svg.html', categoryKey: 'editor' },
  { id: 'editor_toggle_markdown_preview', labelKey: 'toggle.markdown.preview.2', categoryKey: 'editor' },
  { id: 'reset_saved_layout', labelKey: 'reset.saved.layout', categoryKey: 'view' },
  { id: 'focus_next_tab', labelKey: 'focus.next.tab', categoryKey: 'navigation' },
  { id: 'focus_prev_tab', labelKey: 'focus.previous.tab', categoryKey: 'navigation' },
  { id: 'switch_to_chat', labelKey: 'switch.to.chat.2', categoryKey: 'navigation' },
  { id: 'switch_to_editor', labelKey: 'switch.to.editor.2', categoryKey: 'navigation' },
  { id: 'switch_to_git', labelKey: 'switch.to.git', categoryKey: 'navigation' },
  { id: 'open_hotkeys_config', labelKey: 'edit.keyboard.shortcuts', categoryKey: 'preferences' },
  { id: 'format_document', labelKey: 'format.document.2', categoryKey: 'editor' },
  { id: 'editor_find_all_references', labelKey: 'find.all.references', categoryKey: 'editor' },
  { id: 'editor_workspace_symbol', labelKey: 'go.to.symbol.in.workspace', categoryKey: 'editor' },
  { id: 'editor_goto_symbol', labelKey: 'go.to.symbol.in.file', categoryKey: 'editor' },
];

// Terminal commands are filtered at USE time, not module scope: the capability
// comes from the active host (set once at startup by the entry point), so a
// module-scope filter here would freeze the boot-time value for the session.
// A plain function (no React render context) reads it through the non-React
// host accessor, falling back to the mode/adapter default when no host is set.
export function visibleCommands(): CommandDef[] {
  const supportsLocalTerminal =
    getActiveHost()?.capabilities.localTerminal ?? capability('supportsLocalTerminal', true, false);
  return COMMAND_DEFINITIONS.filter((cmd) => {
    // The standalone app opens its preview panel from the Code header toggle;
    // the command is for a composed project folder, whose palette lists it only
    // while a preview panel has registered to handle it.
    if (cmd.id === 'toggle_preview' && isAppShell()) return false;
    if (!supportsLocalTerminal && (cmd.id === 'split_terminal_vertical' || cmd.id === 'split_terminal_horizontal')) {
      return false;
    }
    return true;
  }).map((cmd) => ({
    id: cmd.id,
    label: copy(cmd.labelKey),
    category: copy(cmd.categoryKey),
  }));
}

// ── File browsing constants ────────────────────────────────────────────────

export const MAX_FILE_RESULTS = 100;
export const MAX_INDEXED_FILES = 12000;
export const MAX_INDEXED_DIRECTORIES = 3000;
export const SKIP_DIRECTORIES = new Set([
  '.git',
  'node_modules',
  '.next',
  'dist',
  'build',
  '__pycache__',
  '.venv',
  'vendor',
  // TCC-protected / never-a-project home folders (macOS, XDG, Windows
  // profile, cloud-sync roots). Listing any of these raises a macOS
  // privacy prompt, so they must never enter the crawl queue even when
  // the user consented to a home project folder.
  'Library',
  'Applications',
  'Documents',
  'Desktop',
  'Downloads',
  'Pictures',
  'Music',
  'Movies',
  'Public',
  'Videos',
  'Templates',
  'AppData',
  'OneDrive',
  'Contacts',
  'Favorites',
  'Links',
  'Saved Games',
  'Searches',
  'Dropbox',
  'Google Drive',
  'iCloud Drive',
]);
export const MAX_DIRECTORY_DEPTH = 8;
export const MAX_SYMBOL_RESULTS = 100;

// ── Prefix-based auto-detection ──────────────────────────────────────────

export const COMMAND_PREFIX = '>';
export const SYMBOL_PREFIXES = ['@', '#'];
