/**
 * Theme Import System
 *
 * Import infrastructure for standard theme formats (TextMate .tmTheme and
 * VSCode color-theme.json) into the sprout webui's custom theme system.
 * Converts an imported theme's UI colors into a `ThemePack`. Token color
 * rules become editor `HighlightStyle` instances in `highlightStyle.ts`
 * (loaded lazily by the editor graph, not by the theme stack).
 */
import type { ThemePack, ThemeMode } from './themePacks';

// ============================================================================
// Type Definitions — TextMate Theme Format (.tmTheme)
// ============================================================================

/**
 * TextMate theme setting for a specific scope or global editor settings.
 */
export interface TMThemeSetting {
  fontStyle?: string;
  foreground?: string;
  background?: string;
}

/**
 * Individual token color rule in a TextMate theme.
 */
export interface TMThemeToken {
  name?: string;
  scope: string;
  settings: TMThemeSetting;
}

/**
 * Global editor settings in a TextMate theme (the first entry in `settings[]`
 * that has no `scope` field).
 */
export interface TMThemeGlobalSettings extends TMThemeSetting {
  background?: string;
  foreground?: string;
  caret?: string;
  selection?: string;
  lineHighlight?: string;
  invisibles?: string;
  findHighlight?: string;
  findHighlightForeground?: string;
}

/**
 * Complete parsed TextMate theme (XML plist → JSON).
 */
export interface TMTheme {
  name: string;
  settings: Array<TMThemeSetting | TMThemeToken>;
  uuid?: string;
  semanticClass?: string;
  author?: string;
}

// ============================================================================
// Type Definitions — VSCode Color Theme Format (color-theme.json)
// ============================================================================

/**
 * A single token color rule in a VSCode theme.
 */
export interface VSCodeTokenColor {
  name?: string;
  scope?: string;
  settings: {
    foreground?: string;
    background?: string;
    fontStyle?: string;
  };
}

/**
 * Complete VSCode color-theme.json file.
 */
export interface VSCodeTheme {
  name: string;
  type?: 'dark' | 'light' | 'hc' | 'hcLight';
  tokenColors: VSCodeTokenColor[];
  colors?: Record<string, string>;
  semanticTokenColors?: Record<string, { foreground?: string; fontStyle?: string } | string>;
}

// ============================================================================
// Import Result Type
// ============================================================================

export interface ImportResult {
  success: boolean;
  themePack?: ThemePack;
  warnings?: string[];
}


// ============================================================================
// Theme Importer
// ============================================================================

/**
 * Converts standard editor theme formats (VSCode, TextMate) into
 * sprout `ThemePack` objects.
 */
export class ThemeImporter {
  /**
   * Maps VSCode `colors` keys to sprout CSS custom property names.
   */
  private readonly vscodeColorMap: Record<string, string> = {
    // CodeMirror editor core
    'editor.background': '--cm-bg',
    'editor.foreground': '--cm-fg',
    'editorLineNumber.foreground': '--cm-gutter-fg',
    'editorLineNumber.activeForeground': '--cm-gutter-fg-active',
    'editorCursor.foreground': '--cm-cursor',
    'editor.selectionBackground': '--cm-selection',
    'editor.lineHighlightBackground': '--cm-active-line',
    'editorGutter.background': '--cm-gutter-bg',
    'editor.lineHighlightBorder': '--cm-active-line-gutter',
    'editorCursor.background': '--cm-cursor',

    // App chrome
    'sideBar.background': '--sidebar-bg',
    'sideBar.foreground': '--text-primary',
    'sideBar.border': '--border-default',
    'sideBarSectionHeader.background': '--sidebar-header-bg',
    'activityBar.background': '--bg-secondary',
    'activityBar.foreground': '--text-primary',
    'activityBar.activeBorder': '--accent-primary',
    'titleBar.activeBackground': '--bg-primary',
    'statusBar.background': '--bg-secondary',
    'statusBar.foreground': '--text-secondary',

    // Tabs / toolbar
    'tab.activeBackground': '--toolbar-bg',
    'tab.activeForeground': '--text-primary',
    'tab.inactiveBackground': '--bg-secondary',
    'tab.inactiveForeground': '--text-secondary',
    'tab.activeBorder': '--accent-primary',

    // Input
    'input.background': '--input-bg',
    'input.foreground': '--input-fg',
    'input.border': '--border-default',

    // Focus / borders
    focusBorder: '--border-focus',

    // Lists
    'list.hoverBackground': '--sidebar-nav-btn-hover-bg',
    'list.activeSelectionBackground': '--sidebar-select-bg',
    'list.focusBackground': '--sidebar-select-bg',

    // Editor widgets
    'editorWidget.background': '--bg-elevated',
    'editorWidget.border': '--border-default',

    // Accents
    'badge.background': '--accent-primary',
    'badge.foreground': '--bg-primary',
  };

