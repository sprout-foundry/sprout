/**
 * BuilderLayout + resolveBuilderArrangement.
 *
 * Pins the light-entry contract: the default arrangement and its per-kind
 * defaults (builder-mode changes, an open preview panel), slot merge
 * semantics, the fail-fast throw on an unknown kind, and per-view props
 * passthrough. The composite views are mocked to stubs that echo the props
 * they receive — they need the webui context stack, which these tests do
 * not provide (and which is not the unit under test).
 */

import { render, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

vi.mock('../components/ChatView', () => ({
  default: () => <div data-testid="builder-test-chat" />,
}));
vi.mock('../components/AgentChangesPanel', () => ({
  default: (props: { mode?: string }) => (
    <div data-testid="builder-test-changes" data-mode={props.mode ?? 'developer'} />
  ),
}));
vi.mock('../components/PreviewPanel', () => ({
  PreviewPanel: (props: { open?: boolean; onClose?: () => void }) => (
    <div data-testid="builder-test-preview-panel" data-open={String(!!props.open)} />
  ),
}));
vi.mock('@sprout/ui', async (importOriginal) => {
  const actual = (await importOriginal()) as Record<string, unknown>;
  return {
    ...actual,
    FileTree: () => <div data-testid="builder-test-file-tree" />,
    PreviewPane: () => <div data-testid="builder-test-preview-pane" />,
  };
});

import {
  BUILDER_SLOT_ORDER,
  BuilderLayout,
  DEFAULT_BUILDER_ARRANGEMENT,
  DEFAULT_BUILDER_PROPS,
  resolveBuilderArrangement,
} from './BuilderLayout';

describe('resolveBuilderArrangement', () => {
  it('returns the default arrangement when nothing is supplied', () => {
    expect(resolveBuilderArrangement()).toEqual(DEFAULT_BUILDER_ARRANGEMENT);
  });

  it('keeps the default for omitted slots', () => {
    const resolved = resolveBuilderArrangement({ center: ['previewPane'] });
    expect(resolved.left).toEqual(DEFAULT_BUILDER_ARRANGEMENT.left);
    expect(resolved.right).toEqual(DEFAULT_BUILDER_ARRANGEMENT.right);
    expect(resolved.overlay).toEqual(DEFAULT_BUILDER_ARRANGEMENT.overlay);
    expect(resolved.center).toEqual(['previewPane']);
  });

  it('replaces a provided slot and honors an explicit empty one', () => {
    const resolved = resolveBuilderArrangement({ left: [], overlay: ['chat'] });
    expect(resolved.left).toEqual([]);
    expect(resolved.overlay).toEqual(['chat']);
    expect(resolved.center).toEqual(DEFAULT_BUILDER_ARRANGEMENT.center);
  });

  it('throws a TypeError naming an unknown kind and listing the valid ones', () => {
    expect(() => resolveBuilderArrangement({ center: ['chaat'] })).toThrow(TypeError);
    expect(() => resolveBuilderArrangement({ center: ['chaat'] })).toThrow(/chaat/);
    expect(() => resolveBuilderArrangement({ center: ['chaat'] })).toThrow(/chat/);
  });

  it('returns a fresh object — mutating the result does not touch the default', () => {
    const resolved = resolveBuilderArrangement();
    resolved.center?.push('previewPane');
    expect(DEFAULT_BUILDER_ARRANGEMENT.center).toEqual(['chat']);
    expect(resolveBuilderArrangement()).toEqual(DEFAULT_BUILDER_ARRANGEMENT);
  });
});

describe('BuilderLayout', () => {
  it('renders the default arrangement: every view stub in its slot', () => {
    render(<BuilderLayout />);
    expect(screen.getByTestId('builder-layout')).toBeInTheDocument();
    for (const slot of BUILDER_SLOT_ORDER) {
      expect(screen.getByTestId(`builder-slot-${slot}`)).toBeInTheDocument();
    }
    expect(within(screen.getByTestId('builder-slot-left')).getByTestId('builder-test-file-tree')).toBeInTheDocument();
    expect(within(screen.getByTestId('builder-slot-center')).getByTestId('builder-test-chat')).toBeInTheDocument();
    expect(within(screen.getByTestId('builder-slot-right')).getByTestId('builder-test-changes')).toBeInTheDocument();
    expect(
      within(screen.getByTestId('builder-slot-overlay')).getByTestId('builder-test-preview-panel'),
    ).toBeInTheDocument();
  });

  it('applies the default per-kind props: builder changes, open preview', () => {
    render(<BuilderLayout />);
    expect(screen.getByTestId('builder-test-changes')).toHaveAttribute('data-mode', 'builder');
    expect(screen.getByTestId('builder-test-preview-panel')).toHaveAttribute('data-open', 'true');
  });

  it('host props replace a default per kind wholesale', () => {
    render(<BuilderLayout props={{ previewPanel: { open: false }, changes: { mode: 'developer' } }} />);
    expect(screen.getByTestId('builder-test-preview-panel')).toHaveAttribute('data-open', 'false');
    expect(screen.getByTestId('builder-test-changes')).toHaveAttribute('data-mode', 'developer');
  });

  it('honors an embedding-supplied arrangement wholesale', () => {
    render(<BuilderLayout arrangement={{ left: [], center: ['changes', 'chat'], right: [], overlay: [] }} />);
    const center = screen.getByTestId('builder-slot-center');
    expect(within(center).getByTestId('builder-test-changes')).toBeInTheDocument();
    expect(within(center).getByTestId('builder-test-chat')).toBeInTheDocument();
    expect(screen.queryByTestId('builder-test-file-tree')).not.toBeInTheDocument();
    expect(screen.queryByTestId('builder-test-preview-panel')).not.toBeInTheDocument();
  });

  it('applies a supplied className to the root', () => {
    render(<BuilderLayout className="host-shell" />);
    expect(screen.getByTestId('builder-layout')).toHaveClass('sprout-views-layout', 'host-shell');
  });

  it('exposes the defaults the entry exports', () => {
    expect(DEFAULT_BUILDER_PROPS.changes).toEqual({ mode: 'builder' });
    expect((DEFAULT_BUILDER_PROPS.previewPanel as { open: boolean }).open).toBe(true);
  });
});
