import type { ElementType } from 'react';
import AgentChangesPanel from '../components/AgentChangesPanel';
import ChatView from '../components/ChatView';
import { PreviewPanel } from '../components/PreviewPanel';
import { FileTree, PreviewPane } from '@sprout/ui';
import './ViewsLayout.css';

/**
 * A light arrangement for the `builder` entry point: chat, agent changes,
 * the file tree and preview only. It binds no editor, terminal, git,
 * search or command palette, so the builder graph stays free of CodeMirror
 * and xterm. A host that wants any of those imports `./views` instead.
 */

export type BuilderSlot = 'left' | 'center' | 'right' | 'overlay';

export const BUILDER_SLOT_ORDER: readonly BuilderSlot[] = ['left', 'center', 'right', 'overlay'];

export type BuilderKind = 'chat' | 'changes' | 'fileTree' | 'previewPane' | 'previewPanel';

export interface BuilderArrangement {
  left?: BuilderKind[];
  center?: BuilderKind[];
  right?: BuilderKind[];
  overlay?: BuilderKind[];
}

export type BuilderViewComponent = ElementType;

export const DEFAULT_BUILDER_ARRANGEMENT: BuilderArrangement = {
  left: ['fileTree'],
  center: ['chat'],
  right: ['changes'],
  overlay: ['previewPanel'],
};

export const BUILDER_VIEWS_BY_KIND: Record<BuilderKind, BuilderViewComponent> = {
  chat: ChatView,
  changes: AgentChangesPanel,
  fileTree: FileTree,
  previewPane: PreviewPane,
  previewPanel: PreviewPanel,
};

/**
 * The per-kind props the builder surface carries when a host passes none of
 * its own: the changes panel in its plain-language `'builder'` mode (the
 * developer diff/revert surface is the `./views` default, not this entry),
 * and the preview panel open (its `open` gate renders nothing when unset,
 * so an overlay slot with no props would stay permanently empty). Host
 * props win: `BuilderLayout` merges these under `props[kind]`.
 */
export const DEFAULT_BUILDER_PROPS: Partial<Record<BuilderKind, object>> = {
  changes: { mode: 'builder' },
  previewPanel: { open: true, onClose: () => undefined },
};

export function resolveBuilderArrangement(supplied?: BuilderArrangement): BuilderArrangement {
  const resolved: BuilderArrangement = {};
  for (const slot of BUILDER_SLOT_ORDER) {
    if (!supplied || supplied[slot] === undefined) {
      resolved[slot] = [...(DEFAULT_BUILDER_ARRANGEMENT[slot] ?? [])];
      continue;
    }
    const provided = supplied[slot];
    for (const kind of provided) {
      if (!(kind in BUILDER_VIEWS_BY_KIND)) {
        throw new TypeError(
          `Unknown builder view kind "${kind}" in slot "${slot}". Valid kinds: ${Object.keys(BUILDER_VIEWS_BY_KIND).join(', ')}`,
        );
      }
    }
    resolved[slot] = [...provided];
  }
  return resolved;
}

export interface BuilderLayoutProps {
  arrangement?: BuilderArrangement;
  props?: Partial<Record<BuilderKind, object>>;
  className?: string;
  components?: Partial<Record<BuilderKind, BuilderViewComponent>>;
}

export function BuilderLayout({ arrangement, props, className, components }: BuilderLayoutProps): JSX.Element {
  const resolved = resolveBuilderArrangement(arrangement);
  // Default per-kind props sit under the host's: a host that passes its own
  // `previewPanel` (e.g. `open: false`) replaces the default wholesale,
  // while a host that passes nothing still gets an open panel and builder
  // changes. The merge is per kind, not per prop key, matching `props`.
  const mergedProps: Partial<Record<BuilderKind, object>> = {};
  for (const kind of Object.keys(DEFAULT_BUILDER_PROPS) as BuilderKind[]) {
    mergedProps[kind] = props?.[kind] ?? DEFAULT_BUILDER_PROPS[kind];
  }
  const rootClass = className ? `sprout-views-layout ${className}` : 'sprout-views-layout';
  return (
    <div className={rootClass} data-testid="builder-layout">
      {BUILDER_SLOT_ORDER.map((slot) => (
        <div key={slot} data-slot={slot} className="sprout-views-layout__slot" data-testid={`builder-slot-${slot}`}>
          {(resolved[slot] ?? []).map((kind) => {
            const View = components?.[kind] ?? BUILDER_VIEWS_BY_KIND[kind];
            return <View key={kind} {...(mergedProps[kind] ?? props?.[kind] ?? {})} />;
          })}
        </div>
      ))}
    </div>
  );
}

export default BuilderLayout;
