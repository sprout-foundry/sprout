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
| `initialize` | request | Must come first. Answers `protocolVersion: 1` and the capabilities actually implemented. |
| `session/new` | request | `cwd` (absolute) required; `mcpServers` (stdio) dialled for the session and echoed per server. Returns `{sessionId, mcpServers}`. |
| `session/list` | request | Optional `sessionId` / `cwd` filters; full list otherwise. Never paginates (a `cursor` is rejected). |
| `session/close` | request | Idempotent. Interrupts a turn in flight and drops the session's agent. |
| `session/prompt` | request | Runs one user turn; answered once, with a `stopReason`. |
| `session/update` | notification (agent → client) | Progress during a turn. |
| `session/cancel` | notification (client → agent) | Interrupts the session's turn; never answered. |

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

## Session model

Sessions are **in-memory**: `session/list` only ever reports sessions live on
the current connection, and closing the process ends them all. There is no
`session/load` and no persistence of ACP sessions. Each session gets its own
agent, layered over the global config directory and the project folder's
`.sprout` directory — agents are never shared between sessions.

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

- **No `session/load`**: sessions cannot be resumed across connections.
- **No MCP servers beyond stdio**: `session/new` dials stdio servers per
  session and advertises `mcpCapabilities` (`http:false`, `sse:false`; stdio is
  the protocol baseline and is not itself advertised). HTTP/SSE `mcpServers`
  are echoed `ignored`. No `resources`/`prompts` forwarding either.
- **No permission or elicitation flow**: tools run under the configured
  security policy; approval prompts are never forwarded to the client as ACP
  requests, and nothing in ACP mode asks a user interactively.
- **No terminal, file-system or image content blocks**: prompts are text only;
  other blocks are dropped with a log line.
- **No token or turn-count stop reasons**: only `end_turn` and `cancelled` are
  produced today (`max_tokens` and `max_turn_requests` are not surfaced).
