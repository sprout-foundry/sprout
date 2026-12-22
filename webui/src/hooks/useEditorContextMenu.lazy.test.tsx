import { describe, it, expect, vi, beforeEach } from 'vitest';
import { renderHook, waitFor } from '@testing-library/react';

const apiMock = vi.hoisted(() => ({
  getPrettierConfig: vi.fn().mockResolvedValue({ singleQuote: true }),
}));

vi.mock('../services/api', () => ({
  ApiService: { getInstance: () => apiMock },
}));

vi.mock('../services/projectFolderStore', () => ({
  useProjectFolder: () => ({ path: '/workspace' }),
}));

const formatterLazy = vi.hoisted(() => ({
  setConfigFetcher: vi.fn(),
}));
vi.mock('../services/formatterLazy', () => formatterLazy);

import { useEditorContextMenu } from './useEditorContextMenu';

const buffer = {
  id: 'b1',
  file: { path: '/workspace/a.ts', size: 10 },
  content: 'const x=1;',
} as any;

describe('useEditorContextMenu formatter config wiring (lazy)', () => {
  beforeEach(() => {
    formatterLazy.setConfigFetcher.mockClear();
    apiMock.getPrettierConfig.mockClear();
  });

  it('registers a fetcher that delegates to ApiService.getPrettierConfig', async () => {
    const viewRef = { current: null };
    const bufferRef = { current: buffer };
    renderHook(() =>
      useEditorContextMenu(buffer, bufferRef as any, viewRef as any, {} as any),
    );
    await waitFor(() => expect(formatterLazy.setConfigFetcher).toHaveBeenCalledTimes(1));

    const fetcher = formatterLazy.setConfigFetcher.mock.calls[0][0];
    await expect(fetcher('/workspace/a.ts')).resolves.toEqual({ singleQuote: true });
    expect(apiMock.getPrettierConfig).toHaveBeenCalledWith('/workspace/a.ts');
  });
});
