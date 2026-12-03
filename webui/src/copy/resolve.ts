/**
 * resolveCopy — resolve a copy key against the active host.
 *
 * Resolution order:
 *   1. the active host's `copy` pack (non-empty value),
 *   2. the built-in default from defaults.ts.
 *
 * An absent host, a blank value, or a key the host did not carry all fall
 * through to the default. This is a function call, not a module-scope
 * constant: the value is read at render time, so a host that sets its pack
 * late (a mounted project folder, a late bootstrap) is still observed.
 *
 * Unlike the `installCopy` registry in `config/copy.ts`, this resolver
 * returns the host's wording or the shipped default — nothing else. The
 * host contract is one channel; do not add a third lookup layer here.
 */

import { getActiveHost } from '../host/accessor';
import { DEFAULT_COPY, type CopyKey } from './defaults';

/**
 * Resolve a copy key. An unknown key falls back to the key itself rather
 * than throwing: a missing word must not blank the chrome or take a render
 * down.
 */
export function resolveCopy(key: CopyKey): string {
  const host = getActiveHost();
  const override = host?.copy?.[key];
  if (typeof override === 'string' && override.trim() !== '') return override;
  const fallback = (DEFAULT_COPY as Record<string, string | undefined>)[key as string];
  return typeof fallback === 'string' ? fallback : String(key);
}
