import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type * as host from '../host';
import { NotFound } from './NotFound';

vi.mock('./NotFound.css', () => ({}));
vi.mock('../host', async () => {
  const actual = await vi.importActual<typeof host>('../host');
  return { ...actual, useHost: () => actual.localHost };
});

describe('NotFound', () => {
  it('renders the panel with the unknown path and a way back', () => {
    render(<NotFound pathname="/definitely-not-a-page" />);
    const panel = screen.getByTestId('not-found');
    expect(panel).toBeTruthy();
    expect(screen.getByRole('heading', { name: /page not found/i })).toBeTruthy();
    expect(screen.getByText('/definitely-not-a-page')).toBeTruthy();
    const home = screen.getByRole('link', { name: /back to sprout/i }) as HTMLAnchorElement;
    expect(home.getAttribute('href')).toBe('/');
  });

  it('honors a mount base for the home link', () => {
    render(<NotFound pathname="/webui/nope" homeHref="/webui/" />);
    const home = screen.getByRole('link', { name: /back to sprout/i }) as HTMLAnchorElement;
    expect(home.getAttribute('href')).toBe('/webui/');
  });
});
