/**
 * Indirection for the Prettier formatter, used only through dynamic
 * `import()` so the prettier/standalone bundle and its eight parser plugins
 * stay out of the static graph (and out of the shared `SproutProviders`
 * chunk). `formatter.ts` statically imports Prettier, so the library
 * build's shared-dynamic-import analysis would hoist it into the shared
 * chunk if a heavy entry imported it statically.
 */
export {
  formatCode,
  formatCodeWithConfigDiscovery,
  clearConfigCache,
  setConfigFetcher,
  type FormatResult,
} from './formatter';
