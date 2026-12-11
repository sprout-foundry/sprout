# Configuration

`sprout` is configured via a `config.json` file. It looks for this file first in `./.sprout/config.json` and then in `~/.config/sprout/config.json`. A default configuration is created on first run.

## Config layers and scopes

Configuration resolves as a layer stack (highest wins):

1. **Project layer** — `./.sprout/workspace.json` (legacy: `config.json`) inside a git repo; auto-detected and bootstrapped on first run in a repo.
2. **Global layer** — `~/.config/sprout/config.json` (or `$XDG_CONFIG_HOME/sprout`, or `SPROUT_CONFIG_DIR`). The machine-wide default.

A provider configured once — deliberately — is the default in every repo on the machine: when a repo's project layer records a provider switch, `last_used_provider` (and that provider's `provider_models` entry) is mirrored up into the global config, so the global always holds the latest provider known to work and a fresh repo starts with it. A repo that pins a provider in its project layer keeps the pin — the project layer overrides the global on read.

### Credentials resolution chain

API keys (file backend) resolve per provider, highest priority first:

1. Environment variable (`OPENAI_API_KEY`, `DEEPINFRA_API_KEY`, …)
2. Project store — `<repo>/.sprout/credentials/`
3. Global store — `~/.config/sprout/credentials/` (the central, machine-wide store)

The keyring backend (where available) is machine-wide by construction and unaffected by these scopes. Machine-wide state — the credential storage backend mode (`backend.mode`) and the keyring provider index — also lives in the global dir; a mode file persisted by an older version in a project dir is still read as a fallback.

Write a key into the central store (the default inside a repo) or the repo store:

```bash
sprout keys set openai            # default: central store when repo-isolated
sprout keys set openai --global   # force the central (machine-wide) store
sprout keys set openai --local    # force this repo's <repo>/.sprout store
```

Revoking a key in the global store propagates to every repo without a local override; there are no copies between stores.

## API Keys

API keys for services like DeepInfra, OpenAI, Ollama, etc., are stored securely in `~/.config/sprout/api_keys.json`, encrypted at rest. Storage goes to the OS keyring when it is available; if the keyring is unavailable, sprout falls back to the encrypted file store and persists that choice. In non-interactive sessions (no TTY, `-y`/`--daemon`, CI) the keyring is never touched — a locked-keyring unlock prompt could never be answered — and the file backend is used without overwriting the persisted choice. The backend can be forced with `SPROUT_CREDENTIAL_BACKEND=keyring` or `SPROUT_CREDENTIAL_BACKEND=file`. If a key is not found, `sprout` will prompt you to enter it. Set environment variables like `DEEPINFRA_API_KEY`, `OPENAI_API_KEY`, `OLLAMA_API_KEY` for convenience.

For GLM Coding Plan support, set `ZAI_API_KEY` and select the provider/model:

```bash
export ZAI_API_KEY=your_api_key
sprout agent --provider zai --model GLM-4.6 "implement feature X"
```

## Environment Variables

`sprout` respects the following environment variables:

| Variable | Description | Example |
|----------|-------------|---------|
| `SPROUT_NO_STREAM=1` | Disable streaming mode | `SPROUT_NO_STREAM=1 sprout agent "task"` |
| `SPROUT_NO_SUBAGENTS=1` | Disable subagent tools | `SPROUT_NO_SUBAGENTS=1 sprout agent "task"` |
| `SPROUT_HTTP_PROXY=<url>` | Send sprout's own web requests (fetch, search, downloads) and the browser it starts through this proxy; loopback stays direct. Commands sprout runs are not given a proxy | `SPROUT_HTTP_PROXY=http://127.0.0.1:8082 sprout agent "task"` |
| `SPROUT_NO_CONNECTION_CHECK=1` | Skip provider connection check | `SPROUT_NO_CONNECTION_CHECK=1 sprout agent "task"` |
| `SPROUT_RESOURCE_DIRECTORY=<dir>` | Store web/vision resources | `SPROUT_RESOURCE_DIRECTORY=captures` |
| `SPROUT_TRACE_DATASET_DIR=<dir>` | Enable dataset tracing | `SPROUT_TRACE_DATASET_DIR=traces` |
| `SPROUT_CONFIG=<dir>` | Custom config directory | `SPROUT_CONFIG=/my/config` |
| `CI=1` or `GITHUB_ACTIONS=1` | CI environment mode | `CI=1 sprout agent "task"` |
| `SPROUT_CREDENTIAL_BACKEND=<mode>` | Force credential storage backend: `keyring` (OS keyring) or `file` (encrypted file). `file` is recommended for headless/automated runs — it never touches the OS keyring and cannot hang on a locked-keyring prompt | `SPROUT_CREDENTIAL_BACKEND=file sprout agent "task"` |
| `GITHUB_PERSONAL_ACCESS_TOKEN` | GitHub token for MCP | Auto-starts a local `npx -y @modelcontextprotocol/server-github` server when present (see `pkg/agent/mcp.go`) |
| `OPENAI_API_KEY`, `DEEPINFRA_API_KEY`, etc. | API keys for providers | Set directly or in `api_keys.json` |

