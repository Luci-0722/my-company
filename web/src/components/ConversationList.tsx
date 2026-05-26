import { useMemo, useState } from 'react';
import type { Conversation, WorkspaceOption } from '../types/events';

type Props = {
  conversations: Conversation[];
  workspaceOptions: WorkspaceOption[];
  activeId: string | null;
  onCreate: () => void;
  onSelect: (id: string) => void;
  onDelete: (id: string) => void;
  onOpenSettings: () => void;
  appVersion: string;
};

type ConversationGroup = {
  workspacePath: string;
  projectName: string;
  conversations: Conversation[];
};

const COLLAPSED_LIMIT = 5;

function projectNameFromPath(workspacePath: string) {
  const cleaned = workspacePath.trim().replace(/[\\/]+$/, '');
  if (!cleaned) {
    return '未命名项目';
  }
  const parts = cleaned.split(/[\\/]+/);
  return parts[parts.length - 1] || cleaned;
}

function relativeTime(value: string) {
  const timestamp = new Date(value).getTime();
  if (!Number.isFinite(timestamp)) {
    return '';
  }
  const diffMs = Math.max(0, Date.now() - timestamp);
  const minute = 60 * 1000;
  const hour = 60 * minute;
  const day = 24 * hour;
  const week = 7 * day;
  const month = 30 * day;

  if (diffMs < minute) {
    return '刚刚';
  }
  if (diffMs < hour) {
    return `${Math.floor(diffMs / minute)} 分`;
  }
  if (diffMs < day) {
    return `${Math.floor(diffMs / hour)} 小时`;
  }
  if (diffMs < week) {
    return `${Math.floor(diffMs / day)} 天`;
  }
  if (diffMs < month) {
    return `${Math.floor(diffMs / week)} 周`;
  }
  return `${Math.floor(diffMs / month)} 个月`;
}

function conversationTeamName(conversation: Conversation) {
  return conversation.team?.name?.trim() || conversation.team?.id || '未指定团队';
}

function conversationInitial(conversation: Conversation) {
  const title = conversation.title.trim();
  const teamName = conversationTeamName(conversation);
  return (title || teamName || '员').slice(0, 1).toUpperCase();
}

function conversationStatus(conversation: Conversation) {
  const timestamp = new Date(conversation.updatedAt).getTime();
  if (!Number.isFinite(timestamp)) {
    return '待命';
  }
  const diffMs = Math.max(0, Date.now() - timestamp);
  if (diffMs < 24 * 60 * 60 * 1000) {
    return '在线';
  }
  if (diffMs < 7 * 24 * 60 * 60 * 1000) {
    return '待命';
  }
  return '离线';
}

function groupConversations(conversations: Conversation[], workspaceOptions: WorkspaceOption[]): ConversationGroup[] {
  const groups = new Map<string, ConversationGroup>();
  for (const workspace of workspaceOptions) {
    const workspacePath = workspace.path || '';
    groups.set(workspacePath, {
      workspacePath,
      projectName: projectNameFromPath(workspacePath),
      conversations: [],
    });
  }
  for (const conversation of conversations) {
    const workspacePath = conversation.workspacePath || '';
    const existing = groups.get(workspacePath);
    if (existing) {
      existing.conversations.push(conversation);
      continue;
    }
    groups.set(workspacePath, {
      workspacePath,
      projectName: projectNameFromPath(workspacePath),
      conversations: [conversation],
    });
  }
  return [...groups.values()];
}

function visibleConversations(group: ConversationGroup, expanded: boolean, collapsed: boolean, activeId: string | null) {
  if (collapsed) {
    return [];
  }
  if (expanded || group.conversations.length <= COLLAPSED_LIMIT) {
    return group.conversations;
  }
  const visible = group.conversations.slice(0, COLLAPSED_LIMIT);
  const active = group.conversations.find((conversation) => conversation.id === activeId);
  if (active && !visible.some((conversation) => conversation.id === active.id)) {
    return [...visible.slice(0, COLLAPSED_LIMIT - 1), active];
  }
  return visible;
}

function FolderIcon() {
  return (
    <svg className="project-icon" viewBox="0 0 20 20" aria-hidden="true">
      <path d="M2.5 5.5h5.2l1.5 1.8h8.3v1.9H2.5V5.5Z" />
      <path d="M2.5 7.6h15l-1.1 7.2H3.6L2.5 7.6Z" />
    </svg>
  );
}

