// Guards the published WebSocket event schema (dist/ws-events.schema.json)
// against drift from the TypeScript contract in ./types.ts.
//
// The dist artifact is generated from the types by
// scripts/generate-events-schema.mjs at build time. This test re-derives the
// event-type literals from the union in ./types.ts (with an independent parser,
// not the generator's) and asserts they all appear in the schema's
// `properties.type.enum` — in both directions — so a new event type added to
// the union without regenerating the schema fails the test.

import { describe, it, expect } from 'vitest';
import Ajv2020 from 'ajv/dist/2020';
import ts from 'typescript';
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

interface SchemaDoc {
  $schema?: string;
  properties?: {
    type?: {
      enum?: unknown;
    };
  };
  'x-eventTypes'?: Record<string, unknown>;
  $defs?: Record<string, unknown>;
}

const testDir = dirname(fileURLToPath(import.meta.url));
const packageDir = resolve(testDir, '..');
const typesPath = resolve(testDir, 'types.ts');
const schemaPath = resolve(packageDir, 'dist', 'ws-events.schema.json');

function unionTypeLiterals(sourceText: string): string[] {
  const sf = ts.createSourceFile('types.ts', sourceText, ts.ScriptTarget.ES2020, true, ts.ScriptKind.TS);
  const literals: string[] = [];
  const seen = new Set<string>();
  for (const stmt of sf.statements) {
    if (!ts.isTypeAliasDeclaration(stmt) || stmt.name.text !== 'WsEvent') continue;
    if (!ts.isUnionTypeNode(stmt.type)) throw new Error('WsEvent is not a union type');
    for (const member of stmt.type.types) {
      if (!ts.isTypeLiteralNode(member)) continue;
      for (const pm of member.members) {
        if (!ts.isPropertySignature(pm)) continue;
        if (pm.name.getText(sf) !== 'type' || pm.type === undefined) continue;
        if (!ts.isLiteralTypeNode(pm.type)) continue; // the `type: string` fallback member
        const lit = pm.type.literal;
        if (lit === undefined || !ts.isStringLiteral(lit)) continue;
        if (!seen.has(lit.text)) {
          seen.add(lit.text);
          literals.push(lit.text);
        }
      }
    }
    break;
  }
  if (literals.length === 0) throw new Error('no event type literals found in the WsEvent union');
  return literals;
}

function readSchema(): { doc: SchemaDoc; raw: string } {
  let raw: string;
  try {
    raw = readFileSync(schemaPath, 'utf8');
  } catch {
    throw new Error(
      `published schema not found at ${schemaPath}. Run \`npm run build\` (or \`npm run generate:schema -- --out dist/ws-events.schema.json\`) in packages/events.`,
    );
  }
  const doc = JSON.parse(raw) as SchemaDoc;
  return { doc, raw };
}

describe('ws-events schema (dist/ws-events.schema.json)', () => {
  it('parses as valid JSON Schema (draft 2020-12)', () => {
    const { doc } = readSchema();
    expect(doc.$schema).toBe('https://json-schema.org/draft/2020-12/schema');
    const ajv = new Ajv2020({ strict: false, allErrors: true, validateSchema: true });
    expect(() => ajv.compile(doc)).not.toThrow();
  });

  it('carries every WsEvent union type literal in the type enum', () => {
    const unionLiterals = unionTypeLiterals(readFileSync(typesPath, 'utf8'));
    const { doc } = readSchema();
    const enumValues = doc.properties?.type?.enum;
    expect(Array.isArray(enumValues)).toBe(true);
    const enumSet = new Set(enumValues as string[]);
    for (const lit of unionLiterals) {
      expect(enumSet.has(lit), `union literal "${lit}" is missing from the schema enum`).toBe(true);
    }
  });

  it('has an enum identical to the union literals (no stale or missing types)', () => {
    const unionLiterals = unionTypeLiterals(readFileSync(typesPath, 'utf8'));
    const { doc } = readSchema();
    const enumValues = doc.properties?.type?.enum;
    expect(Array.isArray(enumValues)).toBe(true);
    const enumSet = new Set((enumValues as string[]) ?? []);
    const unionSet = new Set(unionLiterals);
    expect(
      [...unionSet].filter((lit) => !enumSet.has(lit)),
      `union literals missing from the schema enum`,
    ).toEqual([]);
    expect(
      [...enumSet].filter((lit) => !unionSet.has(lit)),
      `schema enum entries with no matching union literal (stale schema?)`,
    ).toEqual([]);
  });

  it('keeps x-eventTypes keys aligned with the union literals', () => {
    const unionLiterals = unionTypeLiterals(readFileSync(typesPath, 'utf8'));
    const { doc } = readSchema();
    const eventTypes = doc['x-eventTypes'] ?? {};
    const keySet = new Set(Object.keys(eventTypes));
    const unionSet = new Set(unionLiterals);
    expect([...unionSet].filter((lit) => !keySet.has(lit))).toEqual([]);
    expect([...keySet].filter((lit) => !unionSet.has(lit))).toEqual([]);
  });

  it('resolves every $ref in $defs against the schema', () => {
    const { doc } = readSchema();
    const defNames = new Set(Object.keys(doc.$defs ?? {}));
    const walk = (node: unknown) => {
      if (Array.isArray(node)) {
        for (const item of node) walk(item);
        return;
      }
      if (node === null || typeof node !== 'object') return;
      const obj = node as Record<string, unknown>;
      if (typeof obj.$ref === 'string') {
        const m = /^#\/\$defs\/(.+)$/.exec(obj.$ref);
        if (m) expect(defNames.has(m[1]), `unresolved $ref: ${obj.$ref}`).toBe(true);
      }
      for (const value of Object.values(obj)) walk(value);
    };
    walk(doc);
  });
});
