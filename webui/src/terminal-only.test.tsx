import { render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TerminalOnlyApp } from './terminal-only';

vi.mock('./providers', () => ({
  SproutProviders: ({ children }: { children: ReactNode }) => <div data-testid="providers">{children}</div>,
}));

vi.mock('./views/SpacesTerminalView', () => ({
  SpacesTerminalView: () => <div data-testid="spaces-terminal" />,
}));

describe('TerminalOnlyApp', () => {
  beforeEach(() => {
    document.title = '';
  });

  it('renders the terminal view inside the full-viewport shell', () => {
    render(<TerminalOnlyApp />);
    expect(screen.getByTestId('terminal-only')).toBeInTheDocument();
    expect(screen.getByTestId('spaces-terminal')).toBeInTheDocument();
  });

  it('sets the document title', () => {
    render(<TerminalOnlyApp />);
    expect(document.title).toBe('Sprout Terminal');
  });
});