function NavIcon({ kind }: { kind: 'new' | 'settings' }) {
  const paths = {
    new: <path d="M5 15.5 15.6 4.9l-.5-.5a2.1 2.1 0 0 0-3 0L4.5 12v3.5H8l7.6-7.6" />,
    settings: <><path d="M7 4h6l.8 2 2 .8v6.4l-2 .8-.8 2H7l-.8-2-2-.8V6.8l2-.8L7 4Z" /><circle cx="10" cy="10" r="2" /></>,
  }[kind];
  return (
    <svg className="nav-icon" viewBox="0 0 20 20" aria-hidden="true">
      {paths}
    </svg>
  );
}

export function ConversationList({
  conversations,
  workspaceOptions,
  activeId,
  onCreate,
  onSelect,
  onDelete,
  onOpenSettings,
  appVersion,
}: Props) {
  const groupedConversations = useMemo(() => groupConversations(conversations, workspaceOptions), [conversations, workspaceOptions]);
  const [expandedProjects, setExpandedProjects] = useState<Set<string>>(() => new Set());
  const [collapsedProjects, setCollapsedProjects] = useState<Set<string>>(() => new Set());

  function toggleProjectExpanded(workspacePath: string) {
    setExpandedProjects((current) => {
      const next = new Set(current);
      if (next.has(workspacePath)) {
        next.delete(workspacePath);
      } else {
        next.add(workspacePath);
      }
      return next;
    });
  }

  function toggleProjectCollapsed(workspacePath: string) {
    setCollapsedProjects((current) => {
      const next = new Set(current);
      if (next.has(workspacePath)) {
        next.delete(workspacePath);
      } else {
        next.add(workspacePath);
      }
      return next;
    });
  }

  return (
    <aside className="sidebar">
      <nav className="sidebar-nav" aria-label="主要导航">
        <button className="sidebar-nav-item primary" type="button" onClick={onCreate}>
          <NavIcon kind="new" />
          <span>新任务</span>
        </button>
      </nav>
      <div className="conversation-list">
        <div className="conversation-section-title">任务列表</div>
        {groupedConversations.map((group) => {
          const expanded = expandedProjects.has(group.workspacePath);
          const collapsed = collapsedProjects.has(group.workspacePath);
          const visible = visibleConversations(group, expanded, collapsed, activeId);
          const hiddenCount = group.conversations.length - visible.length;
          return (
            <section className="project-group" key={group.workspacePath || 'default-workspace'}>
              <button className={collapsed ? 'project-heading collapsed' : expanded ? 'project-heading expanded' : 'project-heading'} title={group.workspacePath} type="button" onClick={() => toggleProjectCollapsed(group.workspacePath)}>
                <FolderIcon />
                <span>{group.projectName}</span>
              </button>
              {!collapsed && (
              <div className="project-conversations">
                {visible.map((conversation) => (
                  <div className={conversation.id === activeId ? 'conversation-row active' : 'conversation-row'} key={conversation.id}>
                    <button className="conversation" type="button" onClick={() => onSelect(conversation.id)}>
                      <span className="conversation-avatar" aria-hidden="true">
                        <span>{conversationInitial(conversation)}</span>
                      </span>
                      <span className="conversation-title">{conversation.title}</span>
                      <time dateTime={conversation.updatedAt}>{relativeTime(conversation.updatedAt)}</time>
                      <span className="conversation-team" title={`团队：${conversationTeamName(conversation)}`}>{conversationTeamName(conversation)}</span>
                      <span className={`conversation-presence ${conversationStatus(conversation)}`}>{conversationStatus(conversation)}</span>
                    </button>
                    <button
                      className="conversation-delete"
                      type="button"
                      onClick={() => onDelete(conversation.id)}
                      title="删除会话"
                      aria-label={`删除会话 ${conversation.title}`}
                    >
                      ×
                    </button>
                  </div>
                ))}
                {group.conversations.length === 0 && <div className="project-empty">暂无对话</div>}
              </div>
              )}
              {group.conversations.length > COLLAPSED_LIMIT && !collapsed && (
                <button className="project-toggle" type="button" onClick={() => toggleProjectExpanded(group.workspacePath)}>
                  {expanded ? '收起' : hiddenCount > 0 ? `展开显示 ${hiddenCount} 个` : '展开显示'}
                </button>
              )}
            </section>
          );
        })}
        {groupedConversations.length === 0 && <div className="empty-note">还没有对话。</div>}
      </div>
      <div className="sidebar-footer">
        <button className="sidebar-nav-item" type="button" onClick={onOpenSettings}>
          <NavIcon kind="settings" />
          <span>设置</span>
        </button>
        <span className="sidebar-version" aria-label={`当前版本 ${appVersion}`}>v{appVersion}</span>
      </div>
    </aside>
  );
}
