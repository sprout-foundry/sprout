import { useEffect, useState, useCallback, useMemo, useRef } from 'react';
import { AlertTriangle, Check, Download, Loader2, Star } from 'lucide-react';
import { ApiService } from '../services/api';
import type { ProviderModel } from '../services/api/types';
import { debugLog } from '../utils/log';
import './ThemedDialog.css';
import { copy } from '../config/copy';

// normalizeModels tolerates both the rich object shape and a legacy plain-string
// list, so the modal renders correctly regardless of server/adapter variation.
function normalizeModels(raw: unknown): ProviderModel[] {
  if (!Array.isArray(raw)) return [];
  return raw
    .map((m): ProviderModel | null => {
      if (typeof m === 'string') return { id: m };
      if (m && typeof m === 'object' && typeof (m as ProviderModel).id === 'string') return m as ProviderModel;
      return null;
    })
    .filter((m): m is ProviderModel => m !== null);
}

export interface ModelSelectionModalProps {
  provider: string;
  /**
   * Why the modal opened. `unavailable` shows the warning-styled "Model
   * Not Available" treatment (the original error-recovery use case);
   * `switch` shows a neutral "Choose a model" treatment for proactive
   * switching from the status bar.
   */
  reason?: 'unavailable' | 'switch';
  onClose: () => void;
  onSelectModel: (model: string) => void;
}

