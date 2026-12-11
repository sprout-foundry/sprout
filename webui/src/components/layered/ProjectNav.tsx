/**
 * Layer 2 of the layered layout: everything in the current project, grouped
 * by what you are doing — conversations with the agent, code, and
 * automations. Picking a tool drills into its existing panel (file tree,
 * source control, search…) with a back arrow, so the panels keep their
 * sidebar home and the list stays one level deep.
 */

import {
  ChevronLeft,
  PanelLeftClose,
  FolderTree,
  GitBranch,
  MessageSquare,
  PenSquare,
  ScrollText,
  Search,
  Settings,
  SquareTerminal,
  Zap,
  type LucideIcon,
} from 'lucide-react';
import { ContextMenu } from '@sprout/ui';
import { useState, type ReactElement, type ReactNode } from 'react';
import { showThemedConfirm, showThemedPrompt } from '../ThemedDialog';
import { copy, formatCopy } from '../../config/copy';
import type { ChatSession } from '../../services/chatSessions';

export type ProjectNavTarget = { kind: 'conversation'; id: string } | { kind: 'section'; id: string };

export interface ProjectNavConversations {
  sessions: ChatSession[];
  activeId: string | null;
  /** True while the conversation is the main view's focused tab. */
  inMain: boolean;
  onSelect: (id: string) => void;
  /** Brings the conversation into the main view. */
  onOpen: () => void;
  /** Whether a chat's agent is currently answering; overrides the list's `active_query`, which can be stale. */
  isWorking?: (id: string) => boolean;
  onCreate?: () => void;
  onRename?: (id: string, name: string) => void;
  onDelete?: (id: string) => void;
  /** Whether a chat may be deleted (a host can keep one permanent chat). */
  canDelete?: (id: string) => boolean;
  /** Empties a chat's messages; offered for a chat that can't be deleted. */
  onClear?: (id: string) => void;
  /** Past conversations to restore, beside the section title. */
  history?: ReactNode;
}

interface NavEntry {
  target: ProjectNavTarget;
  label: string;
  icon: LucideIcon;
}

interface ProjectNavProps {
  title: string;
  /** Shown in place of the title, e.g. a project switcher. */
  titleControl?: ReactNode;
  onHide?: () => void;
  hideLabel?: string;
  conversations?: ProjectNavConversations;
  /** True while a conversation fills the main view. */
  conversationInMain: boolean;
  current: ProjectNavTarget | null;
  onNavigate: (target: ProjectNavTarget) => void;
  codeEntries: NavEntry[];

  automationEntries: NavEntry[];
  footerEntries: NavEntry[];
  /** When set, the nav shows this panel instead of the list. */
  drill?: { title: string; content: ReactNode; onBack: () => void };
}

function same(a: ProjectNavTarget | null, b: ProjectNavTarget): boolean {
  return !!a && a.kind === b.kind && a.id === b.id;
}

function Section({ title, action, children }: { title: string; action?: ReactNode; children: ReactNode }) {
  return (
    <div className="project-nav-section">
      <div className="project-nav-heading">
        <span>{title}</span>
        {action}
      </div>
      {children}
    </div>
  );
}

