import { describe, expect, it, vi } from 'vitest';

const copied: string[] = [];
vi.mock('./clipboard', () => ({ copyToClipboard: vi.fn(async (text: string) => void copied.push(text)) }));

import { writeOnlyClipboard } from './terminalClipboard';
import type { ClipboardSelectionType } from '@xterm/addon-clipboard';

describe('writeOnlyClipboard', () => {
  it('copies what a program writes to the system clipboard and never reads it back', async () => {
    await writeOnlyClipboard.writeText('c' as ClipboardSelectionType, 'hello');
    await writeOnlyClipboard.writeText('p' as ClipboardSelectionType, 'primary');
    expect(copied).toEqual(['hello']);
    expect(await writeOnlyClipboard.readText('c' as ClipboardSelectionType)).toBe('');
  });
});
