import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import * as gitApi from '../../services/api/gitApi';
import { getGitDir, projectFolderPathInGitDir, setGitRepoSelection } from '../../services/gitRepoSelection';
import type { SidebarGitPanelProps } from './gitPanelProps';
import GitRepositoryList from './GitRepositoryList';

vi.mock('../GitSidebarPanel', () => ({ default: () => <div data-testid="git-panel" /> }));
vi.mock('../../services/clientSession', () => ({ clientFetch: vi.fn() }));

const gitPanel = { gitStatus: null } as unknown as SidebarGitPanelProps;

afterEach(() => {
  vi.restoreAllMocks();
  setGitRepoSelection('');
});

describe('GitRepositoryList', () => {
  it('lists the repositories under the folder and opens one in place', async () => {
    vi.spyOn(gitApi, 'getGitRepositories').mockResolvedValue({
      message: 'success',
      root_is_repo: false,
      repositories: [
        { dir: 'api', name: 'api', branch: 'main', changes: 0, ahead: 0, behind: 0 },
        { dir: 'shop', name: 'shop', branch: 'feature/menu', changes: 3, ahead: 1, behind: 0 },
      ],
    });
    render(<GitRepositoryList gitPanel={gitPanel} />);
    const shop = await screen.findByRole('button', { name: /shop/ });
    expect(screen.getByRole('button', { name: /api/ })).toBeInTheDocument();
    expect(screen.getByLabelText('3 changes')).toBeInTheDocument();
    expect(screen.queryByTestId('git-panel')).toBeNull();

    fireEvent.click(shop);
    expect(shop.getAttribute('aria-expanded')).toBe('true');
    expect(screen.getByTestId('git-panel')).toBeInTheDocument();
    expect(getGitDir()).toBe('shop');
    expect(projectFolderPathInGitDir('src/menu.ts')).toBe('shop/src/menu.ts');

    fireEvent.click(shop);
    expect(screen.queryByTestId('git-panel')).toBeNull();
    expect(getGitDir()).toBe('');
    // Opening and closing a repository refreshed the counts each time.
    expect(gitApi.getGitRepositories).toHaveBeenCalledTimes(3);
  });

  it("shows the folder's own panel when it is a repository, and forgets a repository opened elsewhere", async () => {
    setGitRepoSelection('shop');
    vi.spyOn(gitApi, 'getGitRepositories').mockResolvedValue({
      message: 'success',
      root_is_repo: true,
      repositories: [],
    });
    render(<GitRepositoryList gitPanel={gitPanel} />);
    expect(await screen.findByTestId('git-panel')).toBeInTheDocument();
    expect(screen.queryByRole('list', { name: 'Repositories' })).toBeNull();
    expect(getGitDir()).toBe('');
  });

  it("shows the folder's own panel when the host cannot list repositories", async () => {
    vi.spyOn(gitApi, 'getGitRepositories').mockRejectedValue(new Error('404'));
    render(<GitRepositoryList gitPanel={gitPanel} />);
    expect(await screen.findByTestId('git-panel')).toBeInTheDocument();
  });

  it('lists the repositories again only when the open one changed', async () => {
    const list = vi.spyOn(gitApi, 'getGitRepositories').mockResolvedValue({
      message: 'success',
      root_is_repo: false,
      repositories: [{ dir: 'shop', name: 'shop', branch: 'main', changes: 1, ahead: 0, behind: 0 }],
    });
    const status = (modified: number) =>
      ({
        gitStatus: {
          branch: 'main',
          ahead: 0,
          behind: 0,
          staged: [],
          modified: Array.from({ length: modified }, (_, i) => ({ path: `f${i}`, status: 'M' })),
          untracked: [],
          deleted: [],
          renamed: [],
        },
      }) as unknown as SidebarGitPanelProps;
    const { rerender } = render(<GitRepositoryList gitPanel={status(1)} />);
    await screen.findByRole('button', { name: /shop/ });
    expect(list).toHaveBeenCalledTimes(1);
    rerender(<GitRepositoryList gitPanel={status(1)} />);
    expect(list).toHaveBeenCalledTimes(1);
    rerender(<GitRepositoryList gitPanel={status(2)} />);
    expect(list).toHaveBeenCalledTimes(2);
  });

  it('does not list again for a folder that is one repository', async () => {
    const list = vi
      .spyOn(gitApi, 'getGitRepositories')
      .mockResolvedValue({ message: 'success', root_is_repo: true, repositories: [] });
    const panel = (branch: string) =>
      ({
        gitStatus: { branch, ahead: 0, behind: 0, staged: [], modified: [], untracked: [], deleted: [], renamed: [] },
      }) as unknown as SidebarGitPanelProps;
    const { rerender } = render(<GitRepositoryList gitPanel={panel('main')} />);
    await screen.findByTestId('git-panel');
    rerender(<GitRepositoryList gitPanel={panel('feature')} />);
    expect(list).toHaveBeenCalledTimes(1);
  });
});
