import type { SproutSettings, ProviderOption, ApiService } from '../../services/api';

/**
 * Shared context passed to domain-specific mutation hooks.
 * Contains common services and state needed by all mutation operations.
 */
export interface MutationContext {
  /** API service instance */
  api: ReturnType<typeof ApiService.getInstance>;
  /** Reference to current settings (kept up-to-date by useSettingsState) */
  settingsRef: React.MutableRefObject<SproutSettings | null>;
  /** Callback to notify parent component of settings changes */
  onSettingsChanged: (settings: SproutSettings) => void;
  /** Function to show toast notifications */
  addNotification: (type: 'success' | 'error' | 'info', title: string, message: string, duration?: number) => string;
  /** Current settings layer ('session' | 'project_folder' | 'global') */
  configViewLayer: 'session' | 'project_folder' | 'global';
  /** Callback to update provenance sources (for session layer) */
  setProvenanceSources: (v: Record<string, string>) => void;
  /** Setter for savingKey (to update loading indicators) */
  setSavingKey: (key: string | null) => void;
  /** Refresh the provider catalog. Called by provider CRUD mutations so
   *  newly added/updated/deleted custom providers appear immediately in
   *  the ProviderSettingsTab and SubagentSettingsTab dropdowns. */
  refreshProviderCatalog?: () => void;
}

/**
 * Legacy flat tab IDs — removed. useSettingsState keys its fetch effects off
 * the config layer, a layerFetchTick (re-fetch after non-session saves), and
 * a providersSectionActive flag set by the panel when a providers-consuming
 * subsection renders. Add per-subsection data needs as explicit hooks there
 * rather than reviving flat tab ids.
 */

export interface EditorPreferences {
  autoSaveEnabled: boolean;
  whitespaceRenderingMode: 'none' | 'boundary' | 'all';
  formatOnSaveEnabled?: boolean;
  inlayHintsEnabled?: boolean;
  codeLensEnabled?: boolean;
}

/** Props for rendering provider/model selectors inside a section body */
export interface AgentConfigProps {
  selectedProvider: string;
  selectedModel: string;
  providers: Array<{ id: string; name: string }>;
  availableModels: string[];
  isLoadingProviders: boolean;
  isConnected: boolean;
  onProviderChange: (val: string) => void;
  onModelChange: (val: string) => void;
}

export interface SettingsPanelProps {
  settings: SproutSettings | null;
  onSettingsChanged: (settings: SproutSettings) => void;
  /** Callback to open the provider setup/onboarding dialog */
  onRequestProviderSetup?: () => void;
  editorPreferences?: EditorPreferences | null;
  onEditorPreferenceChanged?: (key: string, value: unknown) => void;
  /** Provider/model data for the Agent section */
  agentConfig?: AgentConfigProps | null;
}

/* ─── Hierarchical section model (SP-017) ──────────────────── */

export type SettingsSection = 'agent' | 'project_folder' | 'environment' | 'editor' | 'experimental';

export type SettingsSubsection =
  // Agent (session scope)
  | 'agent-general'
  | 'agent-behavior'
  | 'agent-subagents'
  | 'agent-skills'
  // Project folder (project folder scope)
  | 'project-folder-mcp'
  | 'project-folder-lsp'
  // Environment (global scope)
  | 'env-providers'
  | 'env-local-llm'
  | 'env-github'
  | 'env-advanced'
  // Editor
  | 'editor-preferences'
  | 'editor-notifications'
  // Experimental (global scope)
  | 'experimental-computer-use';

export interface SectionDef {
  id: SettingsSection;
  labelKey: import('../../config/copy').CopyKey;
  scope: 'session' | 'project_folder' | 'global' | 'runtime';
  descriptionKey: import('../../config/copy').CopyKey;
  subsections: { id: SettingsSubsection; labelKey: import('../../config/copy').CopyKey }[];
}

export const SECTION_GROUPS: SectionDef[] = [
  {
    id: 'agent',
    labelKey: 'section.agent',
    scope: 'session',
    descriptionKey: 'how.the.agent.behaves.this.session',
    subsections: [
      { id: 'agent-general', labelKey: 'general' },
      { id: 'agent-behavior', labelKey: 'subsection.security' },
      { id: 'agent-subagents', labelKey: 'subsection.subagents' },
      { id: 'agent-skills', labelKey: 'subsection.skills' },
    ],
  },
  {
    id: 'project_folder',
    labelKey: 'project.folder',
    scope: 'project_folder',
    descriptionKey: 'settings.for.this.project.directory',
    subsections: [
      { id: 'project-folder-mcp', labelKey: 'mcp.servers' },
      { id: 'project-folder-lsp', labelKey: 'language.servers' },
    ],
  },
  {
    id: 'environment',
    labelKey: 'section.environment',
    scope: 'global',
    descriptionKey: 'global.infrastructure.config.config.sprout',
    subsections: [
      { id: 'env-providers', labelKey: 'subsection.providers' },
      { id: 'env-local-llm', labelKey: 'local.llm' },
      { id: 'env-github', labelKey: 'subsection.github' },
      { id: 'env-advanced', labelKey: 'subsection.advanced' },
    ],
  },
  {
    id: 'editor',
    labelKey: 'editor',
    scope: 'runtime',
    descriptionKey: 'editor.display.preferences.this.session.only',
    subsections: [
      { id: 'editor-preferences', labelKey: 'subsection.display' },
      { id: 'editor-notifications', labelKey: 'subsection.notifications' },
    ],
  },
  {
    id: 'experimental',
    labelKey: 'section.experimental',
    scope: 'global',
    descriptionKey: 'preview.features.use.at.your.own.risk',
    subsections: [{ id: 'experimental-computer-use', labelKey: 'computer.use' }],
  },
];

/** Map a subsection ID to its parent section. */
export function getSectionForSubsection(subsectionId: SettingsSubsection): SectionDef | undefined {
  return SECTION_GROUPS.find((s) => s.subsections.some((sub) => sub.id === subsectionId));
}

/** Derive configViewLayer from a section scope. */
export function scopeToLayer(scope: SectionDef['scope']): 'session' | 'project_folder' | 'global' {
  if (scope === 'session' || scope === 'runtime') return 'session';
  if (scope === 'project_folder') return 'project_folder';
  return 'global';
}

export type { SproutSettings, ProviderOption };
