/**
 * Git domain API types.
 */

export interface GitStatusEntry {
  path: string;
  status: string;
  staged: boolean;
}

/** A repository under the project folder (GET /api/git/repositories). */
export interface GitRepository {
  /** Its folder under the project folder: the `dir` every git call takes. */
  dir: string;
  name: string;
  branch: string;
  changes: number;
  ahead: number;
  behind: number;
}

export interface GitRepositoriesResponse {
  message: string;
  /** The project folder is in a repository itself: the panel shows that one. */
  root_is_repo: boolean;
  repositories: GitRepository[];
}

export interface GitStatusResponse {
  message: string;
  in_git_repo: boolean;
  status: {
    branch: string;
    ahead: number;
    behind: number;
    staged: GitStatusEntry[];
    modified: GitStatusEntry[];
    untracked: GitStatusEntry[];
    deleted: GitStatusEntry[];
    renamed: GitStatusEntry[];
    truncated?: boolean;
    in_git_repo: boolean;
  };
  files: Array<{ path: string; status: string; staged?: boolean }>;
  /** A caveat about the repository the panel shows alongside the status
   * (e.g. an in-browser repository imported without its history). */
  note?: string;
}

export interface GitBranchesResponse {
  message: string;
  current: string;
  branches: string[];
}

export interface GitBranchResponse {
  message: string;
  branch: string;
}

export interface GitPushPullResponse {
  message: string;
  output?: string;
}

export interface GitStageResponse {
  message: string;
  path: string;
}

export interface GitStageAllResponse {
  message: string;
}

export interface GitCommitResponse {
  message: string;
  commit: string;
}

export interface GitCommitMessageResponse {
  message: string;
  commit_message: string;
  provider?: string;
  model?: string;
  warnings?: string[];
}

export interface GitLogEntry {
  hash: string;
  short_hash: string;
  author: string;
  date: string;
  message: string;
  ref_names?: string;
}

export interface GitLogResponse {
  message: string;
  commits: GitLogEntry[];
  offset: number;
  limit: number;
  total: number;
}

export interface GitCommitDetailResponse {
  message: string;
  hash: string;
  short_hash: string;
  author: string;
  date: string;
  ref_names?: string;
  subject: string;
  files: Array<{ path: string; status: string }>;
  diff: string;
  stats: string;
}

export interface GitCommitFileDiffResponse {
  message: string;
  hash: string;
  path: string;
  diff: string;
  /** Full parent (hash^) version of the file; empty when added/truncated. */
  original_content?: string;
  /** Full commit (hash) version of the file; empty when deleted/truncated. */
  modified_content?: string;
  /** True when either full content exceeded the size cap and was omitted. */
  contents_truncated?: boolean;
}

export interface PullRequestResponse {
  success: boolean;
  url: string;
  number: number;
  state: string;
}

export interface GitDiffResponse {
  message: string;
  path: string;
  has_staged: boolean;
  has_unstaged: boolean;
  staged_diff: string;
  unstaged_diff: string;
  diff: string;
  /** Full HEAD version of the file (empty string when unavailable). */
  original_content?: string;
  /** Full working-tree version of the file (empty string when unavailable). */
  modified_content?: string;
  /** True when either full content exceeded the size cap and was omitted. */
  contents_truncated?: boolean;
}
