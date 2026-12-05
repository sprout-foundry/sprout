import { ChevronDown, ChevronRight, GitBranch } from 'lucide-react';
import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react';
import type { ReactNode } from 'react';
import * as gitApi from '../../services/api/gitApi';
import type { GitRepository } from '../../services/api/types';
import { clientFetch } from '../../services/clientSession';
import { getGitRepoSelection, setGitRepoSelection, subscribeGitRepoSelection } from '../../services/gitRepoSelection';
import { debugLog } from '../../utils/log';
import GitSidebarPanel from '../GitSidebarPanel';
import type { SidebarGitPanelProps } from './gitPanelProps';
import './GitRepositoryList.css';

/**
 * Source Control's Changes view. A project folder that is a repository shows
 * its panel; one that holds several (a workspace's projects) lists them, each
 * with its branch and changes, and the open one shows its panel in place.
 */
export default function GitRepositoryList({
  gitPanel,
  whenNoRepository,
}: {
  gitPanel: SidebarGitPanelProps;
  /** Shown instead of the panel when the folder is not a repository and holds none. */
  whenNoRepository?: ReactNode;
}): JSX.Element | null {
  // undefined until the first answer.
  const [repos, setRepos] = useState<GitRepository[] | null | undefined>(undefined);
  const open = useSyncExternalStore(subscribeGitRepoSelection, getGitRepoSelection);

  const load = useCallback(() => {
    gitApi
      .getGitRepositories(clientFetch)
      .then((res) => {
        if (res.root_is_repo) setGitRepoSelection('');
        setRepos(res.root_is_repo ? null : (res.repositories ?? []));
      })
      .catch((err) => {
        // A host without the list (in-browser git, an older daemon) shows
        // the project folder's own panel.
        debugLog('[GitRepositoryList] list repositories:', err);
        setGitRepoSelection('');
        setRepos(null);
      });
  }, []);

  // Asked once per project folder; while the list shows, again whenever a
  // repository is opened or closed, or the open one's changes do (a commit,
  // a stage). A folder that is one repository has no list to keep current.
  useEffect(load, [load, gitPanel.projectFolder]);
  const status = gitPanel.gitStatus;
  const statusKey = status
    ? [
        status.branch,
        status.ahead,
        status.behind,
        status.staged.length,
        status.modified.length,
        status.untracked.length,
        status.deleted.length,
        status.renamed.length,
      ].join('|')
    : '';
  const listing = !!repos;
  // Opening or closing a repository is coming back to the list too.
  const seenKey = useRef(`${open}#${statusKey}`);
  useEffect(() => {
    const key = `${open}#${statusKey}`;
    if (key === seenKey.current) return;
    seenKey.current = key;
    if (listing) load();
  }, [open, statusKey, listing, load]);

  useEffect(() => {
    if (repos && open && !repos.some((r) => r.dir === open)) setGitRepoSelection('');
  }, [repos, open]);

  if (!repos || repos.length === 0) {
    if (whenNoRepository) return repos === undefined ? null : <>{whenNoRepository}</>;
    return <GitSidebarPanel {...gitPanel} />;
  }

  return (
    <ul className="git-repo-list" aria-label="Repositories">
      {repos.map((repo) => {
        const isOpen = repo.dir === open;
        return (
          <li key={repo.dir} className={`git-repo${isOpen ? ' is-open' : ''}`} data-git-repo={repo.dir}>
            <button
              type="button"
              className="git-repo-row"
              aria-expanded={isOpen}
              onClick={() => setGitRepoSelection(isOpen ? '' : repo.dir)}
            >
              {isOpen ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
              <span className="git-repo-name">{repo.name}</span>
              {repo.branch && (
                <span className="git-repo-branch">
                  <GitBranch size={12} />
                  {repo.branch}
                </span>
              )}
              {(repo.ahead > 0 || repo.behind > 0) && (
                <span className="git-repo-sync" title={`${repo.ahead} ahead, ${repo.behind} behind`}>
                  {repo.ahead > 0 && `↑${repo.ahead}`}
                  {repo.behind > 0 && `↓${repo.behind}`}
                </span>
              )}
              <span
                className={`git-repo-changes${repo.changes > 0 ? ' has-changes' : ''}`}
                aria-label={repo.changes === 1 ? '1 change' : `${repo.changes} changes`}
              >
                {repo.changes}
              </span>
            </button>
            {isOpen && (
              <div className="git-repo-panel">
                <GitSidebarPanel {...gitPanel} />
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}
