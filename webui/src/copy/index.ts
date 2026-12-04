/**
 * The host-contract copy pack — public surface.
 *
 * The pack (`SproutHost.copy`) and its resolver live here; the types are
 * re-exported from the host entry point so hosts can type their pack.
 */

export { DEFAULT_COPY, COPY_KEYS } from './defaults';
export type { CopyKey, CopyPack } from './defaults';
export { resolveCopy } from './resolve';
