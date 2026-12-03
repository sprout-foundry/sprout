/**
 * Host-contract copy pack — the single home for the built-in wording.
 *
 * A host (SP-160b) carries a `copy` pack on its `SproutHost` object: a
 * partial map of key → wording. Sprout renders the host's wording for the
 * keys it carries and the built-in default for the rest, so an embedding
 * can reword the surfaces it cares about without forking Sprout.
 *
 * One module, on purpose: every built-in default lives here and nowhere
 * else, so the shipped voice is auditable in one place. Components never
 * hold literal wording for a key on this list.
 *
 * This is the host-contract seam, distinct from the `installCopy` registry
 * in `config/copy.ts` (the embedding seam): the host contract is the one
 * documented channel, and every host passes exactly one host object, so
 * its wording resolves through the host. A key is added here when a host
 * plausibly needs to reword it, not for coverage.
 *
 * Resolution is literal: `resolveCopy(key)` is called where a string is
 * needed, so the value is read off the live host at render time, not
 * snapshotted. Do not cache a key into a constant — that freezes it.
 */

/**
 * Every copy key. Complete union, so a typo is a compile error.
 */
export type CopyKey =
  | 'safety.footerText'
  | 'safety.linkLabel'
  | 'agent.name'
  | 'error.heading'
  | 'error.body'
  | 'nav.signOut'
  | 'nav.account'
  | 'nav.help'
  | 'project.emptyState';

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
  // The abuse-report surface: the footer line and the link inside it. The
  // presence of that surface is never overridable — only its wording.
  'safety.footerText': 'Report a bug',
  'safety.linkLabel': 'Report a bug',
  // The agent's display name (notification titles, etc.).
  'agent.name': 'Sprout',
  // The generic error heading and body.
  'error.heading': 'Something went wrong',
  'error.body': 'An unexpected error occurred.',
  // Navigation labels for the host's account/help exits.
  'nav.signOut': 'Sign out',
  'nav.account': 'Account',
  'nav.help': 'Help',
  // The empty-state line for a new project.
  'project.emptyState': 'Start a new project to get going',
});

/** All keys, in declaration order. */
export const COPY_KEYS: readonly CopyKey[] = Object.freeze(Object.keys(DEFAULT_COPY) as CopyKey[]);
