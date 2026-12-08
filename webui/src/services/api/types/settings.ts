/**
 * Settings, MCP, custom providers, skills, hotkeys, and subagent API types.
 */

export interface SproutSettings {
  reasoning_effort: string;
  output_verbosity: string;
  /** "trailer" (default) or "off": Assisted-by trailer on commits Sprout creates. */
  commit_attribution?: string;
  disable_thinking?: boolean;
  risk_profile?: string;
  system_prompt_text: string;
  skip_prompt: boolean;
  enable_zsh_command_detection: boolean;
  auto_execute_detected_commands: boolean;
  history_scope: string;
  subagent_provider: string;
  subagent_model: string;
  /** Per-role model selection. Maps a role name (e.g. "coder",
   *  "planner") to an optional provider/model override. An absent or
   *  empty entry means the role falls back to the conversation's
   *  provider/model. */
  roles?: Record<string, { provider?: string; model?: string }>;
  subagent_max_depth?: number;
  subagent_max_parallel?: number;
  subagent_parallel_enabled?: boolean;
  default_subagent_persona: string;
  api_timeouts: {
    connection_timeout_sec: number;
    first_chunk_timeout_sec: number;
    chunk_timeout_sec: number;
    overall_timeout_sec: number;
    commit_message_timeout_sec?: number;
  } | null;
  mcp: {
    enabled: boolean;
    auto_start: boolean;
    auto_discover: boolean;
    timeout: string;
    servers: Record<string, MCPServerConfig>;
  };
  custom_providers: Record<string, CustomProviderConfig>;
  skills: Record<string, SkillConfig>;
  /** Cap the effective context window (tokens). Limits how large a request's input can be,
   *  reducing cost on models with very large native context windows. 0 or absent = no limit. */
  max_context_tokens?: number | null;
  /** Absolute live-context size (tokens) at which compaction fires, regardless of how
   *  large the model's window is. 0 or absent = the built-in default applies. */
  compaction_ceiling_tokens?: number;
  compaction_continuation_share?: number;
  /** Computer Use configuration (SP-063) — gates the computer_user persona's desktop-control tools. */
  computer_use?: {
    enabled: boolean;
    max_actions_per_minute: number;
    audit_log_dir: string;
    project_folder_allowlist: string[];
  };
  /** Wakeup / auto-resume configuration (SP-108). */
  wakeup?: {
    enabled: boolean;
    max_tokens_per_session: number;
    max_resumes_per_session: number;
  };
}

export interface HotkeyEntry {
  key: string;
  command_id: string;
  description?: string;
  global?: boolean;
}

export interface HotkeyConfig {
  version: string;
  hotkeys: HotkeyEntry[];
  path?: string;
}

export interface MCPServerConfig {
  name: string;
  type?: string;
  command?: string;
  args?: string[];
  url?: string;
  env?: Record<string, string>;
  credentials?: Record<string, string>;
  /** HTTP headers for `type: "http"` servers; values may be credential placeholders. */
  headers?: Record<string, string>;
  working_dir?: string;
  timeout?: string;
  auto_start?: boolean;
  max_restarts?: number;
}

export interface MCPSettingsResponse {
  mcp: {
    enabled: boolean;
    auto_start: boolean;
    auto_discover: boolean;
    timeout: string;
    servers: Record<string, MCPServerConfig>;
  };
}

export interface CustomProviderConfig {
  name: string;
  endpoint: string;
  model_name: string;
  context_size: number;
  model_context_sizes?: Record<string, number>;
  reasoning_effort?: string;
  temperature?: number;
  top_p?: number;
  parameters?: Record<string, unknown>;
  requires_api_key: boolean;
  tool_calls?: string[];
  env_var?: string;
  chunk_timeout_ms?: number;
  supports_vision?: boolean;
  vision_model?: string;
  vision_fallback_provider?: string;
  vision_fallback_model?: string;
  billing_type?: 'pay_per_token' | 'subscription' | 'free';
}

export interface CustomProvidersResponse {
  custom_providers: Record<string, CustomProviderConfig>;
}

export interface SkillConfig {
  id: string;
  name: string;
  description: string;
  path: string;
  enabled: boolean;
  metadata?: Record<string, string>;
  allowed_tools?: string;
}

export interface SkillsResponse {
  skills: Record<string, SkillConfig>;
}

// SP-086-4: Install/manage skills via the HTTP API.
export interface SkillInstallResult {
  skill_id: string;
  install_dir: string;
  origin: {
    type: string;
    url?: string;
    path?: string;
    registry_id?: string;
    ref?: string;
    commit_sha?: string;
    installed_at: string;
  };
}

export interface SkillRegistryEntry {
  id: string;
  name: string;
  description: string;
  git_url: string;
  git_ref: string;
  path_in_repo: string;
}

export interface SubagentTypeInfo {
  id: string;
  name: string;
  description: string;
  provider: string;
  model: string;
  system_prompt: string;
  system_prompt_text?: string;
  allowed_tools: string[];
  aliases: string[];
  enabled: boolean;
  /**
   * Where the definition came from: `core`, `host`, `user` or `project`
   * (SP-175). Absent on older payloads and read as core.
   */
  source?: string;
}

export interface SubagentTypesResponse {
  subagent_types: Record<string, SubagentTypeInfo>;
  available_providers: Array<{ id: string; name: string; models: string[] }>;
  current_provider: string;
  current_model: string;
}