function ModelSelectionModal({
  provider,
  reason = 'unavailable',
  onClose,
  onSelectModel,
}: ModelSelectionModalProps): JSX.Element {
  const [models, setModels] = useState<ProviderModel[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  /** Why the list came back empty, as reported by the backend. */
  const [emptyDetail, setEmptyDetail] = useState<string | null>(null);
  const [selectedModel, setSelectedModel] = useState<string>('');
  const [filter, setFilter] = useState('');
  // Downloads: model ID → live status. Local-provider rows tagged
  // "not downloaded" get an inline download button; selecting one starts
  // the download and the modal selects it on completion.
  const [downloadStates, setDownloadStates] = useState<Record<string, string>>({});
  const [downloadErrors, setDownloadErrors] = useState<Record<string, string>>({});
  const listRef = useRef<HTMLUListElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);

  const isLocal = provider === 'sprout-local' || provider === 'Sprout Local';
  const anyDownloading = Object.values(downloadStates).some((s) => s === 'downloading');

  const refreshDownloads = useCallback(async () => {
    if (!isLocal) return;
    try {
      const status = await ApiService.getInstance().getLocalLLMStatus();
      setDownloadStates((prev) => {
        const next = { ...prev };
        for (const m of status.models) {
          if (m.download) next[m.id] = m.download.status;
        }
        return next;
      });
      setModels((prev) =>
        prev.map((m) => {
          const updated = status.models.find((sm) => sm.id === m.id);
          return updated ? { ...m, tags: updated.present ? m.tags?.filter((t) => t !== 'not downloaded') : m.tags } : m;
        }),
      );
    } catch {
      // status polling is best-effort
    }
  }, [isLocal]);

  // Poll download state at 2s while anything is downloading.
  useEffect(() => {
    if (!anyDownloading) return;
    const interval = setInterval(refreshDownloads, 2000);
    return () => clearInterval(interval);
  }, [anyDownloading, refreshDownloads]);

  const handleDownload = useCallback(async (modelId: string) => {
    setDownloadErrors((prev) => ({ ...prev, [modelId]: '' }));
    setDownloadStates((prev) => ({ ...prev, [modelId]: 'downloading' }));
    try {
      await ApiService.getInstance().downloadLocalLLMModel(modelId);
    } catch (e) {
      setDownloadStates((prev) => ({ ...prev, [modelId]: 'failed' }));
      setDownloadErrors((prev) => ({ ...prev, [modelId]: e instanceof Error ? e.message : String(e) }));
    }
  }, []);

  const handleCancelDownload = useCallback(async (modelId: string) => {
    try {
      await ApiService.getInstance().cancelLocalLLMDownload(modelId);
    } catch {
      // cancel is best-effort; the poll will reflect real state
    }
  }, []);

  // Filter models against the search input — handy when a provider lists
  // dozens of variants (Anthropic claude-*-*, OpenRouter's full catalog).
  const visibleModels = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return models;
    return models.filter((m) => m.id.toLowerCase().includes(q) || (m.name ?? '').toLowerCase().includes(q));
  }, [models, filter]);

  // Copy + intent vary by why the modal opened.
  const isWarning = reason !== 'switch';
  const title = isWarning ? 'Model Not Available' : 'Choose a model';
  const description = isWarning ? (
    <>
      The configured model is not available for provider <strong>{provider}</strong>
      {copy('please.select.a.different.model.to')}
      continue.
    </>
  ) : (
    <>
      Select a model available on <strong>{provider}</strong>
      {copy('the.change.applies.immediately.and.is.saved')}
      session.
    </>
  );

  const fetchModels = useCallback(async () => {
    setLoading(true);
    setError(null);
    setEmptyDetail(null);
    try {
      const apiService = ApiService.getInstance();
      const response = await apiService.getProviderModels(provider);
      const normalized = normalizeModels(response.models);
      setEmptyDetail(response.detail ?? null);
      setModels(normalized);
      debugLog('[ModelSelectionModal] Fetched models:', normalized.length);
    } catch (err) {
      const errorMessage = err instanceof Error ? err.message : 'Failed to fetch available models';
      setError(errorMessage);
      debugLog('[ModelSelectionModal] Failed to fetch models:', err);
    } finally {
      setLoading(false);
    }
  }, [provider]);

  const handleSelect = useCallback(() => {
    if (selectedModel) {
      const dl = downloadStates[selectedModel];
      if (dl === 'downloading') return; // wait for completion
      onSelectModel(selectedModel);
    }
  }, [selectedModel, onSelectModel, downloadStates]);

  const handleKeyDown = useCallback(
    (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        onClose();
      }
      if (e.key === 'Enter' && selectedModel) {
        e.preventDefault();
        handleSelect();
      }
    },
    [onClose, selectedModel, handleSelect],
  );

  // Auto-preselect the first visible model when the list/filter changes.
  useEffect(() => {
    if (!loading && !error && visibleModels.length > 0 && !visibleModels.some((m) => m.id === selectedModel)) {
      setSelectedModel(visibleModels[0].id);
    }
  }, [loading, error, visibleModels, selectedModel]);

  // A download finishing while its model is selected → select it (the
  // user's intent was "get this model and use it"). Fetching a fresh model
  // list lets the backend drop the "not downloaded" tag.
  useEffect(() => {
    for (const [id, state] of Object.entries(downloadStates)) {
      if (state === 'completed') {
        if (id === selectedModel) {
          onSelectModel(id);
        }
        fetchModels();
        return;
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [downloadStates]);

  useEffect(() => {
    document.addEventListener('keydown', handleKeyDown);
    // Lock scroll while modal is open
    document.body.style.overflow = 'hidden';

    // Auto-focus the search input on mount — typing immediately filters,
    // which is the fastest path for providers with many models.
    const timer = setTimeout(() => {
      searchRef.current?.focus();
    }, 60);

    return () => {
      document.removeEventListener('keydown', handleKeyDown);
      document.body.style.overflow = '';
      clearTimeout(timer);
    };
  }, [handleKeyDown]);

  useEffect(() => {
    fetchModels();
  }, [fetchModels]);

  return (
    <div
      className={`model-selection-overlay${isWarning ? '' : ' model-selection-overlay--switch'}`}
      role="dialog"
      aria-modal="true"
      aria-label={isWarning ? 'Model selection required' : 'Choose a model'}
      data-testid="model-picker"
    >
      <div
        className={`model-selection-card${isWarning ? '' : ' model-selection-card--switch'}`}
        onClick={(e) => e.stopPropagation()}
      >
        {/* Accent bar — warning yellow for the recovery case, brand blue
         * for the proactive-switch case so the modal doesn't read as
         * alarming when the user opened it themselves. */}
        <div className="model-selection-accent-bar" />

        {/* Header */}
        <div className="model-selection-header">
          <span className="model-selection-icon">{isWarning ? <AlertTriangle size={16} /> : <Star size={16} />}</span>
          <h2 className="model-selection-title">{title}</h2>
        </div>

        {/* Body */}
        <div className="model-selection-body">
          <div className="model-selection-message">{description}</div>

          {loading && <div className="model-selection-loading">{copy('loading.available.models')}</div>}

          {error && <div className="model-selection-error">{error}</div>}

          {!loading && !error && models.length === 0 && (
            <div className="model-selection-empty">{emptyDetail ?? 'No models available for this provider.'}</div>
          )}

          {!loading && !error && isLocal && Object.entries(downloadErrors).some(([, e]) => e) && (
            <div className="model-selection-error" role="alert">
              {Object.entries(downloadErrors)
                .filter(([, e]) => e)
                .map(([id, e]) => (
                  <div key={id}>
                    {id}: {e}
                  </div>
                ))}
            </div>
          )}

          {!loading && !error && models.length > 0 && (
            <>
              <input
                ref={searchRef}
                type="text"
                className="model-selection-search"
                placeholder={copy('filter.models.2')}
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
                aria-label={copy('filter.models')}
              />
              {visibleModels.length === 0 && (
                <div className="model-selection-empty">No models match &quot;{filter}&quot;.</div>
              )}
              {visibleModels.length > 0 && (
                <div className="model-selection-list-wrapper">
                  <ul
                    ref={listRef}
                    className="model-selection-list"
                    role="listbox"
                    aria-label={copy('available.models')}
                  >
                    {visibleModels.map((model) => {
                      const recommended = model.recommended_roles ?? [];
                      const eligible = model.eligible_roles ?? [];
                      const warnings = model.warnings ?? [];
                      const recommendedRole = recommended.includes('primary') ? 'primary' : recommended[0];
                      const notDownloaded = model.tags?.includes('not downloaded') ?? false;
                      const dlState = downloadStates[model.id];
                      const downloading = dlState === 'downloading';
                      return (
                        <li key={model.id}>
                          <button
                            type="button"
                            className={`model-selection-item ${
                              selectedModel === model.id ? 'model-selection-item--selected' : ''
                            }`}
                            onClick={() => setSelectedModel(model.id)}
                            onKeyDown={(e) => {
                              if (e.key === 'Enter') {
                                e.preventDefault();
                                handleSelect();
                              }
                            }}
                            aria-selected={selectedModel === model.id}
                            role="option"
                            data-testid="model-picker-option"
                          >
                            <span className="model-selection-item-text">
                              {model.id}
                              {notDownloaded && !downloading && (
                                <span
                                  className="model-selection-badge model-selection-badge--notdl"
                                  title={copy('not.downloaded.yet')}
                                >
                                  not downloaded
                                </span>
                              )}
                            </span>
                            {recommendedRole && (
                              <span
                                className="model-selection-badge model-selection-badge--recommended"
                                title={`Recommended for ${recommended.join(', ')} — passed the capability probe`}
                              >
                                <Star size={10} fill="currentColor" /> {recommendedRole}
                              </span>
                            )}
                            {!recommendedRole && eligible.length > 0 && (
                              <span
                                className="model-selection-badge model-selection-badge--eligible"
                                title={`Eligible for ${eligible.join(', ')} (not yet probe-verified)`}
                              >
                                eligible
                              </span>
                            )}
                            {warnings.length > 0 && (
                              <span
                                className="model-selection-badge model-selection-badge--warning"
                                title={warnings.join('; ')}
                                aria-label={`Warning: ${warnings.join('; ')}`}
                              >
                                <AlertTriangle size={10} />
                              </span>
                            )}
                            {isLocal && notDownloaded && dlState !== 'completed' && (
                              <span
                                role="button"
                                tabIndex={0}
                                className="model-selection-download-btn"
                                data-testid="model-picker-download"
                                title={
                                  downloading
                                    ? 'Downloading — click to cancel'
                                    : `Download ${model.id} (one-time, multi-GB)`
                                }
                                onClick={(e) => {
                                  e.stopPropagation();
                                  if (downloading) {
                                    handleCancelDownload(model.id);
                                  } else if (dlState !== 'downloading') {
                                    handleDownload(model.id);
                                  }
                                }}
                                onKeyDown={(e) => {
                                  if (e.key === 'Enter' || e.key === ' ') {
                                    e.preventDefault();
                                    e.stopPropagation();
                                    if (downloading) handleCancelDownload(model.id);
                                    else handleDownload(model.id);
                                  }
                                }}
                              >
                                {downloading ? (
                                  <>
                                    <Loader2 size={11} className="spin" /> cancel
                                  </>
                                ) : (
                                  <>
                                    <Download size={11} /> download
                                  </>
                                )}
                              </span>
                            )}
                            {selectedModel === model.id && (
                              <span className="model-selection-item-check" data-testid="model-picker-current">
                                <Check size={12} />
                              </span>
                            )}
                          </button>
                        </li>
                      );
                    })}
                  </ul>
                </div>
              )}
            </>
          )}
        </div>

        {/* Footer */}
        <div className="model-selection-footer">
          <button
            type="button"
            className="model-selection-btn model-selection-btn--cancel"
            onClick={onClose}
            disabled={loading}
          >
            Cancel
          </button>
          <button
            type="button"
            className="model-selection-btn model-selection-btn--select"
            onClick={handleSelect}
            disabled={!selectedModel || loading || downloadStates[selectedModel] === 'downloading'}
          >
            {downloadStates[selectedModel] === 'downloading' ? 'Downloading…' : 'Select Model'}
          </button>
        </div>
      </div>
    </div>
  );
}

export default ModelSelectionModal;
