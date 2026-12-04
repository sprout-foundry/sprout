// Pure generator: TypeScript event types -> JSON Schema (draft 2020-12).
//
// Extracted from scripts/generate-events-schema.mjs so both the CLI and the
// drift tests share one implementation. No file I/O, no process.exit — callers
// (CLI, tests) own error handling and output paths.
//
// Input is the source text of packages/events/src/types.ts. Output is a
// deterministic schema object: object keys are sorted recursively at
// serialisation time (see serializeSchema), so a re-run over unchanged types
// is byte-identical.

import ts from 'typescript';

export const SOURCE_FILE = 'packages/events/src/types.ts';
export const SCRIPT_NAME = 'packages/events/scripts/generate-events-schema.mjs';
export const EVENT_UNION = 'WsEvent';

function isStringLiteral(node) {
  return (
    node.kind === ts.SyntaxKind.LiteralType &&
    node.literal != null &&
    node.literal.kind === ts.SyntaxKind.StringLiteral
  );
}

function mapLiteral(node) {
  const lit = node.literal;
  if (lit == null) return {};
  if (lit.kind === ts.SyntaxKind.StringLiteral) return { type: 'string' };
  if (lit.kind === ts.SyntaxKind.NumericLiteral) return { type: 'number' };
  if (lit.kind === ts.SyntaxKind.NullKeyword) return { type: 'null' };
  return {};
}

function mapUnion(mapType, members) {
  if (members.every(isStringLiteral)) return { type: 'string' };
  const mapped = members.map((m) => mapType(m));
  const primitive = mapped.filter((m) => typeof m.type === 'string');
  if (primitive.length === mapped.length && mapped.length > 1) {
    return { type: [...new Set(primitive.map((m) => m.type))] };
  }
  const seen = new Set();
  const anyOf = [];
  for (const m of mapped) {
    const key = JSON.stringify(m);
    if (seen.has(key)) continue;
    seen.add(key);
    anyOf.push(m);
  }
  return { anyOf };
}

function jsdocText(sf, node) {
  if (!node.jsDoc || node.jsDoc.length === 0) return undefined;
  let text = '';
  for (const d of node.jsDoc) {
    if (typeof d.comment === 'string') {
      text += d.comment;
    } else if (Array.isArray(d.comment)) {
      text += d.comment
        .filter((sp) => sp.kind === ts.SyntaxKind.MultiLineCommentTrivia)
        .map((sp) => sp.text)
        .join(' ');
    }
    text += ' ';
  }
  text = text.replace(/\s+/g, ' ').trim();
  return text.length ? text : undefined;
}

function mapObjectLiteral(sf, mapType, node) {
  const def = { type: 'object' };
  const props = {};
  const required = [];
  for (const m of node.members) {
    if (!ts.isPropertySignature(m)) continue;
    const name = m.name.getText(sf);
    props[name] = m.type ? mapType(m.type) : {};
    if (!m.questionToken) required.push(name);
  }
  if (Object.keys(props).length) def.properties = props;
  if (required.length) def.required = [...required].sort();
  return def;
}

function buildInterfaceDef(sf, mapType, iface, knownInterfaceNames) {
  const def = { type: 'object' };
  const desc = jsdocText(sf, iface);
  if (desc) def.description = desc;
  const props = {};
  const required = [];
  for (const m of iface.members) {
    if (!ts.isPropertySignature(m)) continue;
    const name = m.name.getText(sf);
    props[name] = m.type ? mapType(m.type) : {};
    if (!m.questionToken) required.push(name);
  }
  if (Object.keys(props).length) def.properties = props;
  if (required.length) def.required = [...required].sort();
  return def;
}

function buildEventTypes(sf, mapType, knownInterfaceNames) {
  const map = {};
  let found = false;
  for (const s of sf.statements) {
    if (!ts.isTypeAliasDeclaration(s) || s.name.text !== EVENT_UNION) continue;
    found = true;
    if (!ts.isUnionTypeNode(s.type)) throw new Error(`${EVENT_UNION} is not a union type`);
    for (const member of s.type.types) {
      if (!ts.isTypeLiteralNode(member)) continue;
      let typeStr;
      let dataSchema = null;
      for (const pm of member.members) {
        if (!ts.isPropertySignature(pm)) continue;
        const name = pm.name.getText(sf);
        if (name === 'type') {
          if (isStringLiteral(pm.type)) typeStr = pm.type.literal.text;
        } else if (name === 'data' && pm.type) {
          dataSchema = mapType(pm.type);
        }
      }
      if (typeStr === undefined) continue; // the `type: string` fallback member
      map[typeStr] = dataSchema ?? {};
    }
    break;
  }
  if (!found) throw new Error(`the ${EVENT_UNION} type alias was not found`);
  return map;
}

// Every type literal in the WsEvent discriminated union (fallback member with
// `type: string` excluded), in union order, deduplicated.
export function eventTypeLiterals(sourceText) {
  const sf = ts.createSourceFile(SOURCE_FILE, sourceText, ts.ScriptTarget.ES2020, true, ts.ScriptKind.TS);
  const literals = [];
  const seen = new Set();
  for (const s of sf.statements) {
    if (!ts.isTypeAliasDeclaration(s) || s.name.text !== EVENT_UNION) continue;
    if (!ts.isUnionTypeNode(s.type)) throw new Error(`${EVENT_UNION} is not a union type`);
    for (const member of s.type.types) {
      if (!ts.isTypeLiteralNode(member)) continue;
      for (const pm of member.members) {
        if (!ts.isPropertySignature(pm)) continue;
        if (pm.name.getText(sf) !== 'type') continue;
        if (pm.type && isStringLiteral(pm.type)) {
          const lit = pm.type.literal.text;
          if (!seen.has(lit)) {
            seen.add(lit);
            literals.push(lit);
          }
        }
      }
    }
    break;
  }
  if (literals.length === 0) throw new Error(`no event type literals found in the ${EVENT_UNION} union`);
  return literals;
}

