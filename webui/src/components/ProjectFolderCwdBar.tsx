import { FolderTree, Plus } from 'lucide-react';
import { useMemo } from 'react';
import type { ReactElement } from 'react';
import { repoDir } from '../services/projectFolderFs/projectFolderGit';
import { copy } from '../config/copy';

/**
 * ProjectFolderCwdBar — the Files project folder row: one select that shows and
 * changes the session working directory shared by Files / Terminal / Git /
 * Agent (services/projectFolderCwd.ts), plus an optional "+ add project folder from
 * repo" trigger.
 *
 * Deliberately the SINGLE surface for the cwd — no companion chip repeating
 * the current value. The select itself always reflects reality: when the cwd
 * is a folder inside a repo (e.g. set by `cd` in the terminal), a dynamic
 * option is synthesized for it ("owner/name › sub/path") instead of the
 * select silently claiming the project folder.
 */

export interface ProjectFolderCwdBarProps {
  /** Session working directory, workspace-relative ('' = project folder). */
  cwd: string;
  /** Cloned repos in owner/name form (one selector entry each). */
  repos: string[];
  /** Called with the newly selected cwd ('' = project folder). */
  onChange: (cwd: string) => void;
  /**
   * Whether the cwd SELECT renders. Studio shells are single-workspace
   * (the gate modal picked the root; the shell owns it) and still show
   * the full row; the plain webui hides the selector — the root is fixed
   * for the daemon's lifetime and LocationSwitcher already names it —
   * but KEEPS the "+ add repo" button when onAddRepo is provided, since
   * this row is the only clone affordance in the Files panel.
   * Default: true.
   */
  showSelector?: boolean;
  /** Optional add-workspace trigger (cloud/local webui only; undefined hides the button). */
  onAddRepo?: () => void;
  /** Disables the add button while a clone is in flight. */
  addRepoDisabled?: boolean;
}

interface CwdOption {
  value: string;
  label: string;
}

/**
 * Selector options: 'Project folder' (the empty value, rendered by the
 * caller) sits above one entry per cloned repo. When the cwd is not a repo
 * root — a folder inside one, or any other workspace-relative path — a
 * dynamic option for it is appended so the current location stays visible
 * and re-selectable. Malformed repo entries are skipped, not fatal.
 */
export function buildCwdOptions(cwd: string, repos: string[]): CwdOption[] {
  const options: CwdOption[] = [];
  for (const repo of repos) {
    try {
      options.push({ value: repoDir(repo), label: repo });
    } catch {
      continue; // not owner/name — skip rather than break the row
    }
  }
  if (cwd !== '' && !options.some((option) => option.value === cwd)) {
    // Label a cwd inside a repo relative to that repo: repos/o/n/src/a →
    // "o/n › src/a". Anything else shows the raw path.
    const inRepo = cwd.startsWith('repos/') ? cwd.slice('repos/'.length).split('/') : null;
    const label = inRepo && inRepo.length >= 3 ? `${inRepo[0]}/${inRepo[1]} › ${inRepo.slice(2).join('/')}` : cwd;
    options.push({ value: cwd, label });
  }
  return options;
}

export default function ProjectFolderCwdBar({
  cwd,
  repos,
  onChange,
  showSelector = true,
  onAddRepo,
  addRepoDisabled,
}: ProjectFolderCwdBarProps): ReactElement | null {
  const options = useMemo(() => buildCwdOptions(cwd, repos), [cwd, repos]);
  const value = options.some((option) => option.value === cwd) ? cwd : '';
  if (!showSelector && !onAddRepo) return null;

  return (
    <div className="project-folder-cwd-bar" data-testid="project-folder-cwd-bar">
      {showSelector && (
        <label className="project-folder-cwd-select-label">
          <FolderTree size={13} aria-hidden="true" />
          <select
            className="project-folder-cwd-select"
            data-testid="project-folder-cwd-select"
            value={value}
            onChange={(e) => onChange(e.target.value)}
            title={cwd === '' ? 'Project folder' : cwd}
            aria-label={copy('working.directory')}
          >
            <option value="">{copy('project.folder')}</option>
            {options.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </label>
      )}
      {/* "+ Add" = add a workspace entry (clone), not an action on the
          loaded tree. Lives on the workspace row — next to the selector it
          feeds — instead of the tree header where it read as a GitHub-branded
          file operation. */}
      {onAddRepo && (
        <button
          type="button"
          className={`project-folder-add-repo-btn${showSelector ? '' : ' project-folder-add-repo-btn--labeled'}`}
          data-testid="project-folder-add-repo-btn"
          onClick={onAddRepo}
          disabled={addRepoDisabled}
          aria-label={copy('add.a.project.folder.from.a.repository')}
          title={copy('add.a.project.folder.from.a.repository')}
        >
          <Plus size={13} aria-hidden="true" />
          {/* Alone on the row, a bare "+" reads as a stray control. */}
          {!showSelector && <span>{copy('add.repository')}</span>}
        </button>
      )}
    </div>
  );
}
