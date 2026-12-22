/**
 * Prettier support, split by weight.
 *
 * `formatter.ts` statically imports the `prettier/standalone` bundle plus
 * eight parser plugins (~2.4 MB raw), which used to land in the shared
 * `SproutProviders` chunk for every embed. The extension→parser table and
 * the file-size guard live here so lightweight consumers can ask "is this
 * file formattable?" without paying for Prettier; the formatting itself
 * goes through the dynamic import in `formatter.ts`.
 */
export const EXTENSION_TO_PARSER: Partial<Record<string, string>> = {
  // JS/TS
  '.js': 'babel',
  '.jsx': 'babel',
  '.mjs': 'babel',
  '.cjs': 'babel',
  '.ts': 'typescript',
  '.tsx': 'typescript',
  // CSS
  '.css': 'css',
  '.scss': 'scss',
  '.less': 'less',
  // HTML
  '.html': 'html',
  '.htm': 'html',
  '.vue': 'vue',
  // Data
  '.json': 'json',
  '.json5': 'json5',
  '.jsonc': 'jsonc',
  // Markup
  '.md': 'markdown',
  '.markdown': 'markdown',
  '.mdx': 'mdx',
  // YAML
  '.yaml': 'yaml',
  '.yml': 'yaml',
  // GraphQL
  '.graphql': 'graphql',
  '.gql': 'graphql',
};

/** Maximum file size to attempt formatting (1 MB). */
export const MAX_FORMAT_SIZE = 1024 * 1024;

export function getExtension(filePath: string): string {
  const lastDot = filePath.lastIndexOf('.');
  if (lastDot === -1 || lastDot === filePath.length - 1) return '';
  return filePath.slice(lastDot).toLowerCase();
}

/** Check if a file can be formatted by Prettier based on its extension. */
export function isFormattable(filePath: string): boolean {
  return getExtension(filePath) in EXTENSION_TO_PARSER;
}
