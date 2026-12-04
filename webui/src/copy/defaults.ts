/**
 * Host-contract copy pack — the single home for the built-in wording.
 *
 * A host (SP-160b) carries a `copy` pack on its `SproutHost` object: a
 * partial map of key → wording. Sprout renders the host's wording for the
 * keys it carries and the built-in default for the rest, so an embedding
 * can reword the surfaces it cares about without forking Sprout.
 *
 * One module, on purpose: every built-in default lives here and nowhere
 * else, so the shipped voice is auditable in one place. A component that
 * renders a surface on this list reads its wording through `resolveCopy`
 * rather than a literal — including a second affordance for the same
 * surface, which must read the same key.
 *
 * This is the host-contract seam, distinct from the `installCopy` registry
 * in `config/copy.ts` (the embedding seam): the host contract is the one
 * documented channel, and every host passes exactly one host object, so
 * its wording resolves through the host. A key is added here when a
 * component reads it through the resolver — the union is the set of live
 * channels, not a list of surfaces we might wire later.
 *
 * Resolution is literal: `resolveCopy(key)` is called where a string is
 * needed, so the value is read off the live host at render time, not
 * snapshotted. Do not cache a key into a constant — that freezes it.
 */

/**
 * Every copy key. Complete union, so a typo is a compile error.
 */
export type CopyKey = 'safety.linkLabel' | 'agent.name';

/**
 * Replacements a host may install. Partial: install only what you reword.
 * A blank (or missing) value falls back to the built-in default — a host
 * cannot hide a safety message by declaring an empty string.
 */
export type CopyPack = Partial<Record<CopyKey, string>>;

/**
 * The built-in wording, frozen: every key's value is asserted in
 * resolve.test.ts so a future edit cannot silently change the shipped UI.
 */
export const DEFAULT_COPY: Readonly<Record<CopyKey, string>> = Object.freeze({
  // The abuse-report link's wording. The presence of that surface is never
  // overridable — only its wording.
  'safety.linkLabel': 'Report a bug',
  // The agent's display name (notification titles, etc.).
  'agent.name': 'Sprout',
});

/** All keys, in declaration order. */
export const COPY_KEYS: readonly CopyKey[] = Object.freeze(Object.keys(DEFAULT_COPY) as CopyKey[]);
