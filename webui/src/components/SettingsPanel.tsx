import { ChevronRight, Search, X } from 'lucide-react';
import { useRef, useEffect, useMemo, useState } from 'react';
import './SettingsPanel.css';
import { Skeleton } from '@sprout/ui';
import type { SproutSettings } from '../services/api';
import CredentialsSettingsTab from './CredentialsSettingsTab';

// Import from settings/ subdirectory
import AdvancedSettingsTab from './settings/AdvancedSettingsTab';
import AgentBehaviorSettingsTab from './settings/AgentBehaviorSettingsTab';
import ComputerUseSettingsTab from './settings/ComputerUseSettingsTab';
import GeneralSettingsTab from './settings/GeneralSettingsTab';
import GitHubSettingsTab from './settings/GitHubSettingsTab';
import LanguageServersSettingsTab from './settings/LanguageServersSettingsTab';
import MCPSettingsTab from './settings/MCPSettingsTab';
import NotificationsSettingsTab from './settings/NotificationsSettingsTab';
import ProviderSettingsTab from './settings/ProviderSettingsTab';
import { LocalLLMSettingsTab } from './settings/LocalLLMSettingsTab';
import SecuritySettingsTab from './settings/SecuritySettingsTab';
import SkillsSettingsTab from './settings/SkillsSettingsTab';
import SubagentSettingsTab from './settings/SubagentSettingsTab';
import type {
  AgentConfigProps,
  SectionDef,
  SettingsSubsection,
  SettingsSection,
  SettingsPanelProps,
} from './settings/types';
import { SECTION_GROUPS, getSectionForSubsection, scopeToLayer } from './settings/types';
import { copy, formatCopy } from '../config/copy';
import { useHostCapabilities } from '../host';
import { useSettingsFieldRenderers } from './settings/useSettingsFieldRenderers';
import { useSettingsMutation } from './settings/useSettingsMutation';
import { useSettingsState } from './settings/useSettingsState';

// Import tab sub-components

/* ─── Component ──────────────────────────────────────────────── */

