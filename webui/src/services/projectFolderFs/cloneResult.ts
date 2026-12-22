/**
 * The result of a repository clone, shared by the chat picker and the
 * sidebar. Defined here (not in `projectFolderGit.ts`, which statically
 * imports isomorphic-git) so lightweight consumers only take the type.
 */
export interface CloneResult {
  repo: string;
  dir: string;
  entries: number;
  defaultBranch: string | null;
}
