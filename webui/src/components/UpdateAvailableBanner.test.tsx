/**
 * UpdateAvailableBanner — the "new release available" pill. It renders only
 * when the daemon reports a newer release, persists its dismissal, and
 * dismisses on Escape as well as on the dismiss button.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { createElement } from 'react';
import UpdateAvailableBanner from './UpdateAvailableBanner';

const fetchRuntimeConfigMock = vi.fn();
vi.mock('../bootstrapAdapter', () => ({
  fetchRuntimeConfig: (..._args: unknown[]) => fetchRuntimeConfigMock(),
}));

const UPDATE = { current: '0.47.0', latest: '0.48.0' };
const DISMISS_KEY = 'sprout:update-banner-dismissed:0.48.0';

// The first two tests wait on banner dismissal, which is only as fast as the
// parallel CI worker lets React flush; keep the per-test budget comfortably
// above the bounded 5s waits so a loaded runner cannot fail the whole test.
vi.setConfig({ testTimeout: 20000 });

async function renderBanner() {
  render(createElement(UpdateAvailableBanner));
  return screen.findByRole('status', {}, { timeout: 5000 });
}

describe('UpdateAvailableBanner', () => {
  beforeEach(() => {
    localStorage.clear();
    fetchRuntimeConfigMock.mockReset();
  });

  it('renders the available-release notice and dismisses on Escape', async () => {
    fetchRuntimeConfigMock.mockResolvedValue({ update: UPDATE });
    await renderBanner();
    expect(screen.getByText(/0\.48\.0 is available/)).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'Escape' });
    // Bounded wait: the default 1s timeout is tight under parallel CI load.
    await waitFor(() => expect(screen.queryByRole('status')).toBeNull(), { timeout: 15000 });
    expect(localStorage.getItem(DISMISS_KEY)).toBeTruthy();
  }, 20000);

  it('dismisses on the dismiss button click', async () => {
    fetchRuntimeConfigMock.mockResolvedValue({ update: UPDATE });
    await renderBanner();
    fireEvent.click(screen.getByLabelText('Dismiss update notification'));
    await waitFor(() => expect(screen.queryByRole('status')).toBeNull(), { timeout: 5000 });
    expect(localStorage.getItem(DISMISS_KEY)).toBeTruthy();
  });

  it('does not dismiss on Escape when a focused field owns the key', async () => {
    fetchRuntimeConfigMock.mockResolvedValue({ update: UPDATE });
    await renderBanner();
    const typing = document.createElement('input');
    document.body.appendChild(typing);
    fireEvent.keyDown(typing, { key: 'Escape' });
    expect(screen.getByRole('status')).toBeTruthy();
  });

  it('stays hidden when the daemon reports no update', async () => {
    fetchRuntimeConfigMock.mockResolvedValue({});
    render(createElement(UpdateAvailableBanner));
    await waitFor(() => expect(fetchRuntimeConfigMock).toHaveBeenCalled());
    expect(screen.queryByRole('status')).toBeNull();
  });

  it('stays hidden when the version was already dismissed', async () => {
    localStorage.setItem(DISMISS_KEY, '123');
    fetchRuntimeConfigMock.mockResolvedValue({ update: UPDATE });
    render(createElement(UpdateAvailableBanner));
    await waitFor(() => expect(fetchRuntimeConfigMock).toHaveBeenCalled());
    expect(screen.queryByRole('status')).toBeNull();
  });
});
