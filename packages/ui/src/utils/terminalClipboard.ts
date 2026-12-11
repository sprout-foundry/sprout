import { ClipboardAddon, type IClipboardProvider } from '@xterm/addon-clipboard';
import { copyToClipboard } from './clipboard';

/**
 * OSC 52 for a terminal: a program in it (Claude Code's /copy, tmux, vim) can
 * put text on the system clipboard, but never read the clipboard back.
 */
export const writeOnlyClipboard: IClipboardProvider = {
  readText: () => '',
  writeText: async (selection, text) => {
    if (String(selection) !== 'c') return;
    await copyToClipboard(text).catch(() => undefined);
  },
};

export function terminalClipboardAddon(): ClipboardAddon {
  return new ClipboardAddon(undefined, writeOnlyClipboard);
}