> **Legacy**: The `SPROUT_*` in new scripts.

## config.json Settings

The configuration uses a flat structure focused on provider and model management. Here's the complete structure with defaults:

```json
{
  "version": "2.0",
  "last_used_provider": "openai",
  "provider_models": {
    "openai": "gpt-5-mini",
    "zai": "GLM-4.6",
    "deepinfra": "deepseek-ai/DeepSeek-V3.1-Terminus",
    "openrouter": "openai/gpt-5",
    "ollama-local": "qwen3-coder:30b",
    "ollama-cloud": "deepseek-v3.1:671b"
  },
  "provider_priority": [
    "openai",
    "zai",
    "openrouter",
    "deepinfra",
    "ollama-cloud",
    "ollama-local"
  ],
  "mcp": {
    "enabled": false,
    "servers": {},
    "auto_start": false,
    "auto_discover": false,
    "timeout": 120000000000
  },
  "file_batch_size": 10,
  "max_concurrent_requests": 5,
  "request_delay_ms": 100,
  "enable_security_checks": true,
  "enable_pre_write_validation": false,
  "api_timeouts": {
    "connection_timeout_sec": 30,
    "first_chunk_timeout_sec": 60,
    "chunk_timeout_sec": 320,
    "overall_timeout_sec": 600
  },
  "preferences": {},
  "custom_providers": {},
  "resource_directory": "",
  "reasoning_effort": "",
  "subagent_provider": "",
  "subagent_model": "",
  "pdf_ocr_enabled": true,
  "pdf_ocr_provider": "ollama",
  "pdf_ocr_model": "glm-ocr",
  "history_scope": "workspace"
}
```

### Key Sections

#### `provider_models`

Maps each provider to their default model. These models are used when no specific model is specified in commands.

#### `provider_priority`

Defines the order in which providers are tried when multiple are available. The first available provider in this list is used by default.

#### `mcp`

Model Context Protocol configuration:

- `enabled`: Enable MCP servers (default: `false`)
- `servers`: Map of server names to configurations
- `auto_start`: Auto-start MCP servers on launch (default: `false`)
- `auto_discover`: Auto-discover available MCP servers (default: `false`)
- `timeout`: Per-server request timeout when a server does not set its own (default: 120s)

#### `last_used_provider`

Tracks the most recently used provider for quick switching.

#### `api_timeouts`

Configures timeouts for API requests:

- `connection_timeout_sec`: Timeout for establishing connection (default: 30s)
- `first_chunk_timeout_sec`: Timeout for first response chunk (default: 60s)
- `chunk_timeout_sec`: Timeout between response chunks (default: 320s)
- `overall_timeout_sec`: Maximum total request time (default: 600s)

#### `subagent_provider` and `subagent_model`

Separate provider/model configuration for subagents. Leave empty to use the main provider/model.

#### `roles`

Maps a model role to a provider and model. A role pins a specific
provider/model to a named purpose, so e.g. planning can run on a stronger
model while routine work runs on a cheaper one. The built-in roles are
`planner` (plan mode), `coder` (the main agent loop), `summarizer` (progress
and change summaries), `reviewer` (code review), `commit` (commit messages),
and `worker` (delegated routine subtasks).

```json
"roles": {
  "coder":  { "provider": "…", "model": "…" },
  "worker": { "provider": "…", "model": "…" }
}
```

Set one with `sprout config set role.<name>.model …` /
`role.<name>.provider …`, or under Settings → Role Models. An unset field
falls back to the conversation's provider/model; an unset role resolves to the
conversation's pair, so behaviour is unchanged until a role is pointed at a
model.

