/**
 * Stats/Health/Providers/Misc domain API — adapter-aware operations.
 */

import type {
  StatsResponse,
  ProviderOption,
  ProviderModelsResponse,
  DeepReviewResponse,
  DeepReviewFixResponse,
  DeepReviewFixStartResponse,
  DeepReviewFixStatusResponse,
  LocalLLMStatus,
  LocalLLMModel,
} from './types';

// ── Stats ──────────────────────────────────────────────────────────

export async function getStats(fetchFn: typeof fetch): Promise<StatsResponse> {
  const response = await fetchFn('/api/stats');
  if (!response.ok) throw new Error('Failed to fetch stats');
  return response.json();
}

// ── Health ─────────────────────────────────────────────────────────

export async function checkHealth(fetchFn: typeof fetch): Promise<boolean> {
  try {
    const response = await fetchFn('/health');
    return response.ok;
  } catch {
    // best-effort: unreachable backend reports as not healthy.
    return false;
  }
}

// ── Providers ──────────────────────────────────────────────────────

/**
 * `test` is the in-process mock sentinel (`api.TestClientType` on the Go side).
 * Defense-in-depth: the daemon filters it out of GetAvailableProviders(), but
 * we also strip it here in case an older daemon or a stale CustomProviders
 * entry re-introduces it — selecting it from the UI and persisting it to
 * LastUsedProvider silently breaks the next session.
 */
export function stripTestProvider<T extends { id: string }>(providers: readonly T[]): T[] {
  return providers.filter((p) => p.id !== 'test');
}

export async function getProviders(
  fetchFn: typeof fetch,
): Promise<{ providers: ProviderOption[]; current_provider?: string; current_model?: string }> {
  const response = await fetchFn('/api/providers');
  if (!response.ok) throw new Error('Failed to fetch providers');
  const data = await response.json();
  return { ...data, providers: stripTestProvider(data.providers ?? []) };
}

export async function getProviderModels(fetchFn: typeof fetch, provider: string): Promise<ProviderModelsResponse> {
  const params = new URLSearchParams({ provider });
  const response = await fetchFn(`/api/providers/models?${params.toString()}`);
  if (!response.ok) {
    const text = await response.text();
    throw new Error(text || `Failed to fetch models: HTTP ${response.status}`);
  }
  return response.json();
}

// ── Review ─────────────────────────────────────────────────────────

/** `dir`: the repository to review and fix (services/gitRepoSelection.ts); omitted, the project folder. */
export async function generateDeepReview(fetchFn: typeof fetch, dir?: string): Promise<DeepReviewResponse> {
  const response = await fetchFn(
    '/api/git/deep-review',
    dir
      ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ dir }) }
      : { method: 'POST' },
  );
  if (!response.ok) throw new Error('Failed to generate review');
  return response.json();
}

export async function fixFromDeepReview(
  fetchFn: typeof fetch,
  reviewOutput: string,
  dir?: string,
): Promise<DeepReviewFixResponse> {
  const response = await fetchFn('/api/git/deep-review/fix', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ review_output: reviewOutput, ...(dir ? { dir } : {}) }),
  });
  if (!response.ok) throw new Error('Failed to fix from review');
  return response.json();
}

export async function startFixFromDeepReview(
  fetchFn: typeof fetch,
  reviewOutput: string,
  options?: { fixPrompt?: string; selectedItems?: string[]; dir?: string },
): Promise<DeepReviewFixStartResponse> {
  const response = await fetchFn('/api/git/deep-review/fix/start', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      review_output: reviewOutput,
      fix_prompt: options?.fixPrompt,
      selected_items: options?.selectedItems,
      ...(options?.dir ? { dir: options.dir } : {}),
    }),
  });
  if (!response.ok) throw new Error('Failed to start async fix');
  return response.json();
}

export async function getFixFromDeepReviewStatus(
  fetchFn: typeof fetch,
  jobId: string,
  since = 0,
): Promise<DeepReviewFixStatusResponse> {
  const response = await fetchFn(`/api/git/deep-review/fix/status?job_id=${encodeURIComponent(jobId)}&since=${since}`);
  if (!response.ok) throw new Error('Failed to get fix status');
  return response.json();
}

// ── Support ────────────────────────────────────────────────────────

export async function exportSupportBundle(fetchFn: typeof fetch): Promise<void> {
  const response = await fetchFn('/api/support-bundle', { method: 'GET' });
  if (!response.ok) {
    // Read the error body for a descriptive message (e.g., in cloud mode the
    // server returns { error: 'Support bundles not available in cloud mode' }).
    const errData = await response.json().catch(() => ({}));
    throw new Error(String(errData.error || errData.message || `Support bundle failed: HTTP ${response.status}`));
  }

  const disposition = response.headers.get('Content-Disposition') ?? '';
  const match = disposition.match(/filename="([^"]+)"/);
  const filename = match ? match[1] : 'sprout-diagnostics.zip';

  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
  URL.revokeObjectURL(url);
}

// ── Local LLM ──────────────────────────────────────────────────────

export async function getLocalLLMStatus(fetchFn: typeof fetch): Promise<LocalLLMStatus> {
  const response = await fetchFn('/api/local-llm/status');
  if (!response.ok) throw new Error('Failed to get local LLM status');
  return response.json();
}

export async function startLocalLLM(
  fetchFn: typeof fetch,
): Promise<{ status: string; endpoint?: string; pid?: number }> {
  const response = await fetchFn('/api/local-llm/start', { method: 'POST' });
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(String(data.message || data.error || `HTTP ${response.status}`));
  }
  return response.json();
}

export async function getLocalLLMModels(
  fetchFn: typeof fetch,
): Promise<{ models: LocalLLMModel[]; recommended: string; model_dir: string }> {
  const response = await fetchFn('/api/local-llm/models');
  if (!response.ok) throw new Error('Failed to get local LLM models');
  return response.json();
}

export async function downloadLocalLLMModel(
  fetchFn: typeof fetch,
  model?: string,
): Promise<{ status: string; model: string; message: string }> {
  const params = model ? `?model=${encodeURIComponent(model)}` : '';
  const response = await fetchFn(`/api/local-llm/download${params}`, { method: 'POST' });
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(String(data.message || data.error || `HTTP ${response.status}`));
  }
  return response.json();
}

export async function cancelLocalLLMDownload(
  fetchFn: typeof fetch,
  model: string,
): Promise<{ status: string; model: string }> {
  const response = await fetchFn(`/api/local-llm/download/cancel?model=${encodeURIComponent(model)}`, {
    method: 'POST',
  });
  if (!response.ok) {
    const data = await response.json().catch(() => ({}));
    throw new Error(String(data.message || data.error || `HTTP ${response.status}`));
  }
  return response.json();
}