export default function ProjectNav(props: ProjectNavProps): ReactElement {
  const { title, conversations, conversationInMain, current, onNavigate, drill } = props;
  const [menu, setMenu] = useState<{ x: number; y: number; id: string; name: string } | null>(null);
  const isPermanentMenuChat = menu !== null && !(conversations?.canDelete?.(menu.id) ?? true);
  const canDeleteMenuChat = menu && conversations?.onDelete && !isPermanentMenuChat;
  const canClearMenuChat = menu && conversations?.onClear && isPermanentMenuChat;

  const renameChat = async (id: string, name: string) => {
    setMenu(null);
    const next = await showThemedPrompt(copy('new.name.for.this.conversation'), {
      title: copy('rename.conversation'),
      defaultValue: name,
    });
    const trimmed = next?.trim();
    if (trimmed && trimmed !== name) conversations?.onRename?.(id, trimmed);
  };

  const deleteChat = async (id: string, name: string) => {
    setMenu(null);
    const ok = await showThemedConfirm(formatCopy('delete.name.and.its.messages', { name }), {
      title: copy('delete.conversation'),
      confirmLabel: copy('delete'),
      type: 'danger',
    });
    if (ok) conversations?.onDelete?.(id);
  };

  const clearChat = async (id: string, name: string) => {
    setMenu(null);
    const ok = await showThemedConfirm(formatCopy('clear.the.messages.in.name', { name }), {
      title: copy('clear.conversation'),
      confirmLabel: copy('clear'),
      type: 'danger',
    });
    if (ok) conversations?.onClear?.(id);
  };

  const hideButton = props.onHide ? (
    <button
      type="button"
      className="project-nav-back"
      onClick={props.onHide}
      title={props.hideLabel}
      aria-label={props.hideLabel}
    >
      <PanelLeftClose size={15} />
    </button>
  ) : null;

  if (drill) {
    // The open tool's siblings (Files · Search · Source control) switch in
    // one click, without going back to the list.
    const siblings = current ? props.codeEntries.filter((e) => e.target.id !== 'terminal') : undefined;
    return (
      <div className="project-nav" data-testid="project-nav">
        <div className="project-nav-drill-header">
          <button
            type="button"
            className="project-nav-back"
            onClick={drill.onBack}
            aria-label={copy('back.to.project')}
          >
            <ChevronLeft size={16} />
          </button>
          {siblings && siblings.length > 1 ? (
            <div className="project-nav-siblings" role="tablist" aria-label={drill.title}>
              {siblings.map((e) => {
                const active = same(current, e.target);
                return (
                  <button
                    key={`${e.target.kind}:${e.target.id}`}
                    type="button"
                    role="tab"
                    aria-selected={active}
                    className={`project-nav-sibling${active ? ' active' : ''}`}
                    data-testid={`project-nav-sibling-${e.target.id}`}
                    title={e.label}
                    aria-label={e.label}
                    onClick={() => !active && onNavigate(e.target)}
                  >
                    <e.icon size={15} />
                    {active && <span>{e.label}</span>}
                  </button>
                );
              })}
            </div>
          ) : (
            <span className="project-nav-drill-title">{drill.title}</span>
          )}
          {hideButton}
        </div>
        <div className="project-nav-drill-body content-pane-scroll">{drill.content}</div>
      </div>
    );
  }

  const item = (entry: NavEntry) => (
    <button
      key={`${entry.target.kind}:${entry.target.id}`}
      type="button"
      className={`project-nav-item${same(current, entry.target) ? ' active' : ''}`}
      data-testid={`project-nav-section-${entry.target.id}`}
      onClick={() => onNavigate(entry.target)}
    >
      <entry.icon size={15} />
      <span>{entry.label}</span>
    </button>
  );

  const sessions = conversations?.sessions ?? [];

  return (
    <div className="project-nav" data-testid="project-nav">
      <div className="project-nav-header">
        {props.titleControl ?? (
          <span className="project-nav-title" title={title}>
            {title}
          </span>
        )}
        {hideButton}
        {conversations?.onCreate && (
          <button
            type="button"
            className="project-nav-new"
            onClick={conversations.onCreate}
            title={copy('new.conversation')}
          >
            <PenSquare size={14} /> {copy('new')}
          </button>
        )}
      </div>
      <div className="project-nav-scroll">
        <Section title={copy('conversations')} action={conversations?.history}>
          {sessions.length === 0 && (
            // Hosts that keep a single implicit conversation list none; it
            // still exists and opens in the main view.
            <button
              type="button"
              className={`project-nav-item${conversationInMain ? ' active' : ''}`}
              data-testid="project-nav-conversation-active"
              onClick={() => onNavigate({ kind: 'conversation', id: conversations?.activeId ?? '' })}
            >
              <MessageSquare size={15} />
              <span>{copy('conversation')}</span>
            </button>
          )}
          {sessions.map((s) => (
            <button
              key={s.id}
              type="button"
              className={`project-nav-item${conversationInMain && s.id === conversations?.activeId ? ' active' : ''}`}
              data-testid={`project-nav-conversation-${s.id}`}
              onClick={() => onNavigate({ kind: 'conversation', id: s.id })}
              onContextMenu={(e) => {
                if (!conversations?.onRename && !conversations?.onDelete && !conversations?.onClear) return;
                e.preventDefault();
                setMenu({ x: e.clientX, y: e.clientY, id: s.id, name: s.name || copy('untitled') });
              }}
              title={s.name}
            >
              <MessageSquare size={15} />
              <span>{s.name || copy('untitled')}</span>
              {(conversations?.isWorking ? conversations.isWorking(s.id) : s.active_query) && (
                <span className="project-nav-running" title={copy('working')} />
              )}
            </button>
          ))}
        </Section>
        <Section title={copy('code')}>{props.codeEntries.map(item)}</Section>
        {props.automationEntries.length > 0 && (
          <Section title={copy('automations')}>{props.automationEntries.map(item)}</Section>
        )}
      </div>
      <div className="project-nav-footer">{props.footerEntries.map(item)}</div>
      <ContextMenu isOpen={menu !== null} x={menu?.x ?? 0} y={menu?.y ?? 0} onClose={() => setMenu(null)} zIndex={1500}>
        {menu && conversations?.onRename && (
          <button type="button" className="context-menu-item" onClick={() => void renameChat(menu.id, menu.name)}>
            {copy('rename')}
          </button>
        )}
        {menu && canClearMenuChat && (
          <button type="button" className="context-menu-item danger" onClick={() => void clearChat(menu.id, menu.name)}>
            {copy('clear.conversation')}
          </button>
        )}
        {menu && canDeleteMenuChat && (
          <button
            type="button"
            className="context-menu-item danger"
            onClick={() => void deleteChat(menu.id, menu.name)}
          >
            {copy('delete.conversation')}
          </button>
        )}
      </ContextMenu>
    </div>
  );
}

export const NAV_ICONS = {
  files: FolderTree,
  search: Search,
  git: GitBranch,
  automations: Zap,
  settings: Settings,
  logs: ScrollText,
  terminal: SquareTerminal,
};
