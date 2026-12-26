# Localization: copy, prompts, CLI strings

How user-facing wording in the sprout repository is written, and where it lives.

The pattern has two halves:

- **Embedded text** (agent prompts, skill text) is English and stays English.
  It instructs the model; user-facing copy does not live in it.
- **User-facing copy** — CLI output, error strings, display text — is
  US-spelling and flows through one of two seams, depending on where it renders.

## Default locale

**en-US.** Every shipped string is written and rendered in US English. There
is no runtime language switch, no `i18n` backend and no per-locale table.
The seams below exist so a wording change is a one-file edit, not a grep
through the tree.

## The embedded-text decision (SP localization)

Embedded prompts and skill text **stay English** — they are instructions to
the model, and the model reasons in English. User-facing wording never lives
in them. US spelling is enforced at write time, not at runtime: the spelling
sweep (the first part of this feature) normalizes the embedded text and the
copy text in one pass, and a vocabulary check guards that no UK spelling
re-enters. There is no runtime English→English filter.

Scope of the embedded text:

- `pkg/agent/prompts/` — system prompts, lite prompt, code-review/planning/
  rollup prompts, persona appends, subagent prompts (`subagent_prompts/`).
- `pkg/skills/library/<id>/SKILL.md` — the markdown body. The YAML
  frontmatter is left untouched (see keeps-list).

## The webui copy seam

`webui/src/config/copy.ts` is the primary shell-string seam.

- `CopyKey` — a complete union of ~900 keys (in `webui/src/config/copyDefaults.ts`),
  so a typo is a compile error.
- `DEFAULT_COPY` — frozen table; every key carries today's exact English
  text, so the default build renders byte-for-byte what it did before.
  Asserted key-by-key in `webui/src/config/copy.test.ts`.
- `COPY_KEYS` — the derived key list (do not edit by hand).
- `copy(key)` — resolves an installed override, else the default. Unknown
  keys fall back to the key itself, never to blank.
- `formatCopy(key, params)` — `copy(key)` with `{name}` placeholders
  substituted; unknown placeholders are left intact.
- `installCopy(next)` — merges an embedding's override set; unknown keys
  are ignored. Fires `COPY_INSTALLED_EVENT`.
- `copyOverride(key)` / `resetCopyForTests()` — narrow reads and test reset.

Resolution is a **function call** at render time (not a module-scope
constant), so an override installed after module load is still observed.
Components import `copy`/`formatCopy` from `../config/copy` (relative path)
and read text at render time. Inline string literals in components/views/
constants are migrated to `copy(key, ...)`; existing exported constants in
components stay as thin re-exports so tests do not need rewrites.

### Host-contract copy pack (separate seam)

`webui/src/copy/` (host-contract pack, SP-160b) is deliberately separate:
the host contract is one channel (`SproutHost.copy`), so every host passes
exactly one host object and its wording resolves through `resolveCopy`
(from `webui/src/copy/index.ts`), not through `installCopy`. It carries a
small union (`safety.linkLabel`, `agent.name`) with frozen defaults in
`webui/src/copy/defaults.ts`, asserted in `resolve.test.ts`. The abuse-report
surface's presence is never overridable.

**Both seams stay read-only here.** Do not edit either one's API or
defaults to "fix" a missing wording; add a key instead (see below).

### Adding a key

1. Wire the component to read through `copy()`/`formatCopy()`.
2. Add the key to the `CopyKey` union in `webui/src/config/copyDefaults.ts`.
3. Add the default text to the frozen `DEFAULT_COPY` table.
4. Add the literal expected value to `webui/src/config/copy.test.ts` — the
   test asserts the literal, not the table, so a drifting edit fails loudly.
5. Re-export the key's default via the existing component constant (do not
   rewrite tests).

Host-contract keys go through `resolveCopy` only and are added to
`webui/src/copy/defaults.ts` + `resolve.test.ts` instead.

## The CLI copy path

CLI strings in Go source — `cmd/` (Cobra `Use`/`Short`/`Long`, flag help),
`pkg/cliui/`, `pkg/console/`, `pkg/agent_commands/`, `pkg/ui/prompt.go`,
`desktop/` (launcher, error pages, backend copy) — are written in US
spelling and rendered directly as string literals. There is **no runtime
i18n seam** for the CLI today: strings live in source, spelled US. The
sweep enforces the spelling; no new code is added to the CLI for
localization.

## The keeps-list (do not change)

The sweep never touches:

- **Identifiers, status enums, JSON keys** — `agent_id`, `tool_error`,
  `pending_approval`, struct fields, tagged wire types.
- **Generated docs** — `docs/api/openapi.yaml`, `docs/api/endpoints.md`,
  `docs/api/events.schema.json`, `docs/CLOUD_BACKEND_CONTRACT.md`. These are
  regenerated via their generators (see below); edit the generator, not the
  output.
- **`docs/CLI_REFERENCE.md`** — see the note below. It is **hand-maintained**;
  there is no generator, so this page never tells anyone to regenerate it.
- **Skill frontmatter** — YAML frontmatter in `pkg/skills/library/<id>/SKILL.md`
  and skill ids. The body is swept, the frontmatter is not.
- **Comments** — prose comments are not user-facing copy.
- **Palette ids / color map keys** (e.g. palette ids, the `named*` map in
   `mockup/shortlist.go`) — identifiers, not display text.
- **`aria-labelledby`** — a DOM attribute, not display copy.
- **Third-party license text** (ISC/Apache license bodies).

## `docs/CLI_REFERENCE.md` — how it is maintained

**`docs/CLI_REFERENCE.md` is hand-maintained. There is no generator.**

Confirmed by:

1. Searching the Makefile, `scripts/`, `tools/` and CI for a producer of
   `docs/CLI_REFERENCE.md` — only `gen-cloud-endpoints.mjs` (regenerating
   `docs/CLOUD_BACKEND_CONTRACT.md` between `<!-- endpoints:generated -->`
   markers) and the API/events generators exist. No target, script, or
   workflow mentions CLI_REFERENCE.
2. Checking the doc for a "generated / do not edit by hand" marker — none
   exists. Generated docs in this tree do carry one (`docs/api/openapi.yaml`:
   "Generated file — do not edit by hand"; `docs/api/endpoints.md`: "Generated
   file — do not edit by hand. Regenerate with `go run ./cmd/api_inventory`";
   `docs/api/events.schema.json`: `x-sprout-generated-by` marker).
3. Checking git history — `docs/CLI_REFERENCE.md` is edited in ordinary
   feature commits, not in a regeneration commit.

The rule: hand-edits to `docs/CLI_REFERENCE.md` are expected (like any
hand-maintained doc), but the doc is not a generated artifact and is not
produced by the spelling sweep. If the CLI gains a command, update the CLI's
own help text (the Cobra `Use`/`Short`/`Long` strings) and hand-edit
`docs/CLI_REFERENCE.md` to match — never by a script.

## What is out of scope

- Runtime localization, i18n backends, locale negotiation, translation packs.
- Generated docs regeneration (done by their own generators — not this
  feature).
- Identifier / enum / JSON-key renames.
- Skill frontmatter changes.
- Comments (prose, not display copy).
- License bodies.
- Any change to the default table or the `config/copy.ts` API.
