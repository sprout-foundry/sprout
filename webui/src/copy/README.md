# Host-contract copy pack

A host embedding Sprout under its own brand can override the user-visible
wording Sprout renders — without forking. The pack is a single field on the
host contract (`SproutHost.copy`, SP-160b): a partial map of copy key →
wording.

## What it covers

`CopyKey` is a complete union (so a typo is a compile error) with nine keys:

- `safety.footerText` / `safety.linkLabel` — the abuse-report surface: the
  footer line and the link inside it.
- `agent.name` — the agent's display name (notification titles).
- `error.heading` / `error.body` — the generic error heading and body.
- `nav.signOut` / `nav.account` / `nav.help` — the navigation labels for the
  host's sign-out / account / help exits.
- `project.emptyState` — the empty-state line for a new project.

The defaults live in `src/copy/defaults.ts` — one module — and every default
is asserted in `resolve.test.ts`, so a drifting edit fails loudly.

## What it does not cover

- The host's own chrome (header nodes, nav items, title bar) and every
  string a host legitimately owns belongs in `host.chrome` / `host.navigation`
  or the host's own UI — not here.
- The strings the `installCopy` registry (`config/copy.ts`) owns (welcome
  text, nav labels, etc.). That seam is for embeddings that pass an installed
  override set; this pack is the host contract's own channel. Both exist and
  are deliberately separate: the host contract is one channel, and every host
  passes exactly one host object.
- Safety-adjacent semantics. The abuse-report surface's presence is **never**
  overridable — a host cannot hide it or reword it into a non-report,
  off-topic or deceptive message. It can only change the footer's wording and
  the link's label; the surface is always rendered.

## Resolution

Components call `resolveCopy(key)` (from `src/copy/resolve.ts`) at render
time. The host's override wins; otherwise the built-in default is used.
Blank (empty or whitespace) overrides fall back to the default — an empty
string never wins. The shipped default is what a host sees when it declares
no pack, byte-for-byte.

Resolution is a function call, not a module-scope constant: the value is
read off the live host at render time, so a host that sets its pack late is
still observed.
