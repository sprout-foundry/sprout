/**
 * Common/general API types shared across domains.
 */

import type { ShellInfo } from '@sprout/ui';

export type { ShellInfo };

export interface StatsResponse {
  provider: string;
  model: string;
  session_id: string;
  query_count: number;
  queries?: number;
  uptime: string;
  uptime_formatted?: string;
  connections: number;

  total_tokens: number;
  prompt_tokens: number;
  completion_tokens: number;
  cached_tokens: number;
  cache_efficiency: number;

  current_context_tokens: number;
  max_context_tokens: number;
  context_usage_percent: number;
  context_warning_issued: boolean;

  total_cost: number;
  cached_cost_savings: number;

  last_tps: number;

  current_iteration: number;
  max_iterations: number;

  streaming_enabled: boolean;
  debug_mode: boolean;

  is_processing?: boolean;
}

export interface QueryRequest {
  query: string;
  chat_id?: string;
}

export interface FilesResponse {
  message: string;
  files: Array<{
    path: string;
    modified: boolean;
    content?: string;
  }>;
}

export interface ProviderOption {
  id: string;
  name: string;
  models: string[];
}

export interface ProviderModel {
  id: string;
  name?: string;
  context_length?: number;
  /** Roles the model meets the deterministic minimum bar for ("primary", "subagent"). */
  eligible_roles?: string[];
  /** Roles backed by the capability probe (⊆ eligible_roles). */
  recommended_roles?: string[];
  /** Non-blocking caveats to surface (e.g. a small context window). */
  warnings?: string[];
  /** Feature/state tags; the local provider marks not-downloaded catalog entries. */
  tags?: string[];
}

export interface ProviderModelsResponse {
  provider: string;
  models: ProviderModel[];
  /**
   * Machine-readable explanation for an empty `models` list. Populated
   * by environment shells (e.g. the Studio bridge) so the UI can say
   * WHY no models loaded instead of a bare empty state. Null/absent on
   * success. Values: 'no-key' | 'no-endpoint' | 'error' |
   * 'unavailable' | 'unknown-provider'.
   */
  reason?: string | null;
  /** Free-text cause behind `reason`, safe to show next to it. */
  detail?: string | null;
}

export interface LocalLLMDownloadStatus {
  model_id: string;
  status: 'downloading' | 'completed' | 'failed' | 'canceled';
  bytes_downloaded: number;
  total_bytes?: number;
  error?: string;
}

export interface LocalLLMModel {
  id: string;
  name: string;
  dir?: string;
  present: boolean;
  size_hint: string;
  tier?: string;
  description?: string;
  /** One-line positioning from the catalog: quality and speed vs neighbours. */
  blurb?: string;
  /** Approximate size on disk in bytes (0/absent when unknown). */
  download_bytes?: number;
  /** False when the models volume cannot hold this download. */
  fits_disk?: boolean;
  download?: LocalLLMDownloadStatus | null;
}

export interface LocalLLMStatus {
  available: boolean;
  mlx_available: boolean;
  runtime_downloadable?: boolean;
  hint?: string;
  running: boolean;
  model_present: boolean;
  model_dir: string;
  platform: string;
  endpoint: string;
  recommended_model: string;
  /** Free bytes on the models volume (0 when unknown). */
  disk_free?: number;
  models: LocalLLMModel[];
}

export interface ProvidersResponse {
  providers: Array<{
    id: string;
    name: string;
    models: string[];
  }>;
}
