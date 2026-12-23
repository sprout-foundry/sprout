/**
 * HighlightStyle building from token color rules (VSCode / TextMate).
 *
 * Split out of `themeImport.ts` so the theme stack can lazy-load it: the
 * provider stack runs in every embedding, but CodeMirror only exists in the
 * editor graph. The build runs only when the active theme actually has
 * `tokenColors`, so hosts without a custom highlight style never load
 * `@codemirror/language` / `@lezer/highlight`.
 */

import { HighlightStyle } from '@codemirror/language';
import { tags, type Tag } from '@lezer/highlight';

const SCOPE_TO_TAG_ENTRIES: Array<[string, Tag[]]> = [
  // --- Comments ---
  ['comment', [tags.comment]],
  ['comment.block', [tags.comment]],
  ['comment.line', [tags.comment]],
  ['comment.doc', [tags.docComment, tags.comment]],

  // --- Strings ---
  ['string', [tags.string]],
  ['string.quoted', [tags.string]],
  ['string.quoted.double', [tags.string]],
  ['string.quoted.single', [tags.string]],
  ['string.template', [tags.string]],
  ['string.regexp', [tags.regexp]],
  ['string.escape', [tags.escape]],

  // --- Keywords ---
  ['keyword', [tags.keyword]],
  ['keyword.control', [tags.keyword]],
  ['keyword.operator', [tags.operatorKeyword]],

  // --- Types ---
  ['storage.type', [tags.typeName]],
  ['entity.name.type', [tags.definition(tags.className)]],
  ['entity.name.class', [tags.definition(tags.className)]],

  // --- Functions ---
  ['entity.name.function', [tags.function(tags.variableName)]],
  ['support.function', [tags.function(tags.variableName)]],
  ['meta.function-call', [tags.function(tags.variableName)]],

  // --- Variables ---
  ['variable', [tags.variableName]],
  ['variable.parameter', [tags.variableName]],

  // --- Constants ---
  ['constant.numeric', [tags.number]],
  ['constant.language', [tags.bool]],
  ['constant.character', [tags.string]],

  // --- Operators & punctuation ---
  ['operator', [tags.operator]],
  ['punctuation', [tags.punctuation]],
  ['punctuation.terminator', [tags.punctuation]],
  ['punctuation.separator', [tags.separator]],

  // --- Properties ---
  ['variable.other.property', [tags.propertyName]],
  ['entity.other.attribute-name', [tags.attributeName]],

  // --- Markup ---
  ['entity.name.tag', [tags.tagName]],
  ['markup.heading', [tags.heading]],
  ['markup.bold', [tags.strong]],
  ['markup.italic', [tags.emphasis]],
  ['markup.underline.link', [tags.url]],
  ['markup.raw', [tags.processingInstruction]],

  // --- Special ---
  ['invalid', [tags.invalid]],
  ['invalid.deprecated', [tags.invalid]],
];

const SCOPE_TO_TAG = new Map<string, readonly Tag[]>(SCOPE_TO_TAG_ENTRIES);

function matchScope(scope: string): readonly Tag[] | null {
  const exact = SCOPE_TO_TAG.get(scope);
  if (exact) return exact;
  const segments = scope.split('.');
  for (let i = 1; i < segments.length; i++) {
    const suffix = segments.slice(i).join('.');
    const match = SCOPE_TO_TAG.get(suffix);
    if (match) return match;
  }
  return null;
}

function resolveScope(scope: string): readonly Tag[] | null {
  for (const part of scope.split(',').map((s) => s.trim())) {
    const tag = matchScope(part);
    if (tag) return tag;
  }
  return null;
}

function parseFontStyle(fontStyle?: string): {
  fontStyle?: string;
  fontWeight?: string;
  textDecoration?: string;
} {
  if (!fontStyle) return {};
  const result: Record<string, string> = {};
  const lower = fontStyle.toLowerCase();
  if (lower.includes('italic')) result.fontStyle = 'italic';
  if (lower.includes('bold')) result.fontWeight = 'bold';
  if (lower.includes('underline')) result.textDecoration = 'underline';
  if (result.fontStyle && result.fontWeight) {
    result.fontStyle = 'bold italic';
    delete result.fontWeight;
  }
  return result;
}

export interface HighlightTokenRule {
  scope?: string;
  settings: {
    foreground?: string;
    fontStyle?: string;
  };
}

/** Builds a CodeMirror `HighlightStyle` from VSCode token color rules. */
export function buildHighlightStyle(tokenRules: HighlightTokenRule[]): HighlightStyle {
  const specs: Array<{
    tag: readonly Tag[];
    color?: string;
    fontStyle?: string;
    fontWeight?: string;
    textDecoration?: string;
  }> = [];

  for (const rule of tokenRules) {
    if (!rule.scope || !rule.settings.foreground) continue;
    const tag = resolveScope(rule.scope);
    if (!tag) continue;
    const { fontStyle, fontWeight, textDecoration } = parseFontStyle(rule.settings.fontStyle);
    specs.push({
      tag,
      color: rule.settings.foreground,
      ...(fontStyle ? { fontStyle } : {}),
      ...(fontWeight ? { fontWeight } : {}),
      ...(textDecoration ? { textDecoration } : {}),
    });
  }

  return HighlightStyle.define(specs);
}