function SettingsPanel({
  settings,
  onSettingsChanged,
  onRequestProviderSetup,
  editorPreferences,
  onEditorPreferenceChanged,
  agentConfig,
}: SettingsPanelProps): JSX.Element {
  // Track settings ref for async mutation callbacks
  const { localTerminal, mcp, localModels } = useHostCapabilities();
  const settingsRef = useRef<SproutSettings | null>(settings);
  useEffect(() => {
    settingsRef.current = settings;
  }, [settings]);

  /* ─── Collapsible section state (persisted across reopens) ── */

  const STORAGE_KEY = 'sprout.settingsPanel.state.v1';
  // Subsection ids earlier versions saved, and their ids now.
  const EARLIER_SUBSECTION_IDS: Record<string, SettingsSubsection> = {
    'workspace-mcp': 'project-folder-mcp',
    'workspace-lsp': 'project-folder-lsp',
  };
  const restored = useMemo(() => {
    try {
      const raw = typeof window !== 'undefined' ? window.localStorage.getItem(STORAGE_KEY) : null;
      if (!raw) return null;
      const parsed = JSON.parse(raw) as {
        expanded?: SettingsSection[];
        activeSubsection?: SettingsSubsection | null;
      };
      return parsed;
    } catch {
      return null;
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // A subsection saved by an older build may no longer exist; fall back to
  // none rather than rendering an empty panel.
  const [activeSubsection, setActiveSubsection] = useState<SettingsSubsection | null>(() => {
    const raw = restored?.activeSubsection ?? null;
    const saved = raw ? (EARLIER_SUBSECTION_IDS[raw] ?? raw) : null;
    return saved && getSectionForSubsection(saved) ? saved : null;
  });
  const [expandedSections, setExpandedSections] = useState<Set<SettingsSection>>(
    new Set(restored?.expanded ?? ['agent']),
  );
  const [showCredentials, setShowCredentials] = useState(false);
  const [filterQuery, setFilterQuery] = useState('');
  const filterInputRef = useRef<HTMLInputElement>(null);

  // Cmd/Ctrl+K focuses the settings filter when the panel is mounted.
  // Escape clears the filter when it's focused. Both are scoped to the panel
  // to avoid stealing global shortcuts.
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === 'k') {
        // Only intercept if a settings filter input exists in the DOM.
        if (filterInputRef.current && document.body.contains(filterInputRef.current)) {
          e.preventDefault();
          filterInputRef.current.focus();
          filterInputRef.current.select();
        }
      } else if (e.key === 'Escape' && document.activeElement === filterInputRef.current) {
        setFilterQuery('');
        filterInputRef.current?.blur();
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, []);

  // Persist expanded sections + active subsection on change so reopening the
  // panel or reloading the page restores the user's last position.
  useEffect(() => {
    try {
      window.localStorage.setItem(
        STORAGE_KEY,
        JSON.stringify({
          expanded: Array.from(expandedSections),
          activeSubsection,
        }),
      );
    } catch {
      // ignore quota / privacy-mode errors
    }
  }, [expandedSections, activeSubsection]);

  const toggleSection = (sectionId: SettingsSection) => {
    setExpandedSections((prev) => {
      const next = new Set(prev);
      if (next.has(sectionId)) {
        next.delete(sectionId);
      } else {
        next.add(sectionId);
      }
      return next;
    });
  };

  // Filter sections/subsections by user query. A section is visible if its
  // label/description matches, or if any of its subsection labels match.
  // When filtering, matched sections auto-expand so results are visible.
  const normalizedQuery = filterQuery.trim().toLowerCase();
  const filteredSections = useMemo(() => {
    // Hide the subsections the host has no backend for. LSP, Computer Use,
    // Skills, and Subagents depend on process spawning or server-side state
    // that only a local backend has; MCP servers and local models have their
    // own capability flags, so a host can serve one without the other.
    const hidden = new Set<SettingsSubsection>();
    if (!localTerminal) {
      for (const id of [
        'project-folder-lsp',
        'experimental-computer-use',
        'agent-skills',
        'agent-subagents',
      ] as const) {
        hidden.add(id);
      }
    }
    if (!mcp) hidden.add('project-folder-mcp');
    if (!localModels) hidden.add('env-local-llm');

    let groups = SECTION_GROUPS;
    if (hidden.size > 0) {
      groups = SECTION_GROUPS.map((section) => ({
        ...section,
        subsections: section.subsections.filter((sub) => !hidden.has(sub.id)),
      })).filter((section) => section.subsections.length > 0);
    }

    if (!normalizedQuery) return groups;
    return groups
      .map((section) => {
        const sectionLabel = copy(section.labelKey).toLowerCase();
        const sectionDescription = copy(section.descriptionKey).toLowerCase();
        const sectionMatches =
          sectionLabel.includes(normalizedQuery) ||
          sectionDescription.includes(normalizedQuery) ||
          section.scope.toLowerCase().includes(normalizedQuery);
        const matchingSubs = section.subsections.filter((sub) =>
          copy(sub.labelKey).toLowerCase().includes(normalizedQuery),
        );
        if (sectionMatches || matchingSubs.length > 0) {
          return {
            ...section,
            subsections: matchingSubs.length > 0 ? matchingSubs : section.subsections,
          };
        }
        return null;
      })
      .filter((s): s is (typeof SECTION_GROUPS)[number] => s !== null);
  }, [normalizedQuery, localTerminal, mcp, localModels]);

  // Auto-expand any section that has matches while filtering.
  useEffect(() => {
    if (!normalizedQuery) return;
    setExpandedSections((prev) => {
      const next = new Set(prev);
      for (const section of filteredSections) {
        next.add(section.id);
      }
      return next;
    });
  }, [normalizedQuery, filteredSections]);

  const credentialsMatches = !normalizedQuery || 'credentials'.includes(normalizedQuery);

  /* ─── Custom hooks (must be called before any useEffects) ── */

  const state = useSettingsState(settings, onSettingsChanged, onRequestProviderSetup);

  /* ─── Derive effective layer from active subsection ──── */

  const activeSection = activeSubsection ? getSectionForSubsection(activeSubsection) : undefined;
  const effectiveLayer = activeSection ? scopeToLayer(activeSection.scope) : 'session';

  // Providers-consuming subsections (Providers, Subagents) trigger the
  // persona/provider-info fetches in useSettingsState.
  useEffect(() => {
    const isProvidersSubsection = activeSubsection === 'env-providers' || activeSubsection === 'agent-subagents';
    state.setProvidersSectionActive(isProvidersSubsection);
  }, [activeSubsection]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    state.setConfigViewLayer(effectiveLayer);
  }, [effectiveLayer]); // eslint-disable-line react-hooks/exhaustive-deps

  const mutations = useSettingsMutation({
    settings,
    onSettingsChanged,
    addNotification: state.addNotification,
    configViewLayer: effectiveLayer,
    api: state.api,
    setProvenanceSources: state.setProvenanceSources,
    bumpLayerFetchTick: state.bumpLayerFetchTick,
    // MCP server state
    editingServer: state.editingServer,
    setEditingServer: state.setEditingServer,
    serverName: state.serverName,
    serverType: state.serverType,
    setServerType: state.setServerType,
    serverURL: state.serverURL,
    setServerURL: state.setServerURL,
    serverHeaders: state.serverHeaders,
    setServerHeaders: state.setServerHeaders,
    setServerName: state.setServerName,
    serverCommand: state.serverCommand,
    setServerCommand: state.setServerCommand,
    serverArgs: state.serverArgs,
    setServerArgs: state.setServerArgs,
    serverEnvVars: state.serverEnvVars,
    setServerEnvVars: state.setServerEnvVars,
    newEnvKey: state.newEnvKey,
    setNewEnvKey: state.setNewEnvKey,
    newEnvValue: state.newEnvValue,
    setNewEnvValue: state.setNewEnvValue,
    // Credentials
    credentialServer: state.credentialServer,
    setCredentialServer: state.setCredentialServer,
    credentialEntries: state.credentialEntries,
    setCredentialEntries: state.setCredentialEntries,
    credentialLoading: state.credentialLoading,
    setCredentialLoading: state.setCredentialLoading,
    newCredentialKey: state.newCredentialKey,
    setNewCredentialKey: state.setNewCredentialKey,
    newCredentialValue: state.newCredentialValue,
    setNewCredentialValue: state.setNewCredentialValue,
    // Provider form
    editingProvider: state.editingProvider,
    setEditingProvider: state.setEditingProvider,
    providerName: state.providerName,
    setProviderName: state.setProviderName,
    providerApiBase: state.providerApiBase,
    setProviderApiBase: state.setProviderApiBase,
    providerModelName: state.providerModelName,
    setProviderModelName: state.setProviderModelName,
    providerContextSize: state.providerContextSize,
    setProviderContextSize: state.setProviderContextSize,
    providerEnvVar: state.providerEnvVar,
    setProviderEnvVar: state.setProviderEnvVar,
    providerApiKey: state.providerApiKey,
    setProviderApiKey: state.setProviderApiKey,
    providerSupportsVision: state.providerSupportsVision,
    setProviderSupportsVision: state.setProviderSupportsVision,
    providerVisionModel: state.providerVisionModel,
    setProviderVisionModel: state.setProviderVisionModel,
    providerBillingType: state.providerBillingType,
    setProviderBillingType: state.setProviderBillingType,
    providerModelContextSizes: state.providerModelContextSizes,
    setProviderModelContextSizes: state.setProviderModelContextSizes,
    // Refs and project folder
    settingsRef,
    creatingProjectFolderConfig: state.creatingProjectFolderConfig,
    setCreatingProjectFolderConfig: state.setCreatingProjectFolderConfig,
    setLayerData: state.setLayerData,
    refreshProviderCatalog: state.refreshSubagentProviders,
  });

  // Use field renderers hook — pass effectiveLayer for provenance/scoping
  // eslint-disable-next-line testing-library/render-result-naming-convention
  const fieldRenderers = useSettingsFieldRenderers({
    displaySettingsRef: state.displaySettingsRef,
    settings,
    textDrafts: state.textDrafts,
    setTextDrafts: state.setTextDrafts,
    textSaveTimersRef: state.textSaveTimersRef,
    updateSetting: mutations.updateSetting,
    savingKey: mutations.savingKey,
    provenanceSources: state.provenanceSources,
    configViewLayer: effectiveLayer,
  });

  // Determine which settings to display based on effective layer.
  // Merge with session settings as fallback for missing fields.
  const activeSettings: SproutSettings | null =
    effectiveLayer !== 'session' && state.layerData
      ? ({ ...settings, ...state.layerData } as SproutSettings)
      : settings;

  // Sync display ref with active settings (in useEffect to avoid render-time mutation)
  useEffect(() => {
    state.displaySettingsRef.current = activeSettings;
  }, [activeSettings]); // eslint-disable-line react-hooks/exhaustive-deps

  /* ─── Render subsection content ──────────────────────── */

  const renderSubsectionContent = (subsectionId: SettingsSubsection) => {
    if (!settings) {
      return (
        <div className="settings-skeleton" role="status" aria-label={copy('loading.settings')}>
          <div className="settings-skeleton-rows">
            {Array.from({ length: 6 }, (_, i) => (
              <div key={i} className="settings-skeleton-row">
                <div className="settings-skeleton-label">
                  <Skeleton width={`${30 + Math.floor((i * 53) % 40)}%`} height="12px" />
                </div>
                <div className="settings-skeleton-input">
                  <Skeleton width="100%" height="30px" radius="6px" />
                </div>
              </div>
            ))}
          </div>
          <span className="sr-only">{copy('loading.settings.2.2')}</span>
        </div>
      );
    }

    switch (subsectionId) {
      /* ── Agent section ─────────────────────────────── */
      case 'agent-general':
        return (
          <AgentBehaviorSettingsTab
            settings={activeSettings ?? settings}
            renderToggle={fieldRenderers.renderToggle}
            renderSelect={fieldRenderers.renderSelect}
            renderTextareaInput={fieldRenderers.renderTextareaInput}
            renderNumberInput={fieldRenderers.renderNumberInput}
          />
        );

      case 'agent-behavior':
        return (
          <SecuritySettingsTab
            settings={activeSettings ?? settings}
            renderToggle={fieldRenderers.renderToggle}
            renderSelect={fieldRenderers.renderSelect}
            updateSetting={mutations.updateSetting}
          />
        );

      case 'agent-subagents':
        return (
          <SubagentSettingsTab
            settings={activeSettings ?? settings}
            subagentProviders={state.subagentProviders}
            subagentTypes={state.subagentTypes}
            updateSetting={mutations.updateSetting}
            addNotification={state.addNotification}
            renderToggle={fieldRenderers.renderToggle}
            renderNumberInput={fieldRenderers.renderNumberInput}
            renderSelect={fieldRenderers.renderSelect}
          />
        );

      case 'agent-skills':
        return <SkillsSettingsTab settings={activeSettings ?? settings} toggleSkill={mutations.toggleSkill} />;

      /* ── Workspace section ─────────────────────────── */
      case 'project-folder-lsp':
        return (
          <LanguageServersSettingsTab settings={activeSettings ?? settings} updateSetting={mutations.updateSetting} />
        );

      case 'project-folder-mcp':
        return (
          <MCPSettingsTab
            settings={activeSettings ?? settings}
            editingServer={state.editingServer}
            serverName={state.serverName}
            serverType={state.serverType}
            serverURL={state.serverURL}
            serverHeaders={state.serverHeaders}
            serverCommand={state.serverCommand}
            serverArgs={state.serverArgs}
            serverEnvVars={state.serverEnvVars}
            newEnvKey={state.newEnvKey}
            newEnvValue={state.newEnvValue}
            credentialServer={state.credentialServer}
            credentialEntries={state.credentialEntries}
            credentialLoading={state.credentialLoading}
            newCredentialKey={state.newCredentialKey}
            newCredentialValue={state.newCredentialValue}
            savingKey={mutations.savingKey}
            setEditingServer={state.setEditingServer}
            setServerName={state.setServerName}
            setServerType={state.setServerType}
            setServerURL={state.setServerURL}
            setServerHeaders={state.setServerHeaders}
            setServerCommand={state.setServerCommand}
            setServerArgs={state.setServerArgs}
            setServerEnvVars={state.setServerEnvVars}
            setNewEnvKey={state.setNewEnvKey}
            setNewEnvValue={state.setNewEnvValue}
            setCredentialEntries={state.setCredentialEntries}
            setNewCredentialKey={state.setNewCredentialKey}
            setNewCredentialValue={state.setNewCredentialValue}
            renderToggle={fieldRenderers.renderToggle}
            renderTextInput={fieldRenderers.renderTextInput}
            resetServerForm={mutations.resetServerForm}
            handleAddServer={mutations.handleAddServer}
            handleUpdateServer={mutations.handleUpdateServer}
            handleDeleteServer={mutations.handleDeleteServer}
            handleLoadCredentials={mutations.handleLoadCredentials}
            handleSaveCredential={mutations.handleSaveCredential}
            handleDeleteCredential={mutations.handleDeleteCredential}
            handleAddCredentialEntry={mutations.handleAddCredentialEntry}
            handleCloseCredentials={mutations.handleCloseCredentials}
          />
        );

      /* ── Environment section ───────────────────────── */
      case 'env-providers':
        return (
          <ProviderSettingsTab
            settings={activeSettings ?? settings}
            onRequestProviderSetup={onRequestProviderSetup}
            availableProviders={state.subagentProviders}
            onPrimaryProviderChanged={state.refreshCurrentProviderInfo}
            updateSetting={mutations.updateSetting}
            editingProvider={state.editingProvider}
            providerName={state.providerName}
            providerApiBase={state.providerApiBase}
            providerModelName={state.providerModelName}
            providerContextSize={state.providerContextSize}
            providerEnvVar={state.providerEnvVar}
            providerApiKey={state.providerApiKey}
            providerSupportsVision={state.providerSupportsVision}
            providerVisionModel={state.providerVisionModel}
            providerBillingType={state.providerBillingType}
            providerModelContextSizes={state.providerModelContextSizes}
            loadingProviderInfo={state.loadingProviderInfo}
            currentProviderInfo={state.currentProviderInfo}
            setEditingProvider={state.setEditingProvider}
            setProviderName={state.setProviderName}
            setProviderApiBase={state.setProviderApiBase}
            setProviderModelName={state.setProviderModelName}
            setProviderContextSize={state.setProviderContextSize}
            setProviderEnvVar={state.setProviderEnvVar}
            setProviderApiKey={state.setProviderApiKey}
            setProviderSupportsVision={state.setProviderSupportsVision}
            setProviderVisionModel={state.setProviderVisionModel}
            setProviderBillingType={state.setProviderBillingType}
            setProviderModelContextSizes={state.setProviderModelContextSizes}
            resetProviderForm={mutations.resetProviderForm}
            handleAddProvider={mutations.handleAddProvider}
            handleUpdateProvider={mutations.handleUpdateProvider}
            handleDeleteProvider={mutations.handleDeleteProvider}
          />
        );

      case 'env-local-llm':
        return <LocalLLMSettingsTab />;

      case 'env-github':
        return <GitHubSettingsTab />;

      case 'env-advanced':
        return (
          <AdvancedSettingsTab
            settings={activeSettings ?? settings}
            renderNumberInput={fieldRenderers.renderNumberInput}
            renderTextInput={fieldRenderers.renderTextInput}
            renderToggle={fieldRenderers.renderToggle}
            commitReviewProviders={state.commitReviewProviders}
            updateSetting={mutations.updateSetting}
          />
        );

      /* ── Editor section ────────────────────────────── */
      case 'editor-preferences':
        return (
          <GeneralSettingsTab
            editorPreferences={editorPreferences}
            onEditorPreferenceChanged={onEditorPreferenceChanged}
          />
        );

      case 'editor-notifications':
        return <NotificationsSettingsTab renderLocalToggle={fieldRenderers.renderLocalToggle} />;

      /* ── Experimental section ──────────────────────── */
      case 'experimental-computer-use':
        return (
          <ComputerUseSettingsTab
            settings={activeSettings ?? settings}
            renderToggle={fieldRenderers.renderToggle}
            renderNumberInput={fieldRenderers.renderNumberInput}
            renderLocalToggle={fieldRenderers.renderLocalToggle}
            updateSetting={mutations.updateSetting}
          />
        );

      default:
        return null;
    }
  };

  /* ─── Main render ─────────────────────────────────────── */

  const scopeTitle: Record<SectionDef['scope'], string> = {
    session: copy('session.scoped.applies.to.this.chat.session.only'),
    project_folder: copy('project.folder.scoped.saved.in.this.project.fold'),
    global: copy('global.saved.in.config.sprout.applies.everyw'),
    runtime: copy('runtime.this.browser.session.only.not.persisted'),
  };

  return (
    <div className="settings-panel" data-testid="settings-panel">
      {/* Filter bar */}
      <div className="settings-filter" data-testid="settings-filter">
        <Search size={12} className="settings-filter-icon" aria-hidden="true" />
        <input
          ref={filterInputRef}
          type="text"
          className="settings-filter-input"
          value={filterQuery}
          onChange={(e) => setFilterQuery(e.target.value)}
          placeholder={copy('filter.settings.ctrl.k')}
          aria-label={copy('filter.settings')}
        />
        {filterQuery && (
          <button
            type="button"
            className="settings-filter-clear"
            onClick={() => setFilterQuery('')}
            title={copy('clear.filter.esc')}
            aria-label={copy('clear.filter')}
          >
            <X size={12} />
          </button>
        )}
      </div>

      {normalizedQuery && filteredSections.length === 0 && !credentialsMatches ? (
        <div className="settings-no-match">
          <Search size={16} />
          <div>
            <div>{formatCopy('no.settings.match', { query: filterQuery })}</div>
            <button type="button" className="settings-no-match-action" onClick={() => setFilterQuery('')}>
              {copy('clear.filter')}
            </button>
          </div>
        </div>
      ) : null}

      {filteredSections.map((section) => (
        <div
          key={section.id}
          className={`settings-section ${expandedSections.has(section.id) ? 'expanded' : ''}`}
          data-testid="settings-section"
        >
          {/* Section header (clickable to toggle) */}
          <button
            type="button"
            className="settings-section-header"
            onClick={() => toggleSection(section.id)}
            aria-expanded={expandedSections.has(section.id)}
          >
            <span className="settings-section-label">{copy(section.labelKey)}</span>
            <span
              className={`settings-scope-badge scope-${section.scope.replace('_', '-')}`}
              title={scopeTitle[section.scope]}
            >
              {copy(
                section.scope === 'project_folder'
                  ? 'scope.project.folder'
                  : section.scope === 'session'
                    ? 'scope.session'
                    : section.scope === 'runtime'
                      ? 'scope.runtime'
                      : 'scope.global',
              )}
            </span>
            <ChevronRight className="settings-section-chevron" size={14} />
          </button>

          {/* Expanded body */}
          {expandedSections.has(section.id) && (
            <div className="settings-section-body">
              <p className="settings-section-desc">{copy(section.descriptionKey)}</p>

              {/* Agent config selectors (Provider, Model, Persona) */}
              {section.id === 'agent' && agentConfig && (
                <div className="agent-config-body">
                  <div className="config-item">
                    <label htmlFor="provider-select">{copy('provider')}</label>
                    <select
                      id="provider-select"
                      value={agentConfig.selectedProvider}
                      onChange={(e) => agentConfig.onProviderChange(e.target.value)}
                      disabled={!agentConfig.isConnected || agentConfig.isLoadingProviders}
                      className="styled-select"
                    >
                      {agentConfig.providers.length === 0 && (
                        <option value="">
                          {agentConfig.isLoadingProviders ? copy('loading.providers') : copy('no.providers.available')}
                        </option>
                      )}
                      {agentConfig.providers.map((p) => (
                        <option key={p.id} value={p.id}>
                          {p.name}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="config-item">
                    <label htmlFor="model-select">{copy('model')}</label>
                    <select
                      id="model-select"
                      value={agentConfig.selectedModel}
                      onChange={(e) => agentConfig.onModelChange(e.target.value)}
                      disabled={!agentConfig.isConnected || agentConfig.availableModels.length === 0}
                      className="styled-select"
                    >
                      {agentConfig.availableModels.map((m) => (
                        <option key={m} value={m}>
                          {m}
                        </option>
                      ))}
                    </select>
                  </div>
                </div>
              )}

              {/* Subsection buttons */}
              <div
                className="settings-subsection-list"
                role="tablist"
                aria-label={formatCopy('sub.sections', { label: copy(section.labelKey) })}
              >
                {section.subsections.map((sub) => {
                  const isActive = activeSubsection === sub.id;
                  return (
                    <button
                      key={sub.id}
                      type="button"
                      role="tab"
                      id={`settings-subtab-${sub.id}`}
                      aria-selected={isActive}
                      aria-controls={`settings-subpanel-${sub.id}`}
                      className={`settings-subsection-btn ${isActive ? 'active' : ''}`}
                      onClick={() => setActiveSubsection(sub.id)}
                      data-testid={`settings-${sub.id}-tab`}
                    >
                      {copy(sub.labelKey)}
                    </button>
                  );
                })}
              </div>

              {/* Subsection content area */}
              <div
                className="settings-subsection-content"
                role="tabpanel"
                id={activeSubsection ? `settings-subpanel-${activeSubsection}` : undefined}
                aria-labelledby={activeSubsection ? `settings-subtab-${activeSubsection}` : undefined}
              >
                {activeSubsection &&
                  section.subsections.some((s) => s.id === activeSubsection) &&
                  renderSubsectionContent(activeSubsection)}
              </div>
            </div>
          )}
        </div>
      ))}
      {/* Credentials — separate panel per spec, not inside any section */}
      {credentialsMatches && (
        <div className="settings-credentials-link" data-testid="settings-credentials-link">
          <button
            type="button"
            className={`settings-section-header ${showCredentials ? 'expanded' : ''}`}
            onClick={() => setShowCredentials(!showCredentials)}
            aria-expanded={showCredentials}
          >
            <span className="settings-section-label">{copy('credentials')}</span>
            <span className="settings-scope-badge scope-global" title={scopeTitle.global}>
              {copy('scope.global')}
            </span>
            <ChevronRight className="settings-section-chevron" size={14} />
          </button>
          {showCredentials && (
            <div className="settings-section-body">
              <CredentialsSettingsTab />
            </div>
          )}
        </div>
      )}

      {fieldRenderers.renderSaving()}
    </div>
  );
}

export default SettingsPanel;
