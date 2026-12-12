/**
 * Copy keys.
 *
 * Primary shell strings (product name, mode-switcher and navigation labels,
 * empty-state headlines, primary action buttons) resolve through here instead
 * of being literals in the components. Each key carries today's exact English
 * text as its default, so the default build renders byte-for-byte what it did
 * before — only an embedding that installs overrides sees different wording.
 *
 * Only the *primary chrome* strings live here; incidental labels stay in their
 * components. A key is added when an embedding plausibly needs to reword it,
 * not for coverage.
 *
 * Resolution is a function call (`copy('nav.files')`) rather than an exported
 * constant on purpose: the value is read at render time, so an install that
 * lands after this module loads (the same asynchronous window the API adapter
 * lives in) is still observed by mount/use-time readers. Don't snapshot a key
 * into a module-scope constant — that freezes it.
 */
import { DEFAULT_COPY, type CopyKey } from './copyDefaults';

export type { CopyKey } from './copyDefaults';
export { COPY_KEYS, DEFAULT_COPY } from './copyDefaults';

/** Replacements an embedding may install. Partial: install only what you reword. */
export type CopyOverrides = Partial<Record<CopyKey, string>>;

/** Fired after installCopy() merges a new override set. */
export const COPY_INSTALLED_EVENT = 'sprout:copy-installed';

let overrides: CopyOverrides = {};

/**
 * Resolve a copy key: the installed override when one exists, otherwise the
 * default text. A key the build does not know (an extension calling with a
 * mistyped or forward-looking key) falls back to the key itself rather than
 * throwing — a missing word must not blank the chrome or take a render down.
 */
export function copy(key: CopyKey): string {
  const override = overrides[key];
  if (typeof override === 'string') return override;
  const fallback = (DEFAULT_COPY as Record<string, string | undefined>)[key as string];
  return typeof fallback === 'string' ? fallback : String(key);
}

/**
 * Resolve a copy key with `{name}` placeholders substituted. Unknown
 * placeholders are left intact so a missing parameter shows through instead of
 * silently dropping text.
 */
export function formatCopy(key: CopyKey, params: Record<string, string | number>): string {
  return copy(key).replace(/\{(\w+)\}/g, (match, name: string) =>
    Object.prototype.hasOwnProperty.call(params, name) ? String(params[name]) : match,
  );
}

/**
 * Install an embedding's wording. Merge semantics: keys not supplied keep their
 * current value (default, or a previous override), and unknown keys are ignored
 * so a stray entry cannot pollute the registry. An empty-string value is a
 * legitimate override (hiding a string).
 */
export function installCopy(next: CopyOverrides): void {
  const known: CopyOverrides = {};
  for (const key of Object.keys(next)) {
    if (key in DEFAULT_COPY) known[key as CopyKey] = next[key as CopyKey];
  }
  overrides = { ...overrides, ...known };
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new Event(COPY_INSTALLED_EVENT));
  }
}

/**
 * The installed override for a key, or undefined when none is installed. This
 * is the narrow read for callers that need to distinguish "an embedding chose
 * this wording" from "this is the shipped default" — e.g. the product name,
 * where an installed `app.name` must win over Sprout's default but the
 * lowercase default itself must not.
 */
export function copyOverride(key: CopyKey): string | undefined {
  const override = overrides[key];
  return typeof override === 'string' ? override : undefined;
}

/** Test-only: drop every override and return to the shipped defaults. */
export function resetCopyForTests(): void {
  overrides = {};
}
