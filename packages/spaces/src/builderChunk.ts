/**
 * Builder entry point for the library build.
 *
 * The light surface a host composes when it wants chat, preview and layout
 * without the editor or the terminal. This is the documented split from the
 * views entry: `./views` reaches CodeMirror (the editor) and xterm (the
 * terminal), which is most of the views chunk. Here only the chat, agent
 * changes, file tree and preview views are reachable, so a single-file
 * embed stays light.
 */
import '../../ui/src/components/ChatPanel.css';

export {
  BuilderLayout,
  resolveBuilderArrangement,
  DEFAULT_BUILDER_ARRANGEMENT,
  DEFAULT_BUILDER_PROPS,
  BUILDER_VIEWS_BY_KIND,
  BUILDER_SLOT_ORDER,
} from '../../../webui/src/views/BuilderLayout';
export type {
  BuilderLayoutProps,
  BuilderArrangement,
  BuilderKind,
  BuilderSlot,
  BuilderViewComponent,
} from '../../../webui/src/views/BuilderLayout';

// The individual views the builder layout renders.
export { default as ChatView } from '../../../webui/src/components/ChatView';
export type { ChatProps } from '../../../webui/src/components/chat/types';
export { default as AgentChangesPanel } from '../../../webui/src/components/AgentChangesPanel';
export type { AgentChangesPanelProps, AgentChangesMode } from '../../../webui/src/components/AgentChangesPanel';
export { FileTree, PreviewPane } from '@sprout/ui';
export type { FileTreeProps, PreviewPaneProps } from '@sprout/ui';
export { PreviewPanel } from '../../../webui/src/components/PreviewPanel';
export type { PreviewPanelProps } from '../../../webui/src/components/PreviewPanel';
export { usePreviewStatus } from '../../../webui/src/hooks/usePreviewStatus';
export type { UsePreviewStatusReturn } from '../../../webui/src/hooks/usePreviewStatus';

// The chat unit the builder layout renders. The provider stack is
// deliberately NOT re-exported here: `SproutProviders` nests
// `EditorManagerProvider`, so importing the wrapper from this entry would
// pull the whole buffer/pane editor context stack into a graph meant to be
// editor-free. The builder views read the adapter/events/theme contexts,
// not the editor ones (only `SpacesEditorContext`/`AppContent` read them),
// so a host that wants the wrapper mounts `./providers` itself and wraps
// `BuilderLayout` in it; `BuilderLayout` renders bare, and the views it
// mounts find the stack they need.
export { SpacesChatProvider, useSpacesChat, useSpacesChatProps, createEmptyChatState } from '../../../webui/src/views/SpacesChatContext';
export type {
  SpacesChatProviderProps,
  SpacesChatValue,
  SpacesChatRefs,
  SpacesChatViewProps,
  SpacesChatPropsOverrides,
  SpacesChatReviewProps,
  SpacesChatDiffState,
} from '../../../webui/src/views/SpacesChatContext';
export { SpacesAgentPrompts } from '../../../webui/src/views/SpacesAgentPrompts';

import '../../../webui/src/App.css';
