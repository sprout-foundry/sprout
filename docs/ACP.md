# ACP (Agent Client Protocol)

Sprout can run as an **ACP agent**: a JSON-RPC 2.0 server that an editor or
other ACP client launches as a child process and drives over stdio. The
protocol is defined by [agentclientprotocol.com](https://agentclientprotocol.com);
this document describes the subset sprout implements (ACP v1.0).

## Running

```bash
sprout agent --acp
```

The process speaks ACP on stdin/stdout until the client closes stdin (EOF) or
sends a signal. Nothing else is started: no REPL, no Web UI, no daemon, no
in-process agent at launch. Sessions and their agents are created lazily on the
first `session/prompt`.

`--acp` cannot be combined with `--daemon` or `--automate-session-file`; both
are rejected with a usage error. An intent argument (`sprout agent --acp "do x"`)
is ignored with a note on stderr — the client sends prompts over the protocol.
`--provider` and `--model` are honoured the same way as interactive sessions:
the agent is constructed with that `provider:model` spec, so ACP sessions use
the provider/model from the CLI flags when given (and the project's configured
provider otherwise). `--mock-llm` is still honoured: it makes ACP
sessions use the deterministic offline mock provider (no network, no keys),
which is the supported way to smoke-test the protocol and the `--acp` wiring:
`sprout agent --acp --mock-llm`.

### Terminal login flow (`--login`)

`sprout --login` (also accepted as `sprout agent --login`) runs sprout's
interactive provider selection and API-key setup and exits 0 on success —
the replay the ACP terminal-authentication flow launches when the user selects
the `terminal` auth method the agent advertises. It is a login-only flow: it
never starts the ACP server, the REPL or the WebUI. On success it prints
`Logged in to <provider>` and exits 0; any failure (including stdin that is
not a TTY) exits non-zero. Two users run it differently:

- An interactive terminal: `sprout --login` just runs the usual provider flow.
- An ACP client with a terminal capability: it re-invokes the configured
  launch command with `--login` appended, waits for exit, and on success
  reconnects and reinitializes.

### stdout / stderr contract

- **stdout carries protocol messages only**: one JSON-RPC 2.0 message per line,
  nothing else, ever. A stray log line would corrupt the stream for the client.
- **stderr carries all diagnostics** and is never interleaved with stdout.
  The server's own diagnostics are prefixed `acp: `; the CLI may also emit
  pre-server lines it prints during process init (a memory-limit notice, a
  credential-backend note) — those are unprefixed but non-protocol either way.
  Safe to log, safe to ignore.
- This is enforced, not aspirational: the per-session agent is created with a
  no-op terminal writer and the terminal-subscriber flag set, so every
  stdout-bound code path (raw writes, tool logs, the print-line fallback, the
  streaming callback) routes to a sink that writes nowhere.

## Methods

| Method | Kind | Notes |
|--------|------|-------|
| `initialize` | request | Must come first. Answers `protocolVersion: 1` and the capabilities actually implemented, including `session/request_permission` as a standard baseline method. |
| `session/new` | request | `cwd` (absolute) required; `mcpServers` (stdio) dialled for the session and echoed per server. Returns `{sessionId, mcpServers}`. |
| `session/list` | request | Live and persisted sessions. Optional `sessionId` / `cwd` filters; full list otherwise. Never paginates (a `cursor` is rejected). |
| `session/load` | request | Resume a persisted session in this connection. Returns the same `sessionId`. Its `mcpServers` are not dialled. |
| `session/close` | request | Idempotent. Interrupts a turn in flight, drops the session's agent, and removes the persisted record (also for a session not live on the connection). |
| `session/prompt` | request | Runs one user turn; answered once, with a `stopReason`. |
| `session/request_permission` | request (agent → client) | Asks the client to approve a tool that requires approval. Answered by the client with one of the option ids (or cancelled). |
| `session/update` | notification (agent → client) | Progress during a turn, and the replay of a loaded session's transcript. |
| `session/cancel` | notification (client → agent) | Interrupts the session's turn; never answered. |

### `initialize`

`agentCapabilities` reports the capabilities actually implemented: session new/close/list,
text and image prompt blocks, no load, no MCP. The permission flow is the
standard `session/request_permission` baseline method (see
[Permission flow](#permission-flow)): the agent sends it whenever the risk
gate asks the client to approve a tool, and clients that support it are
asked — there is no extension wrapper.

`authMethods` advertises the terminal login method, but only to clients that
advertised terminal-auth support during initialize — either the RFD shape
(`clientCapabilities.auth.terminal: true`) or the ACP registry validator's
shape (`clientCapabilities._meta: {"terminal-auth": true}`). A client that
advertises neither sees an empty `authMethods`. Advertising the terminal path
to a client that cannot run it would be a dead end: an empty registry entry is
safe, a terminal flow the client cannot launch is not. The method looks like:

```json
{
  "id": "terminal-login",
  "name": "Log in from the terminal",
  "description": "Open sprout's interactive login flow (provider selection and API-key setup)",
  "type": "terminal",
  "args": ["--login"]
}
```

The client re-invokes its own configured launch command with `args` appended
(never a command the agent specifies), presents the terminal and waits for
the process to exit. Exit 0 is success; anything else is a failure the user
should retry. Terminal methods are never passed to `authenticate`.

### `session/prompt`

```json
{"jsonrpc":"2.0","id":3,"method":"session/prompt",
 "params":{"sessionId":"sess_…","prompt":[{"type":"text","text":"why is CI red?"}]}}
```

- At least one block is required. `text` blocks are joined with newlines into
  one query; `image` blocks are decoded, written into the session's
  pasted-images directory and passed to the agent as `[image: …]` placeholders,
  which the agent's image pipeline attaches to the turn (vision models pick them
  up as multimodal content). Other block types (`audio`, `resource`,
  `resource_link`, …) are logged and ignored rather than rejected. This is
  deliberate: `audio`, embedded-context and file-system reads stay out of the
  protocol, and `promptCapabilities.audio/embeddedContext` are `false` while
  `promptCapabilities.image` is `true`.
- Exactly one turn may run per session. A second `session/prompt` for a busy
  session is answered immediately with `-32603` ("session already busy").
- The response is always one of:

```json
{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}
```

| `stopReason` | Meaning |
|--------------|---------|
| `end_turn` | The turn finished normally. |
| `max_tokens` | The turn stopped on the fleet token budget (`fleet_budget_exceeded`). |
| `max_turn_requests` | The turn stopped on a max-iteration cap. ACP sessions set none, so `sprout agent --acp` does not report it today. |
| `cancelled` | `session/cancel` (or `session/close`, or shutdown) interrupted it. |
| `refusal` | The client refused a permission request and the tool never ran. The turn ends with this reason, not an error. |

A failed turn is answered with a JSON-RPC error, not a `stopReason`. An
authentication failure is different: when the turn cannot produce a usable
provider (missing key, no provider configured — the run is distinguished by
its non-interactive fast-fail), the agent answers with `-32000`
("authentication required") and points at the login flow:

```json
{"jsonrpc":"2.0","id":3,"error":{"code":-32000,"message":"Authentication required: no provider is configured. Run the login flow (e.g. `sprout --login`) and retry."}}
```

A client that sees this should run the advertised terminal login flow and
retry the prompt — not surface a generic turn error. Other turn failures
stay `-32603` ("Internal error"), and the error message carries the
underlying failure — for example a missing provider API key — so a client
can display the reason; the same text goes to sprout's stderr with the
`acp: ` prefix.

### `session/update` mapping

Agent events are translated into ACP updates while a turn runs:

| Sprout event | ACP `sessionUpdate` |
|--------------|---------------------|
| `stream_chunk` (`content_type: reasoning`) | `agent_thought_chunk` — `content: {type:"thought", text}` |
| `stream_chunk` (any other content type) | `agent_message_chunk` — `content: {type:"text", text}` |
| `tool_start` | `tool_call` — `toolCallId`, `title` (display name, else tool name), `kind` (the ACP ToolKind enum: `read`/`edit`/`delete`/`move`/`search`/`execute`/`think`/`fetch`, or `other` for tools outside the mapping), `status:"in_progress"`, `rawInput` (the arguments as a JSON object when they parse as one, else the raw string) |
| `tool_end` | `tool_call_update` — `toolCallId`, `status` (`completed`/`failed`), `rawOutput` (result, else the error text) |
| `file_changed` | `diff` — `path`, `action` (`write`/`edit`/`created`/…), `size` (byte length), `ts` (RFC3339). The event deliberately strips content, so the update is path-level, not a patch. |
| `todo_update` | `plan` — `entries` (full replacement, each `{content, status, priority}`; statuses `pending`/`in_progress`/`completed`/`cancelled`, priorities `high`/`medium`/`low`). Statuses pass through verbatim, unvalidated (see the note below). |
| `query_started` | `status` — `state:"running"`, `display` (the user-facing line when present, else the raw query), `provider`, `model` |
| `query_completed` | `status` — `state:"completed"`, plus `status` (the termination reason: `max_iterations`, `fleet_budget_exceeded`, …), `tokensUsed`, `cost`, `durationMs` |

Note on the `plan` entries: the mapping does not validate statuses — it
forwards whatever the writer put in the todo (the writer's own vocabulary is
`pending`/`in_progress`/`completed`/`cancelled`, see `IsValidStatus` in
`pkg/agent_tools/common.go`). A plan entry may therefore carry `cancelled`,
which ACP v1 stable's plan enum does not define; clients must tolerate
unknown status strings.

`diff`, `plan` and `status` are **extensions**: ACP v1 stable has no
top-level `diff` or `status` variant and a leaner `plan` (`entries` with
`content`/`priority`/`status` as documented above). Clients that do not know
the discriminators must ignore those notifications; the plan mapping uses the
stable `plan` shape.

Everything else the agent emits (`agent_message`, `metrics_update`, approval
prompts, …) is **not** forwarded. Updates are queued through a bounded
publisher; if a client stops draining stdout, updates are dropped (logged)
rather than blocking the turn.

## Permission flow

A tool that requires approval is never run silently in ACP mode. The agent's
risk gate — the same approval manager the REPL and WebUI drive — runs first;
when it publishes a tool approval request, the agent sends the client a
`session/request_permission` request and the turn blocks until the client
answers. The client supplies the decision; the agent supplies the request.

That flow is the **standard** `session/request_permission` baseline method —
there is no capability wrapper or extension key, and no need to gate it
behind a `_meta` advertisement.

### Shape

```json
{"jsonrpc":"2.0","id":7,"method":"session/request_permission",
 "params":{"sessionId":"sess_…",
           "toolCall":{"toolCallId":"call_1","title":"List directory","kind":"execute","status":"pending","rawInput":{"command":"ls"},"_meta":{"risk_level":"medium","reasoning":"…"}},
           "options":[{"optionId":"allow_once","name":"Allow once","kind":"allow_once"},
                      {"optionId":"allow_always","name":"Always allow this tool","kind":"allow_always"},
                      {"optionId":"reject_once","name":"Reject once","kind":"reject_once"},
                      {"optionId":"reject_always","name":"Always reject this tool","kind":"reject_always"}]}}
```

- `toolCall` identifies the call the request is about, using the same
  `tool_call` shape the client receives as `tool_start`. It carries the
  toolCallId when the turn saw the matching `tool_start`; when it did not (a
  request that arrives before the call is announced), the request carries the
  tool identity in `title`/`kind`/`_meta` and no `toolCallId` — the client
  renders it on its own.
- `options` is always the same four; the agent does not offer a different set
  per call. The client's answer is one of the four option ids, or a cancelled
  outcome.
- `_meta` carries the gate's own context: `risk_level` and `reasoning`.

The client answers by id:

```json
{"jsonrpc":"2.0","id":7,"result":{"outcome":{"outcome":"selected","optionId":"allow_once"}}}
```

### The outcome decides the turn

Only an explicit selection of `allow_once` or `allow_always` approves.
Everything else — `reject_once`, `reject_always`, a cancelled outcome, an
unknown option id, a malformed answer, a request nobody answers within the
answer window — denies the tool. A denial is never an error: the tool does not
run and the turn reports `stopReason: "refusal"`. An approval is handled by the
existing allowlist callers, not by the gate:

- `shell_command` — `allow_always` persists the literal command in the
  agent's approved-shell-command list (the same allowlist the REPL and WebUI
  write); `allow_once` runs it once and persists nothing.
- MCP tools — `allow_always` persists the `<server>__<tool>` allowlist entry
  (and the tool may be added to the `<server>` entry); `allow_once` runs it
  once.
- `reject_always` persists nothing.

When a tool is refused, the agent also publishes a `tool_call_update` with
`status: "failed"` for the matched call, so the client stops rendering it as
running.

The gate fails closed at every step: if the agent cannot answer the request —
a write failure, the connection ending, the answer window expiring — the tool
is denied. Nothing in ACP mode asks the client to elicit anything beyond this
grant.

## Session model

Each session gets its own agent, layered over the global config directory and
the project folder's `.sprout` directory — agents are never shared between
sessions. Sessions are **persisted** to a per-sprout state file
(`<config>/acp/sessions/<id>.json`, mode 0600, records written atomically):
`session/new` writes the record, every `session/prompt` refreshes it with the
transcript, and `session/close` removes it. `session/load` restores the
record — the same `sessionId` — re-creates the agent in the session's cwd,
replays the transcript as `session/update` notifications, and is ready to
prompt on the same server. The replay is complete or the load fails: no
update of the history is dropped. A fresh connection finds the persisted
sessions with `session/list` and re-attaches one with `session/load`.

Reloading a session against a different cwd fails loudly (`-32602`): the
record names the project it belongs to, and a client that asks to load it in
a different project must not silently attach to that one. The same contract
applies to a session that is already live on the connection: a wrong cwd is
a loud failure there too, never a silent success for a project the session
does not belong to. Loading a session that is already live on the connection
in the correct cwd is a no-op — the client is already holding it, so nothing
is replayed.

If a restore fails (for example the agent cannot be bootstrapped), the
session is unregistered on this connection but its record stays on disk: a
transient bootstrap failure must not destroy the transcript. The same
applies to a session closed between the last save and a late prompt
completion — the persistence is skipped rather than resurrecting a record
the client believes is gone.

The record carries the id, the cwd, created/updated times, the optional title
and the conversation transcript — and nothing else. Credentials, provider
keys and MCP secrets are never written: message content, reasoning, tool
call arguments, tool-call identifiers, Meta values and the title are scrubbed
through secret redaction before the file lands on disk, and images are
dropped entirely. Files are validated on load (version tag, id match,
non-empty cwd) and rejected on mismatch rather than silently re-used.

`session/list` reports the sessions live on the connection first, then the
persisted ones, newest first. `session/close` removes a persisted session's
record whether or not it is live on the connection.


### Per-session MCP servers

`session/new` dials the client's `mcpServers` for that session only. A stdio
entry is registered into a per-session MCP manager (scoped to the session's
`cwd`), started and handshaken before the session is created; a server that
fails to start or answer the handshake is echoed with `status:"failed"` (and
the reason) and never reaches the agent. Non-stdio entries (`url`/`headers`)
are echoed `status:"ignored"` and never dialled — stdio only this phase.
Env values never appear in the echo or in any log line.

The session's servers carry no config file behind them: the agent marks them
session-owned, so the startup config walk and the runtime reconcile never
re-add or remove them and the tools are offered to the agent normally. They
are stopped when the session ends (`session/close`, shutdown) — the agent
stops them on Shutdown as well, so either path is safe.

## Cancellation and shutdown

- `session/cancel` interrupts the session's in-flight turn; the turn answers
  `stopReason: "cancelled"`. Cancelling an unknown or idle session is a no-op.
- `session/close` interrupts a turn in flight and answers immediately — the
  turn reports `cancelled` on its own.
- When stdin closes or the process is signalled, in-flight turns are
  interrupted and given up to 5 seconds to finish before the process exits.

## Testing an integration

Any JSON-RPC 2.0 library works. The smallest useful exchange, spawning the
binary and reading one message per line:

```python
import json, subprocess

proc = subprocess.Popen(["sprout", "agent", "--acp"],
                        stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
next_id = 0

def call(method, params):
    global next_id
    next_id += 1
    proc.stdin.write(json.dumps({"jsonrpc": "2.0", "id": next_id,
                                 "method": method, "params": params}) + "\n")
    proc.stdin.flush()
    while True:  # skip session/update notifications while waiting
        msg = json.loads(proc.stdout.readline())
        if msg.get("id") == next_id:
            return msg

call("initialize", {"protocolVersion": 1})
session = call("session/new", {"cwd": "/absolute/path/to/project", "mcpServers": []})
print(call("session/prompt", {"sessionId": session["result"]["sessionId"],
                              "prompt": [{"type": "text", "text": "summarise this repo"}]}))
# -> {"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}
proc.stdin.close()
proc.wait()
```

In-repo, the protocol behaviour is pinned by the tests in `pkg/acp`, which drive
a real server over in-memory pipes with a fake `TurnRunner` — no model, network
or provider configuration is involved.

## What it does not do (yet)

- **No MCP servers beyond stdio, and none on load**: `session/new` dials stdio
  servers per session and advertises `mcpCapabilities` (`http:false`,
  `sse:false`; stdio is the protocol baseline and is not itself advertised).
  HTTP/SSE `mcpServers` are echoed `ignored`, and `session/load` logs its
  `mcpServers` without dialling them. No `resources`/`prompts` forwarding
  either.
- **No elicitation flow**: only permission grants are asked of the client;
  nothing else (approvals other than the risk gate, AskUser questions, free-
  form input) is requested.
- **No audio, embedded-context or file-system blocks in prompts**: `image`
  blocks are decoded and forwarded to the agent, but `audio`, `resource` and
  `resource_link` blocks are dropped with a log line and are never forwarded.
  `promptCapabilities.audio` and `promptCapabilities.embeddedContext` are
  `false`. This is the recorded choice for the prompt reader; a future PR that
  adds them must advertise the capability and forward the blocks, not just
  parse and drop them.
