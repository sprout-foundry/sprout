# SP-176 — Agent-Side ACP v1.0 (sprout speaks ACP as an agent)

> **Status (2026-12-06):** ✅ Implemented. `sprout agent --acp` ships JSON-RPC over stdio: initialize, session/new, session/prompt, session/cancel, session/list, session/close, session/load and session/update notifications (agent_message_chunk, agent_thought_chunk, tool_call, tool_call_update). ACP sessions are persisted to `<config>/acp/sessions/<id>.json` (id, cwd, created/updated times, redacted transcript), so a fresh connection can resume them with `session/load`; loading in a different cwd fails loudly. Permission requests are mapped onto the existing approval manager (`session/request_permission`, standard baseline method) and prompt image blocks are decoded and forwarded; not yet: elicitation and MCP server-side exposure. Registry distribution is in progress:
`--login` (terminal login flow) plus ACP terminal-auth advertisement landed with the auth work (clients are
sent a `terminal` auth method when they advertise terminal-auth support; an auth failure answers with
`-32000`); the registry submission is prepared (`registry/sprout/`) and awaits the next release and the
user's confirmation before anything is pushed to the upstream registry.
> Related: SP-164 (MCP config resolution), SP-170 (MCP tool authorization),
> SP-168 (subagent approval surface).

## Problem

Sprout is a coding agent that speaks exactly one agent-facing protocol: MCP,
as a client (`pkg/mcp/`). It exposes the same agent over its own WebSocket/HTTP
daemon API (`pkg/webui/`) for its WebUI. Any editor that supports the
**Agent Client Protocol** (Zed, JetBrains, and 25+ agents) — the "LSP for
coding agents" — cannot drive `sprout` as an agent. That is the one seam
that would make Sprout usable from any ACP host without a custom integration.

## Goal

`sprout agent --acp` runs the agent as an **ACP v1.0 agent** over stdio
(JSON-RPC 2.0, newline-delimited), so any ACP-capable editor or client can
drive it: create sessions, send prompts, cancel, list, close, and observe the
turn stream (text, tool calls, diffs, permissions, plan updates).

**In scope:**
- `pkg/acp/` package — JSON-RPC framing, stdio transport, protocol types,
  session manager, session/update publisher.
- `sprout agent --acp` CLI wiring through the existing agent lifecycle.
- ACP v1.0 methods: `initialize`, `session/new`, `session/prompt`,
  `session/cancel`, `session/list`, `session/close`, `session/update`
  notifications (message, agent_thought, tool_call, plan, diff, status).
- Permissions: map ACP permission requests onto the existing
  `pkg/security/permissions.go` approval manager.
  Elicitation (`elicitation/create`) if the session manager can answer.
- Session-level isolation keyed on cwd (like the REPL), busy-state guard,
  `session/cancel` via the existing interrupt path.

**Out of scope:**
- ACP v2 (preview/draft only), transports beyond stdio, ACP-side MCP
  server-side exposure, A2A, AG-UI, ANP, AP2. A2A is deferred — it becomes
  relevant only if Sprout should be a delegated-to agent (runner mode), not
  as an editor-facing agent. MCP stays client-only; the MCP version bump
  (stdio `2024-11-05` → `2025-11-25`) is a separate, small change.
- Exposing the daemon's HTTP/WebSocket surface as ACP (only stdio).

## Design

### 176a. `pkg/acp/` — transport + protocol

New package `pkg/acp` mirroring `pkg/mcp`'s shape (thin wrapper around a
JSON-RPC peer), roughly:

- `rpc.go` — framing (`Content-Length` headers or newline-delimited),
  request/response correlation, inbound/outbound without blocking the agent
  loop. **Newline-delimited JSON** over stdio (ACP v1 default; NDJSON matches
  MCP's existing style).
- `types.go` — ACP v1 method payloads: `initialize`, `session/new`,
  `session/prompt`, `session/cancel`, `session/list`, `session/close`,
  `session/update`, `elicitation/create` (optional phase 2).
- `session.go` — `Session` lifecycle: new/list/close; a `Sessions` manager
  keyed on id; busy-state tracking (one prompt per session); busy/cancel
  handling reusing `pkg/agent`'s interrupt seam.
- `updates.go` — the `session/update` publisher. Subscribes to the agent's
  existing event stream (`Autosave`/tool-call/diff events, `cliui`
  subscribers — see `cliui.StartTerminalToolSubscriber`) and re-emits as ACP
  `session/update` notifications.
- `main.go`-adjacent (`pkg/acp/agent_mode.go`) — `ACPAgent`: bridges an
  `*agent.Agent` (one per session) to the session manager.

### 176b. CLI wiring

`sprout agent --acp` in `cmd/agent_command.go`: new flag `--acp`. When set,
bypass the REPL/TUI path entirely (no transcript, no spinner) and run the
ACP agent instead. All logging to stderr, never stdout (stdout is the
protocol channel).

### 176c. Notifications

The turn loop already publishes tool-call and text events. The ACP publisher
converts them:

- assistant text → `session/update` `agent_message` (streaming chunks)
- assistant reasoning → `agent_thought`
- tool call begin/end → `tool_call` (with `status`, `toolCallId`, args/result)
- file diffs → `diff`
- plan → `plan` (from the planner state, if present)
- elicitation → `elicitation` / permission request response (or a
  best-effort `-32601`/error if not supported)

Tool-level permission requests map onto the existing approval manager so
the same gating behavior holds in ACP mode (no silent auto-approve).

## Acceptance criteria

1. `sprout agent --acp` starts and answers `initialize` with protocol
   version 1, capabilities (session new/close/list, elicitation off by
   default), and stdio-safe behavior (no stdout writes outside JSON-RPC).
2. `session/new` creates an isolated session (cwd, MCP servers from the
   workspace); `session/list` enumerates live sessions; `session/close`
   cancels work and frees resources; both are idempotent.
3. `session/prompt` drives a real turn through the existing agent loop;
   `session/update` notifications stream text, tool calls and diffs;
   `session/cancel` aborts a running turn; final result is reported with the
   correct stop reason (`completed` / `cancelled` / `failed`).
4. No tool runs silently past the security gate — the existing
   `pkg/agent` approval/risk gate runs in ACP mode unchanged (tools run
   under the configured risk profile); ACP `elicitation/create` permission
   mapping is deferred to a later phase (capability not advertised).
5. Unit tests for the transport, session manager, publisher and event mapping;
   `make test-smoke` and `make build-all` pass.
6. Deferred: the CLI does not currently refuse to start on a malformed
   terminal environment — by construction, ACP mode writes protocol output
   only to stdout and diagnostics to stderr, so a misconfigured launch is
   not expected to corrupt the terminal.

## Build phases

- **Phase 1:** `pkg/acp/` transport + types + `initialize` / `session/new` /
  `session/list` / `session/close` + tests.
- **Phase 2:** `session/prompt` driving `Agent.ProcessQuery`, streaming
  `session/update` notifications, `session/cancel`, stop reasons.
- **Phase 3:** `sprout agent --acp` wiring + docs.
- **Phase 4 (optional):** `elicitation/create` permission flow.