export function buildSchema(sourceText, { outputPath } = {}) {
  const sf = ts.createSourceFile(SOURCE_FILE, sourceText, ts.ScriptTarget.ES2020, true, ts.ScriptKind.TS);

  const knownInterfaceNames = new Set();
  for (const s of sf.statements) {
    if (ts.isInterfaceDeclaration(s)) knownInterfaceNames.add(s.name.text);
  }
  if (knownInterfaceNames.size === 0) throw new Error('no interfaces found in ' + SOURCE_FILE);

  function mapTypeReference(node) {
    const name = node.typeName.getText(sf);
    if (name === 'Record') return { type: 'object', additionalProperties: true };
    if (name === 'string') return { type: 'string' };
    if (name === 'number') return { type: 'number' };
    if (name === 'boolean') return { type: 'boolean' };
    if (name === 'Array') return { type: 'array', items: {} };
    if (knownInterfaceNames.has(name)) return { $ref: `#/$defs/${name}` };
    return {};
  }

  function mapType(node) {
    switch (node.kind) {
      case ts.SyntaxKind.StringKeyword:
        return { type: 'string' };
      case ts.SyntaxKind.NumberKeyword:
        return { type: 'number' };
      case ts.SyntaxKind.BooleanKeyword:
        return { type: 'boolean' };
      case ts.SyntaxKind.NullKeyword:
        return { type: 'null' };
      case ts.SyntaxKind.UnknownKeyword:
      case ts.SyntaxKind.AnyKeyword:
      case ts.SyntaxKind.NeverKeyword:
      case ts.SyntaxKind.VoidKeyword:
        return {};
      case ts.SyntaxKind.LiteralType:
        return mapLiteral(node);
      case ts.SyntaxKind.ArrayType:
        return { type: 'array', items: mapType(node.elementType) };
      case ts.SyntaxKind.TupleType:
        return { type: 'array', items: {} };
      case ts.SyntaxKind.UnionType:
        return mapUnion(mapType, node.types);
      case ts.SyntaxKind.IntersectionType:
        return { allOf: node.types.map((t) => mapType(t)) };
      case ts.SyntaxKind.TypeReference:
        return mapTypeReference(node);
      case ts.SyntaxKind.TypeLiteral:
        return mapObjectLiteral(sf, mapType, node);
      default:
        return {};
    }
  }

  const defs = {};
  for (const s of sf.statements) {
    if (ts.isInterfaceDeclaration(s)) defs[s.name.text] = buildInterfaceDef(sf, mapType, s, knownInterfaceNames);
  }

  const eventTypes = buildEventTypes(sf, mapType, knownInterfaceNames);
  if (Object.keys(eventTypes).length === 0) throw new Error('no event types derived from ' + EVENT_UNION);

  const literals = eventTypeLiterals(sourceText);

  const schema = {
    $schema: 'https://json-schema.org/draft/2020-12/schema',
    $id:
      'https://github.com/sprout-foundry/sprout/blob/main/' +
      (outputPath ?? 'docs/api/events.schema.json'),
    title: 'Sprout WebSocket events',
    description:
      'The Sprout WebSocket event envelope (Go events.UIEvent / TS SproutEvent). ' +
      'The top-level schema is the envelope; each payload is a $def and the ' +
      'x-eventTypes extension maps an event-type string to its payload schema. ' +
      'The type property carries the known event types as an enum — the fallback ' +
      'member of the WsEvent union means hosts must tolerate additional type ' +
      'strings beyond the enum. Generated from ' + SOURCE_FILE + ' — do not edit ' +
      'by hand. Regenerate with: node ' + SCRIPT_NAME + '.',
    type: 'object',
    properties: {
      type: {
        type: 'string',
        enum: literals,
        description:
          'Event type. The enum lists every type literal in the WsEvent union; ' +
          'a host must tolerate types outside the enum (the union has a string fallback).',
      },
      data: {},
      id: { type: 'string' },
      timestamp: { type: 'string' },
    },
    'x-sprout-source': SOURCE_FILE,
    'x-sprout-generated-by': SCRIPT_NAME,
    'x-eventTypes': eventTypes,
    $defs: defs,
  };

  return { schema, eventTypes, defs, literals };
}

// Deterministic serialisation: sort object keys depth-first so the bytes do
// not depend on insertion order. Arrays are order-sensitive by design (the
// enum keeps union order).
function sortKeysDeep(value) {
  if (Array.isArray(value)) return value.map(sortKeysDeep);
  if (value !== null && typeof value === 'object') {
    const out = {};
    for (const k of Object.keys(value).sort()) out[k] = sortKeysDeep(value[k]);
    return out;
  }
  return value;
}

export function serializeSchema(schema) {
  return JSON.stringify(sortKeysDeep(schema), null, 2) + '\n';
}
