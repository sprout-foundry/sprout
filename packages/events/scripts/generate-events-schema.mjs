#!/usr/bin/env node
// Generates the WebSocket event schema (JSON Schema, draft 2020-12) from the
// @sprout/events TypeScript types in packages/events/src/types.ts.
//
// The TypeScript event types are the canonical source for the WebSocket event
// payloads shared between the Go backend (pkg/events) and the web UI. This
// script walks them with the `typescript` compiler API and emits a
// machine-readable schema so the two sides cannot silently drift: each exported
// interface becomes a $def, the `WsEvent` discriminated union drives an
// `x-eventTypes` map that ties each event-type string to its payload $def, and
// the root `type` property carries the union's literals as an enum.
//
// Regenerate with (from the repo root):
//
//   node packages/events/scripts/generate-events-schema.mjs
//
// which writes docs/api/events.schema.json (the contract the Go test
// pkg/events/events_schema_test.go validates representative payloads against).
// The package build additionally writes dist/ws-events.schema.json via
// `--out`, which is what consumers of @sprout/events import. Both outputs are
// deterministic — object keys are sorted recursively and no timestamps are
// written — so a re-run over unchanged types is byte-identical.
//
// It shells out to no compiler and adds no dependencies beyond the `typescript`
// package that the @sprout/events package already depends on.

import { readFileSync, writeFileSync, mkdirSync, existsSync } from 'node:fs';
import { dirname, resolve, relative } from 'node:path';
import { fileURLToPath } from 'node:url';
import { buildSchema, serializeSchema, EVENT_UNION } from './lib/build-schema.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const repoRoot = resolve(here, '..', '..', '..');
const packagesDir = resolve(repoRoot, 'packages', 'events');
const typesPath = resolve(packagesDir, 'src', 'types.ts');
const goTypesPath = resolve(repoRoot, 'pkg', 'events', 'events_types.go');

function fail(msg) {
  process.stderr.write(`generate-events-schema: ${msg}\n`);
  process.exit(1);
}

// Args: --out <repo-relative output path> (default docs/api/events.schema.json)
const outArgIdx = process.argv.indexOf('--out');
const outRepoPath =
  outArgIdx !== -1 && process.argv[outArgIdx + 1]
    ? process.argv[outArgIdx + 1]
    : 'docs/api/events.schema.json';
const outPath = resolve(repoRoot, outRepoPath);
if (!resolve(outPath).startsWith(repoRoot)) fail(`--out path must stay inside the repo: ${outRepoPath}`);

for (const p of [typesPath, goTypesPath]) {
  if (!existsSync(p)) fail(`required input not found: ${p}`);
}

const source = readFileSync(typesPath, 'utf8');
let built;
try {
  built = buildSchema(source, { outputPath: outRepoPath });
} catch (err) {
  fail(String(err && err.message ? err.message : err));
}
const { schema, eventTypes, literals } = built;

// Cross-check a handful of well-known event-type strings against the Go
// constants in pkg/events/events_types.go. If the Go side renames one, the
// generator refuses to emit a schema the Go test would silently pass.
const goSource = readFileSync(goTypesPath, 'utf8');
const goEventStrings = new Set();
for (const m of goSource.matchAll(/=\s*"([^"]+)"/g)) goEventStrings.add(m[1]);

const sentinelEventTypes = [
  'query_started',
  'query_progress',
  'query_completed',
  'stream_chunk',
  'error',
  'tool_start',
  'tool_end',
  'subagent_activity',
  'delegated_task_outcome',
  'metrics_update',
  'file_content_changed',
  'project_folder_patch',
  'session_changed',
  'rate_limited',
  'compact_started',
  'compact_completed',
  'context_management_diagnostic',
  'language_guard_replacement',
  'progress_milestone',
  'progress_question',
  'progress_verification',
  'progress_complete',
  'security_approval_request',
  'security_prompt_request',
  'ask_user_request',
  'input_required',
  'edit_approval_request',
  'shell_approval_request',
  'password_request',
];

const drift = [];
for (const et of sentinelEventTypes) {
  if (!(et in eventTypes)) drift.push(`event type "${et}" derived from ${EVENT_UNION} but the Go schema payload could not be located`);
  if (!goEventStrings.has(et)) drift.push(`event type "${et}" not found as a Go constant in events_types.go`);
}
if (drift.length) fail('event-type drift detected:\n  ' + drift.join('\n  '));

// The enum must mirror the derived union literals exactly.
if (JSON.stringify(schema.properties.type.enum) !== JSON.stringify(literals)) {
  fail('enum disagrees with derived union literals (generator bug)');
}

const output = serializeSchema(schema);
mkdirSync(dirname(outPath), { recursive: true });
writeFileSync(outPath, output, 'utf8');

const defCount = Object.keys(schema.$defs).length;
const typeCount = Object.keys(eventTypes).length;
process.stdout.write(
  `generate-events-schema: wrote ${relative(repoRoot, outPath)} (` +
    `${defCount} $defs, ${typeCount} event types, ${output.length} bytes)\n`,
);
