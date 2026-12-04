# @sprout/events

Shared events transport types and React context for Sprout. The types in
`src/types.ts` are the canonical source for the WebSocket event payloads
shared between the Go backend (`pkg/events`) and the web UI.

## WebSocket event schema (the host contract)

`dist/ws-events.schema.json` is the machine-readable contract a host
implements against. It is generated at build time from the TypeScript types —
do not edit it by hand.

A consumer can import the schema through the package export:

```ts
import schema from '@sprout/events/ws-events.schema.json' with { type: 'json' };
```

or read the file from `node_modules/@sprout/events/dist/ws-events.schema.json`.

What it contains:

- The envelope (`type`, `data`, `id`, `timestamp`) as the root schema.
  `properties.type.enum` lists every `type` literal in the `WsEvent` union —
  that enumeration is the set of event types a host can expect. The union has
  a `type: string` fallback member, so hosts must tolerate additional type
  strings beyond the enum.
- `$defs` — one `object` schema per exported `*Data` interface in
  `src/types.ts`.
- `x-eventTypes` — an extension map tying each event-type string to the
  payload schema that governs it (`$defs` reference or inline object).
- `x-sprout-source` / `x-sprout-generated-by` — provenance.

### Regenerating

```sh
npm run build                                        # rebuilds dist, incl. the schema
# or, from the repo root, regenerate only the committed docs copy:
node packages/events/scripts/generate-events-schema.mjs
```

The committed `docs/api/events.schema.json` is the same generator run with a
different `--out`. The Go test `pkg/events/events_schema_test.go` validates
representative Go payloads against that file.

The `src/schema.test.ts` vitest suite fails when the on-disk schema drifts
from the types — a new `type` literal added to the `WsEvent` union without
regenerating the schema makes the tests red.

## Development

```sh
npm test           # vitest (schema contract tests)
npm run type-check # tsc --noEmit
```

`npm run build` runs `tsc -p tsconfig.build.json` (tests excluded) and then
writes `dist/ws-events.schema.json`. Consumers of this package resolve
`@sprout/events` exports from `dist/`.
