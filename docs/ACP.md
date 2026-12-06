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
`--provider` is likewise ignored (a warning is printed): ACP sessions use the
provider configured for the project. `--mock-llm` is honoured: it makes ACP
sessions use the deterministic offline mock provider (no network, no keys),
which is the supported way to smoke-test the protocol and the `--acp` wiring:
`sprout agent --acp --mock-llm`.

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
| `initialize` | request | Must come first. Answers `protocolVersion: 1` and the capabilities actually implemented, including the `_meta` permission extension (below). |
| `session/new` | request | `cwd` (absolute) required; `mcpServers` accepted and logged, not connected. Returns `{sessionId}`. |
| `session/list` | request | Optional `sessionId` / `cwd` filters; full list otherwise. Never paginates (a `cursor` is rejected). |
| `session/close` | request | Idempotent. Interrupts a turn in flight and drops the session's agent. |
| `session/prompt` | request | Runs one user turn; answered once, with a `stopReason`. |
| `session/request_permission` | request (agent → client) | Asks the client to approve a tool that requires approval. Answered by the client with one of the option ids (or cancelled). |
| `session/update` | notification (agent → client) | Progress during a turn. |
| `session/cancel` | notification (client → agent) | Interrupts the session's turn; never answered. |

### `initialize`

`agentCapabilities` reports the capabilities actually implemented: session new/close/list,
text-only prompts, no load, no MCP. The permission flow is advertised as an
agent extension under `agentCapabilities._meta`, keyed `com.sprout/permission`
(see [Permission flow](#permission-flow)); ACP v1 has no standard field for
it, so clients that do not read `_meta` simply never see
`session/request_permission` and tools keep running under the configured
security policy.

### `session/prompt`

```json
{"jsonrpc":"2.0","id":3,"method":"session/prompt",
 "params":{"sessionId":"sess_…","prompt":[{"type":"text","text":"why is CI red?"}]}}
```

- At least one `text` block is required; other block types (`image`,
  `resource`, `resource_link`, …) are logged and ignored rather than rejected.
- Text blocks are joined with newlines into one query.
- Exactly one turn may run per session. A second `session/prompt` for a busy
  session is answered immediately with `-32603` ("session already busy").
- The response is always one of:

```json
{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}
```

| `stopReason` | Meaning |
|--------------|---------|
| `end_turn` | The turn finished. |
| `cancelled` | `session/cancel` (or `session/close`, or shutdown) interrupted it. |
| `refusal` | The client refused a permission request and the tool never ran. The turn ends with this reason, not an error. |

A turn that fails for any other reason is answered with a JSON-RPC error
(`-32603`), not a `stopReason`.

### `session/update` mapping

Agent events are translated into ACP updates while a turn runs:

| Sprout event | ACP `sessionUpdate` |
|--------------|---------------------|
| `stream_chunk` (`content_type: reasoning`) | `agent_thought_chunk` — `content: {type:"thought", text}` |
| `stream_chunk` (any other content type) | `agent_message_chunk` — `content: {type:"text", text}` |
| `tool_start` | `tool_call` — `toolCallId`, `title` (display name, else tool name), `kind` (the ACP ToolKind enum: `read`/`edit`/`delete`/`move`/`search`/`execute`/`think`/`fetch`, or `other` for tools outside the mapping), `status:"in_progress"`, `rawInput` (the arguments as a JSON object when they parse as one, else the raw string) |
| `tool_end` | `tool_call_update` — `toolCallId`, `status` (`completed`/`failed`), `rawOutput` (result, else the error text) |

Everything else the agent emits (`query_started`, `agent_message`,
`file_changed`, metrics, approval prompts, …) is **not** forwarded: ACP has no
representation for it in this phase. Updates are queued through a bounded
publisher; if a client stops draining stdout, updates are dropped (logged)
rather than blocking the turn.

## Permission flow

A tool that requires approval is never run silently in ACP mode. The agent's
risk gate — the same approval manager the REPL and WebUI drive — runs first;
when it publishes a tool approval request, the agent sends the client a
`session/request_permission` request and the turn blocks until the client
answers. The client supplies the decision; the agent supplies the request.

The agent advertises the flow in `initialize` under `agentCapabilities._meta`,
keyed `com.sprout/permission` (ACP v1 has no field for it; see the
`initialize` notes below).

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

Sessions are **in-memory**: `session/list` only ever reports sessions live on
the current connection, and closing the process ends them all. There is no
`session/load` and no persistence of ACP sessions. Each session gets its own
agent, layered over the global config directory and the project folder's
`.sprout` directory — agents are never shared between sessions.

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

- **No `session/load`**: sessions cannot be resumed across connections.
- **No MCP servers**: `session/new`'s `mcpServers` is accepted and logged, but
  nothing is dialled or advertised (`mcpCapabilities` is omitted).
- **No elicitation flow**: only permission grants are asked of the client;
  nothing else (approvals other than the risk gate, AskUser questions, free-
  form input) is requested.
- **`_meta` capability is agent-extension only**: ACP v1 has no field for the
  permission flow, so it is advertised under `agentCapabilities._meta` keyed
  `com.sprout/permission`, not as a standard capability. Clients that do not
  read extensions simply never see `session/request_permission` and tools
  still run under the configured risk profile.
- **No terminal, file-system or image content blocks**: prompts are text only;
  other blocks are dropped with a log line.
- **No token or turn-count stop reasons**: only `end_turn`, `cancelled` and
  `refusal` are produced today (`max_tokens` and `max_turn_requests` are not
  surfaced).