  /**
   * Determines if a hex color is light or dark by relative luminance.
   */
  private isLightColor(hex: string): boolean {
    const cleaned = hex.replace('#', '');
    const r = parseInt(cleaned.substring(0, 2), 16);
    const g = parseInt(cleaned.substring(2, 4), 16);
    const b = parseInt(cleaned.substring(4, 6), 16);
    return (0.299 * r + 0.587 * g + 0.114 * b) / 255 > 0.5;
  }

  /**
   * Detects whether a theme is dark or light based on its background color.
   */
  private detectMode(bgColor: string | undefined): ThemeMode {
    if (!bgColor) return 'dark';
    return this.isLightColor(bgColor) ? 'light' : 'dark';
  }

  /**
   * Maps VSCode `colors` object to sprout CSS custom properties.
   * Unmapped keys are silently ignored.
   */
  mapUIColors(colors: Record<string, string>): Record<string, string> {
    const vars: Record<string, string> = {};
    for (const [vscodeKey, value] of Object.entries(colors)) {
      const sproutKey = this.vscodeColorMap[vscodeKey];
      if (sproutKey && value) {
        vars[sproutKey] = value;
      }
    }
    return vars;
  }

  /**
   * Imports a VSCode color theme into a sprout `ThemePack`.
   *
   * @param theme - Parsed VSCode color-theme.json object
   * @returns `ImportResult` with the theme pack
   */
  importVSCodeTheme(theme: VSCodeTheme): ImportResult {
    const warnings: string[] = [];
    const id = `imported-${theme.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`;
    const bgColor = theme.colors?.['editor.background'] || theme.colors?.['sideBar.background'];
    const mode = this.detectMode(bgColor);

    // Map UI colors
    const cssVars = this.mapUIColors(theme.colors || {});

    // Warn if critical colors are missing
    if (!cssVars['--cm-cursor']) {
      warnings.push('No cursor color defined — using default');
      cssVars['--cm-cursor'] = mode === 'dark' ? '#f8f8f2' : '#526999';
    }
    if (!cssVars['--cm-bg']) warnings.push('No editor background defined');

    const themePack: ThemePack = {
      id,
      name: theme.name,
      mode,
      description: `Imported VSCode theme: ${theme.name}`,
      editorSyntaxStyle: mode === 'dark' ? 'one-dark' : 'default',
      variables: cssVars,
    };

    return { success: true, themePack, warnings };
  }

  /**
   * Imports a TextMate theme into a sprout `ThemePack`.
   *
   * TextMate themes typically only provide editor UI colors (background,
   * foreground, cursor, selection) and syntax token colors. UI chrome colors
   * (sidebar, toolbar, tabs) are NOT available and fall back to defaults.
   *
   * @param theme - Parsed TextMate theme (XML plist → JSON)
   * @returns `ImportResult` with the theme pack and optional highlight style
   */
  importTMTheme(theme: TMTheme): ImportResult {
    const warnings: string[] = [];
    const id = `imported-tm-${theme.name.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`;

    // Separate global settings (first entry, no `scope`) from token rules.
    let globalSettings: Partial<TMThemeGlobalSettings> = {};

    for (const entry of theme.settings) {
      if (!('scope' in entry && entry.scope)) {
        globalSettings = { ...globalSettings, ...entry };
      }
    }

    const mode = this.detectMode(globalSettings.background);

    // Map TextMate global settings to sprout CSS vars
    const tmColorMap: Record<string, string> = {};
    if (globalSettings.background) tmColorMap['--cm-bg'] = globalSettings.background;
    if (globalSettings.foreground) tmColorMap['--cm-fg'] = globalSettings.foreground;
    if (globalSettings.caret) tmColorMap['--cm-cursor'] = globalSettings.caret;
    if (globalSettings.selection) tmColorMap['--cm-selection'] = globalSettings.selection;
    if (globalSettings.lineHighlight) tmColorMap['--cm-active-line'] = globalSettings.lineHighlight;

    if (!tmColorMap['--cm-cursor']) {
      warnings.push('No caret/cursor color defined — using default');
      tmColorMap['--cm-cursor'] = mode === 'dark' ? '#f8f8f2' : '#526999';
    }

    const themePack: ThemePack = {
      id,
      name: theme.name,
      mode,
      description: `Imported TextMate theme: ${theme.name}`,
      editorSyntaxStyle: mode === 'dark' ? 'one-dark' : 'default',
      variables: tmColorMap,
    };

    return { success: true, themePack, warnings };
  }
}