The `worker` role serves the `worker` subagent persona, which the main agent
uses for delegated routine subtasks — reading and searching, summarising files
or logs, mechanical edits, running a test and reporting the result, and
boilerplate. Leave `worker` unset and it falls back to the coder model, so
delegation is unchanged until you point it at a cheaper model. Planning,
debugging, design decisions, and the final review stay on the coder model;
only the well-scoped routine work above is handed to the worker.

#### `commit_attribution`

Records AI assistance in the commits Sprout itself creates. `"trailer"` (default) appends a git trailer per tool+model; `"off"` adds nothing:

```
Assisted-by: sprout/0.30.0 (deepinfra/deepseek-ai/DeepSeek-V4.1-Flash)
```

The version is the Sprout build (`dev` for source builds). It applies to `sprout commit` and `/commit`, the agent's `commit` tool and the `git` tool's commit operation, and commits made from the web UI. A `git commit` the agent types into a shell command is not rewritten. The trailer names the agent's provider/model — in a session, the session model; for a standalone `sprout commit`, which cannot see the session that made the changes, the configured model — plus the model that generated the commit message when one did. It joins an existing trailer block (`Signed-off-by:` etc.) and is not duplicated on an amend or re-run. Sprout never writes a `Co-Authored-By` line for a tool and strips any from generated commit messages. It is on by default; set it to `"off"` with `sprout config set commit_attribution off` or under Settings → Advanced → Commit & Review to disable the trailer.

Every transcript snapshot (`/transcript`, and the automatic pre/post-compaction captures) records the `provider` and `model` that served the session, so a reader of the transcript knows which model did the work. The `commit` tool accepts `transcript_provider` and `transcript_model` for exactly that case: when the committing agent is not the one that made the changes — a resumed session, a subagent, or an agent working from a transcript — the recorded pair names the trailer, and the committing agent's own pair is listed too when it differs.

#### `commit_trailers`

Default git trailers — `"Key: Value"` lines — appended to every commit Sprout creates, e.g. `["Assisted-by: sprout/0.30.0 (<provider>/<model>)"]`. It applies to the same surfaces as `commit_attribution`: `sprout commit` and `/commit`, the agent's `commit` tool (including the `trailers` parameter) and the `git` tool's commit operation, and commits made from the web UI.

Trailers are written with `git interpret-trailers` semantics: a new trailer block is separated from the message body by exactly one blank line, a message that already ends in a trailer block is joined rather than duplicated, and an identical trailer (case-insensitive key, trimmed value) is never added twice. `--dry-run` shows the final message with the trailers included.

