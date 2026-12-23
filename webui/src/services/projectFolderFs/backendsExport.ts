/**
 * Barrel re-export so `projectFolderFs` has one import surface without a
 * circular dependency (index resolves backends; this file is the flat API).
 */
export { createMemoryFs } from './memoryFs';
export { createNativeBridgeFs, detectBridgeCall } from './nativeBridgeFs';
export { createRestFs } from './restFs';
export { getProjectFolderFs } from './index';
export { isProjectFolderFs, normalizeFsPath, WRITE_BATCH_CAP } from './types';
export type { CloneResult } from './cloneResult';
export { parseRepoRef, repoDir } from './repoRef';
export type { CloneProgress, CloneOpts } from './projectFolderGit';
export type {
  BatchResult,
  FsEntry,
  FsOk,
  FsResult,
  ListResult,
  ReadResult,
  StatResult,
  ProjectFolderFs,
  WriteEntry,
} from './types';
