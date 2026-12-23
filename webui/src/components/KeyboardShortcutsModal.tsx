import { X } from 'lucide-react';
import { useEffect, useMemo } from 'react';
import { useHotkeys } from '../contexts/HotkeyContext';
import { copy } from '../config/copy';
import './KeyboardShortcutsModal.css';

interface KeyboardShortcutsModalProps {
  onClose: () => void;
}

interface ShortcutRow {
  commandId: string;
  labelKey: import('../config/copy').CopyKey;
}

interface ShortcutGroup {
  titleKey: import('../config/copy').CopyKey;
  shortcuts: ShortcutRow[];
}

const SHORTCUT_GROUPS: ShortcutGroup[] = [
  {
    titleKey: 'file',
    shortcuts: [
      { commandId: 'save_file', labelKey: 'save.current.file' },
      { commandId: 'save_all_files', labelKey: 'save.all.files' },
      { commandId: 'close_editor', labelKey: 'close.editor' },
    ],
  },
  {
    titleKey: 'navigation',
    shortcuts: [
      { commandId: 'focus_tab_1', labelKey: 'focus.tab.1' },
      { commandId: 'focus_tab_2', labelKey: 'focus.tab.2' },
      { commandId: 'focus_tab_3', labelKey: 'focus.tab.3' },
      { commandId: 'focus_tab_4', labelKey: 'focus.tab.4' },
      { commandId: 'focus_tab_5', labelKey: 'focus.tab.5' },
      { commandId: 'focus_tab_6', labelKey: 'focus.tab.6' },
      { commandId: 'focus_tab_7', labelKey: 'focus.tab.7' },
      { commandId: 'focus_tab_8', labelKey: 'focus.tab.8' },
      { commandId: 'focus_tab_9', labelKey: 'focus.tab.9' },
      { commandId: 'focus_next_tab', labelKey: 'next.tab' },
      { commandId: 'focus_prev_tab', labelKey: 'previous.tab' },
      { commandId: 'switch_to_editor', labelKey: 'switch.to.editor' },
      { commandId: 'switch_to_chat', labelKey: 'switch.to.chat' },
      { commandId: 'switch_to_git', labelKey: 'switch.to.git.2' },
    ],
  },
  {
    titleKey: 'editor',
    shortcuts: [
      { commandId: 'split_editor_horizontal', labelKey: 'split.editor.horizontally' },
      { commandId: 'format_document', labelKey: 'format.document' },
    ],
  },
];

const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

function KeyboardShortcutsModal({ onClose }: KeyboardShortcutsModalProps): JSX.Element {
  const { hotkeyForCommand } = useHotkeys();

  // Escape closes the modal
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, [onClose]);

  const groups = useMemo(
    () =>
      SHORTCUT_GROUPS.map((group) => ({
        title: copy(group.titleKey),
        titleKey: group.titleKey,
        shortcuts: group.shortcuts
          .map((row) => ({
            commandId: row.commandId,
            label: copy(row.labelKey),
            key: hotkeyForCommand(row.commandId),
          }))
          .filter((row) => row.key !== null),
      })).filter((group) => group.shortcuts.length > 0),
    [hotkeyForCommand],
  );

  const renderKey = (key: string) => {
    // Replace Cmd with the platform symbol on macOS for readability
    const display = isMac ? key.replace(/\bCmd\b/g, '⌘').replace(/\bCtrl\b/g, '⌃') : key;
    return display.split('+').map((part, idx, arr) => (
      <span key={`${part}-${idx}`} className="kb-key-sequence">
        <kbd className="kb-key">{part}</kbd>
        {idx < arr.length - 1 && <span className="kb-key-sep">+</span>}
      </span>
    ));
  };

  return (
    <div
      className="kb-modal-overlay"
      role="dialog"
      aria-modal="true"
      aria-label={copy('keyboard.shortcuts')}
      onClick={onClose}
    >
      <div className="kb-modal-card" onClick={(e) => e.stopPropagation()}>
        <div className="kb-modal-header">
          <h2 className="kb-modal-title">{copy('keyboard.shortcuts')}</h2>
          <button
            type="button"
            className="kb-modal-close"
            onClick={onClose}
            aria-label={copy('close.keyboard.shortcuts')}
          >
            <X size={16} />
          </button>
        </div>
        <div className="kb-modal-body">
          {groups.length === 0 ? (
            <div className="kb-modal-empty">{copy('no.shortcuts.configured.yet')}</div>
          ) : (
            groups.map((group) => (
              <section key={group.titleKey} className="kb-group">
                <h3 className="kb-group-title">{group.title}</h3>
                <ul className="kb-list">
                  {group.shortcuts.map((row) => (
                    <li key={row.commandId} className="kb-row">
                      <span className="kb-label">{row.label}</span>
                      <span className="kb-keys">{row.key && renderKey(row.key)}</span>
                    </li>
                  ))}
                </ul>
              </section>
            ))
          )}
        </div>
      </div>
    </div>
  );
}

export default KeyboardShortcutsModal;