Sources are unioned in this order: the `commit_trailers` list from the layered config (the repo's `.sprout` workspace config over the global config), the repository's `AGENTS.md` `## Commit Trailers` section (each `Key: value` line, optionally a markdown list item), and explicit `--trailer "Key: Value"` flags (CLI and `/commit`, repeatable) or the commit tool's `trailers` parameter. Duplicates collapse across sources. With `commit_attribution: trailer`, the session's `Assisted-by: sprout/...` line and a configured `Assisted-by: ...` entry can both appear — dedup only collapses identical normalized trailers. Set the config value with `sprout config set commit_trailers "Key: Value,Other: value"`.

#### `coordinator_auto_activate`

Opt in to automatic activation of the `coordinator` persona when sprout starts in the user's `$HOME` directory. Default: `false` — activate explicitly with `/persona coordinator`. The legacy `disable_coordinator_auto_activate` flag is still parsed but does nothing.

#### `pdf_ocr_enabled`, `pdf_ocr_provider`, `pdf_ocr_model`

PDF analysis settings for OCR processing. When enabled, uses the specified provider and model for PDF text extraction.

#### `memory_prompt` and `memory_prompt_max_bytes`

How memories (`<config dir>/memories/*.md`) enter the conversation's first user message. Every request replays that message as prefix, so with a large memory store this is the biggest share of a request's fixed tokens.

- `"index"` (default, or unset): one line per memory, its name and first line of text. The model reads the bodies it needs with `manage_memory` (`read`, `search`).
- `"full"`: every memory body, alphabetically, up to `memory_prompt_max_bytes` (default 50 000 bytes, about 12 500 tokens).
- `"off"`: no memories in the prompt; `manage_memory` still lists, searches and reads them.

```json
{ "memory_prompt": "full" }
```

#### `risk_profile` and `risk_profiles`

Selects the shell-command risk cascade preset and (optionally) customizes its rules. See [`docs/SECURITY.md#risk-profiles`](SECURITY.md#risk-profiles) for the full table of profiles, behavior, and override format.

Short version:

```json
{
  "risk_profile": "default",
  "risk_profiles": {
    "default": { "low_risk": [...], "medium_risk": [...], "high_risk_never": [...], "default_risk": "medium" }
  }
}
```

Five built-in profiles: `readonly`, `cautious`, `default`, `permissive`, `unrestricted`. Override any of them, or add your own named profile. CLI flag `--risk-profile` and workflow JSON `risk_profile` field both override this value per-session / per-step.

## Zsh Command Detection

When using zsh as your shell, `sprout` automatically detects commands available in your environment (external commands, builtins, aliases, and functions) and executes them directly instead of sending them to the AI. This feature is **enabled by default** when using zsh.

### Configuration Options

To modify behavior, add to your `~/.config/sprout/config.json`:

```json
{
  "enable_zsh_command_detection": true,
  "auto_execute_detected_commands": true
}
```

- `enable_zsh_command_detection`: Enable/disable command detection (default: `true`)
- `auto_execute_detected_commands`: Auto-execute detected commands without prompting (default: `true`)

### To disable auto-execution (prompt for confirmation):

```json
{
  "auto_execute_detected_commands": false
}
```

### To disable the feature entirely:

```json
{
  "enable_zsh_command_detection": false
}
```

### How it works:

1. When you type a command that matches an available zsh command (e.g., `git status`, `ls -la`), `sprout` detects it
2. By default, **auto-executes** the command immediately (configurable):
   ```
   [Detected external command: git] [/usr/bin/git]
   [Auto-executing]
   ▶ Executing: git status
   ```
3. If you've disabled auto-execution, it will ask for confirmation first
4. If it's not a clear command, falls through to normal AI processing
5. Without `!`, input only runs when it reads like a command line: a real subcommand (`go test`, `npm install`, `git status`), a Makefile target (`make build`), or shell-looking arguments (flags, paths, pipes, `file.ext`, an existing path). A bare word, a question, or a sentence that starts with a command's name ("make sure the tests pass", "find the bug") goes to the assistant — prefix it with `!` to run it anyway

### Manual execution with `!`:

Prefix your command with `!` to force auto-execution (overrides config):
```bash
sprout> !git status  # Always executes immediately
```

### Why use this?

- **Faster execution**: Commands run instantly without AI involvement
- **Predictable behavior**: Exact command execution vs AI interpretation
- **Better for routine tasks**: Use shell for simple commands, AI for complex ones
- **Configurable safety**: Choose between auto-execute or confirmation prompts

### Fallback behavior:

If the input is not clearly a command, it will be passed to the AI as normal. This feature only triggers when zsh can confirm the first word is a valid command, builtin, alias, or function.

## CI/CD and Non-Interactive Usage

`sprout` is designed to work seamlessly in CI/CD pipelines and automated environments:

### Automatic CI Detection

`sprout` automatically detects CI environments via `CI` or `GITHUB_ACTIONS` environment variables. When detected:

- Clean, structured output without terminal control sequences
- Progress updates every 5 seconds with token/cost tracking
- Structured summaries at completion with iteration counts and metrics

### Example Usage in CI:

```bash
# Basic CI usage
CI=1 sprout agent "Review changes and generate commit message"

# Headless runs: force the file credential backend so startup never probes
# the OS keyring (which can raise a locked-keyring prompt and hang):
CI=1 SPROUT_CREDENTIAL_BACKEND=file sprout agent "Review changes and generate commit message"

# With specific provider/model
sprout agent --provider deepinfra --model "deepseek-ai/DeepSeek-V3.1-Terminus" "task"

# Skip prompts for automation
sprout agent --skip-prompt "Implement feature"

# Disable streaming for scripts
SPROUT_NO_STREAM=1 sprout agent "task"

# Skip provider connection check (faster in CI)
SPROUT_NO_CONNECTION_CHECK=1 sprout agent "task"
```

### Piped Input Support

For scripted automation, `sprout` supports piped input:

```bash
echo "Analyze main.go for potential issues" | sprout agent --prompt-stdin
```

### Exit Code Handling

`sprout` returns appropriate exit codes for CI integration:

- `0`: Success
- Non-zero: Error or failure

### Example GitHub Actions Workflow:

```yaml
- name: Run sprout agent
  env:
    OPENAI_API_KEY: ${{ secrets.OPENAI_API_KEY }}
  run: |
    CI=1 sprout agent --skip-prompt "Review staged changes"
    sprout commit --skip-prompt
```
