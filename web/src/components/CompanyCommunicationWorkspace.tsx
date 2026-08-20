import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import type { Conversation, MessageNoticeSummary } from '../types/events';
import { teamAgentAvatarSrc } from './TeamHome.helpers';
import {
  TEAM_WORKSPACE_TABS,
  communicationAgentUnread,
  communicationMemberStatus,
  communicationProjectGroups,
  communicationProjectName,
  communicationTeamLeader,
  communicationTeamMembers,
  communicationTeamName,
  communicationTeamUnread,
  communicationTeams,
  type TeamWorkspaceTab,
} from './CompanyCommunicationWorkspace.helpers';

const GROUP_CHAT_ID = 'group';

type Props = {
  conversations: Conversation[];
  activeConversation: Conversation | null;
  selectedAgentId: string;
  activeTab: TeamWorkspaceTab;
  communicationScope: 'internal' | 'external';
  messageNoticeSummary?: MessageNoticeSummary | null;
  externalUnreadCount?: number;
  runningRunByAgent: Record<string, string>;
  pendingPermissionByAgent: Record<string, number>;
  decorationTheme?: string;
  chatPanel?: ReactNode;
  teamToolPanel?: ReactNode;
  externalPanel?: ReactNode;
  employeeDetailPanel?: ReactNode;
  onClose: () => void;
  onCreateTeam: () => void;
  onActiveTabChange: (tab: TeamWorkspaceTab) => void;
  onCommunicationScopeChange: (scope: 'internal' | 'external') => void;
  onSelectConversationTarget: (conversationId: string, agentId: string) => void;
  onCreateEmployee: () => void;
  onOpenEmployeeDetail: (agentId: string, tab: 'basic' | 'capability') => void;
  onRenameTeam: (conversationId: string, name: string) => Promise<void>;
  onDeleteTeam: (conversationId: string) => void;
  onTeamOperationError: (error: unknown) => void;
  onClearMessageNotices?: () => void;
};

function NoticeBadge({ count }: { count: number }) {
  if (count <= 0) return null;
  return <span className="communication-unread-badge" aria-label={`${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

function TeamGroupIcon() {
  return (
    <span className="team-group-avatar communication-group-chat-icon" aria-hidden="true">
      <span className="team-group-avatar-board" />
      <span className="team-group-avatar-head one" />
      <span className="team-group-avatar-head two" />
      <span className="team-group-avatar-head three" />
    </span>
  );
}

export function CompanyCommunicationWorkspace({
  conversations,
  activeConversation,
  selectedAgentId,
  activeTab,
  communicationScope,
  messageNoticeSummary,
  externalUnreadCount = 0,
  runningRunByAgent,
  pendingPermissionByAgent,
  decorationTheme = 'classic',
  chatPanel,
  teamToolPanel,
  externalPanel,
  employeeDetailPanel,
  onClose,
  onCreateTeam,
  onActiveTabChange,
  onCommunicationScopeChange,
  onSelectConversationTarget,
  onCreateEmployee,
  onOpenEmployeeDetail,
  onRenameTeam,
  onDeleteTeam,
  onTeamOperationError,
  onClearMessageNotices,
}: Props) {
  const [navigationOpen, setNavigationOpen] = useState(false);
  const [memberPanelOpen, setMemberPanelOpen] = useState(() => (
    typeof window === 'undefined' || window.innerWidth > 960
  ));
  const [teamMenuId, setTeamMenuId] = useState<string | null>(null);
  const [memberMenuId, setMemberMenuId] = useState<string | null>(null);
  const [renamingTeamId, setRenamingTeamId] = useState<string | null>(null);
  const [renameDraft, setRenameDraft] = useState('');
  const [renameSaving, setRenameSaving] = useState(false);
  const teamChatRef = useRef<HTMLDivElement | null>(null);
  const assistantConversation = conversations.find((conversation) => conversation.kind === 'company') || null;
  const teams = useMemo(() => communicationTeams(conversations), [conversations]);
  const projectGroups = useMemo(() => communicationProjectGroups(conversations), [conversations]);
  const teamConversation = activeConversation?.kind !== 'company' ? activeConversation : null;
  const target = communicationScope === 'external'
    ? 'external'
    : activeConversation?.kind === 'company'
      ? 'assistant'
      : 'team';
  const assistant = assistantConversation?.participants.find((member) => member.role === 'executive_assistant')
    || assistantConversation?.participants[0]
    || null;
  const teamMembers = communicationTeamMembers(teamConversation);
  const leader = communicationTeamLeader(teamConversation);
  const groupSelected = selectedAgentId === GROUP_CHAT_ID;
  const selectedMember = groupSelected ? null : teamMembers.find((member) => member.id === selectedAgentId) || leader;
  const groupUnread = teamConversation
    ? Math.max(0, messageNoticeSummary?.conversationTargetUnread?.[teamConversation.id] || 0)
    : 0;
  const clearNoticeCount = Math.max(0, messageNoticeSummary?.totalUnread || 0);

  useEffect(() => {
    const chat = teamChatRef.current;
    if (!chat || activeTab !== 'chat') return;
    let observedTimeline: HTMLElement | null = null;
    const updateTogglePosition = () => {
      const timeline = chat.querySelector<HTMLElement>('.timeline');
      if (!timeline) {
        chat.style.removeProperty('--communication-member-toggle-top');
        return;
      }
      if (timeline !== observedTimeline) {
        if (observedTimeline) resizeObserver.unobserve(observedTimeline);
        observedTimeline = timeline;
        resizeObserver.observe(timeline);
      }
      const chatRect = chat.getBoundingClientRect();
      const timelineRect = timeline.getBoundingClientRect();
      const timelineCenter = timelineRect.top - chatRect.top + timelineRect.height / 2;
      chat.style.setProperty('--communication-member-toggle-top', `${timelineCenter}px`);
    };
    const resizeObserver = new ResizeObserver(updateTogglePosition);
    const mutationObserver = new MutationObserver(updateTogglePosition);
    resizeObserver.observe(chat);
    mutationObserver.observe(chat, { childList: true, subtree: true });
    updateTogglePosition();
    return () => {
      resizeObserver.disconnect();
      mutationObserver.disconnect();
      chat.style.removeProperty('--communication-member-toggle-top');
    };
  }, [activeTab, teamConversation?.id]);

  useEffect(() => {
    if (!teamMenuId) return;
    const closeMenu = (event: PointerEvent) => {
      const target = event.target as HTMLElement | null;
      if (!target?.closest(`[data-team-actions="${teamMenuId}"]`)) setTeamMenuId(null);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setTeamMenuId(null);
    };
    document.addEventListener('pointerdown', closeMenu);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      document.removeEventListener('pointerdown', closeMenu);
      document.removeEventListener('keydown', closeOnEscape);
    };
  }, [teamMenuId]);

  useEffect(() => {
    if (!memberMenuId) return;
    const closeMenu = (event: PointerEvent) => {
      const target = event.target as HTMLElement | null;
      if (!target?.closest(`[data-member-actions="${memberMenuId}"]`)) setMemberMenuId(null);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setMemberMenuId(null);
    };
    document.addEventListener('pointerdown', closeMenu);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      document.removeEventListener('pointerdown', closeMenu);
      document.removeEventListener('keydown', closeOnEscape);
    };
  }, [memberMenuId]);

  function selectAssistant() {
    if (!assistantConversation || !assistant) return;
    onCommunicationScopeChange('internal');
    onSelectConversationTarget(assistantConversation.id, assistant.id);
    setNavigationOpen(false);
  }

  function selectTeam(conversation: Conversation) {
    const nextLeader = communicationTeamLeader(conversation);
    onCommunicationScopeChange('internal');
    onActiveTabChange('chat');
    onSelectConversationTarget(conversation.id, nextLeader?.id || '');
    setNavigationOpen(false);
    setTeamMenuId(null);
  }

  function startRenamingTeam(conversation: Conversation) {
    setTeamMenuId(null);
    setRenamingTeamId(conversation.id);
    setRenameDraft(communicationTeamName(conversation));
  }

  async function submitTeamRename(conversation: Conversation) {
    const name = renameDraft.trim();
    if (!name || renameSaving) return;
    if (name === communicationTeamName(conversation)) {
      setRenamingTeamId(null);
      return;
    }
    setRenameSaving(true);
    try {
      await onRenameTeam(conversation.id, name);
      setRenamingTeamId(null);
    } catch (error) {
      onTeamOperationError(error);
    } finally {
      setRenameSaving(false);
    }
  }

  function selectMember(agentId: string) {
    if (!teamConversation) return;
    setMemberMenuId(null);
    onSelectConversationTarget(teamConversation.id, agentId);
  }

  function openEmployeeDetail(agentId: string, tab: 'basic' | 'capability') {
    setMemberMenuId(null);
    onOpenEmployeeDetail(agentId, tab);
  }

  return (
    <main className="company-communication-page employee-management-page" data-decoration-theme={decorationTheme}>
      <header className="company-communication-header">
        <div className="company-communication-title">
          {communicationScope === 'internal' && (
            <button
              type="button"
              className="communication-navigation-toggle"
              aria-label="打开会话列表"
              aria-expanded={navigationOpen}
              onClick={() => setNavigationOpen((current) => !current)}
            >
              <span aria-hidden="true" />
              <span aria-hidden="true" />
              <span aria-hidden="true" />
            </button>
          )}
          <h1>公司通讯</h1>
          <div className="company-communication-scope" role="group" aria-label="通讯范围">
            <button
              type="button"
              className={communicationScope === 'internal' ? 'active' : ''}
              aria-pressed={communicationScope === 'internal'}
              onClick={() => onCommunicationScopeChange('internal')}
            >
              公司内
            </button>
            <button
              type="button"
              className={communicationScope === 'external' ? 'active' : ''}
              aria-pressed={communicationScope === 'external'}
              onClick={() => {
                onCommunicationScopeChange('external');
                setNavigationOpen(false);
              }}
            >
              公司外
              <NoticeBadge count={externalUnreadCount} />
            </button>
          </div>
        </div>
        <button type="button" className="ghost-button" onClick={onClose}>返回办公室</button>
      </header>

      <div className={`company-communication-layout ${communicationScope === 'external' ? 'external' : ''}`}>
        {navigationOpen && <button type="button" className="communication-navigation-scrim" aria-label="关闭会话列表" onClick={() => setNavigationOpen(false)} />}
        {communicationScope === 'internal' && <aside className={`communication-navigation ${navigationOpen ? 'open' : ''}`} aria-label="公司内会话">
          <div className="communication-fixed-list">
            <button
              type="button"
              className={target === 'assistant' ? 'communication-navigation-item active' : 'communication-navigation-item'}
              disabled={!assistantConversation || !assistant}
              onClick={selectAssistant}
            >
              <span className="communication-navigation-copy">
                <strong>{assistant?.name || '董事长助理'}</strong>
                <span>董事长助理</span>
              </span>
              {assistantConversation && <NoticeBadge count={communicationTeamUnread(messageNoticeSummary, assistantConversation)} />}
            </button>
          </div>

          <div className="communication-team-list-header">
            <strong>项目与团队</strong>
            <button type="button" onClick={onCreateTeam}>新建团队</button>
          </div>
          <div className="communication-team-list" aria-label="项目和团队会话">
            {projectGroups.map((project) => (
              <section className="communication-project-group" key={project.key}>
                <header title={project.workspacePath || '未选择项目'}>
                  <strong>{project.name}</strong>
                  <span>{project.teams.length} 个团队</span>
                </header>
                <div role="list" aria-label={`${project.name}的团队`}>
                  {project.teams.map((conversation) => (
                    <div
                      role="listitem"
                      key={conversation.id}
                      className="communication-team-row"
                    >
                      {renamingTeamId === conversation.id ? (
                        <form className="communication-team-rename" onSubmit={(event) => { event.preventDefault(); submitTeamRename(conversation); }}>
                          <input
                            autoFocus
                            value={renameDraft}
                            onChange={(event) => setRenameDraft(event.target.value)}
                            onKeyDown={(event) => {
                              if (event.key === 'Escape') {
                                event.preventDefault();
                                setRenamingTeamId(null);
                              }
                            }}
                            maxLength={80}
                            aria-label="团队名称"
                            disabled={renameSaving}
                          />
                          <button type="submit" aria-label="保存团队名称" disabled={!renameDraft.trim() || renameSaving}>✓</button>
                          <button type="button" aria-label="取消修改团队名称" onClick={() => setRenamingTeamId(null)} disabled={renameSaving}>×</button>
                        </form>
                      ) : (
                        <>
                          <button
                            type="button"
                            className={target === 'team' && teamConversation?.id === conversation.id ? 'communication-navigation-item team active' : 'communication-navigation-item team'}
                            onClick={() => selectTeam(conversation)}
                          >
                            <span className="communication-navigation-copy">
                              <strong>{communicationTeamName(conversation)}</strong>
                              <span>{conversation.participants.length} 位成员</span>
                            </span>
                            <NoticeBadge count={communicationTeamUnread(messageNoticeSummary, conversation)} />
                          </button>
                          <div className="communication-team-actions" data-team-actions={conversation.id}>
                            <button
                              type="button"
                              className="communication-team-actions-trigger"
                              aria-label={`更多团队操作：${communicationTeamName(conversation)}`}
                              aria-expanded={teamMenuId === conversation.id}
                              onClick={() => setTeamMenuId((current) => current === conversation.id ? null : conversation.id)}
                            >
                              ⋯
                            </button>
                            {teamMenuId === conversation.id && (
                              <div className="communication-team-actions-menu" role="menu">
                                <button type="button" role="menuitem" onClick={() => startRenamingTeam(conversation)}>修改团队名称</button>
                                <button
                                  type="button"
                                  role="menuitem"
                                  className="danger"
                                  onClick={() => {
                                    setTeamMenuId(null);
                                    onDeleteTeam(conversation.id);
                                  }}
                                >
                                  解散团队
                                </button>
                              </div>
                            )}
                          </div>
                        </>
                      )}
                    </div>
                  ))}
                </div>
              </section>
            ))}
            {teams.length === 0 && (
              <div className="communication-team-empty">
                <span>还没有团队</span>
                <button type="button" onClick={onCreateTeam}>创建团队</button>
              </div>
            )}
          </div>
          <div className="communication-navigation-footer">
            <button type="button" onClick={onClearMessageNotices} disabled={!clearNoticeCount || !onClearMessageNotices}>
              {clearNoticeCount ? `清空 ${clearNoticeCount} 条提醒` : '暂无未读提醒'}
            </button>
          </div>
        </aside>}

        <section className="communication-workspace">
          {target === 'external' && (
            <div className="communication-external-content">{externalPanel}</div>
          )}

          {target === 'assistant' && (
            <>
              <header className="communication-workspace-header assistant">
                <div>
                  <strong>{assistant?.name || '董事长助理'}</strong>
                  <span>董事长助理会话</span>
                </div>
              </header>
              <div className="communication-chat-content employee-chat-panel">{chatPanel}</div>
            </>
          )}

          {target === 'team' && teamConversation && (
            <>
              <header className="communication-workspace-header">
                <div className="communication-workspace-identity">
                  <strong>{communicationTeamName(teamConversation)}</strong>
                  <span>{communicationProjectName(teamConversation)} · {teamConversation.participants.length} 位成员</span>
                </div>
              </header>
              <nav className="communication-workspace-tabs" aria-label="团队工作区分类">
                {TEAM_WORKSPACE_TABS.map((tab) => (
                  <button
                    type="button"
                    key={tab.id}
                    className={activeTab === tab.id ? 'active' : ''}
                    aria-current={activeTab === tab.id ? 'page' : undefined}
                    onClick={() => onActiveTabChange(tab.id)}
                  >
                    {tab.label}
                  </button>
                ))}
              </nav>

              {activeTab === 'chat' ? (
                <div ref={teamChatRef} className={`communication-team-chat ${memberPanelOpen ? 'members-open' : 'members-collapsed'}`}>
                  {selectedMember || groupSelected ? (
                    <>
                      <div className="communication-team-chat-main">
                        <div className="communication-chat-content employee-chat-panel">{chatPanel}</div>
                      </div>
                      <aside className="communication-member-panel" aria-label="团队聊天对象">
                        <button
                          type="button"
                          className="communication-member-panel-toggle"
                          aria-label={memberPanelOpen ? '收起团队成员' : '展开团队成员'}
                          title={memberPanelOpen ? '收起团队成员' : '展开团队成员'}
                          onClick={() => setMemberPanelOpen((current) => !current)}
                        >
                          <span aria-hidden="true">{memberPanelOpen ? '›' : '‹'}</span>
                        </button>
                        {memberPanelOpen ? (
                          <>
                            <header>
                              <strong>团队成员</strong>
                              <span>{teamMembers.length} 人</span>
                              <button type="button" className="communication-member-add" onClick={onCreateEmployee} aria-label="添加员工" title="添加员工">＋</button>
                            </header>
                            <div className="communication-member-menu" role="listbox" aria-label="切换聊天对象">
                        {teamMembers.map((member, index) => (
                          <div className={selectedAgentId === member.id ? 'communication-member-row active' : 'communication-member-row'} key={member.id} role="presentation">
                            <button
                              type="button"
                              role="option"
                              aria-selected={selectedAgentId === member.id}
                              className="communication-member-chat-target"
                              onClick={() => selectMember(member.id)}
                            >
                              <img src={teamAgentAvatarSrc(member, index)} alt="" aria-hidden="true" />
                              <span>
                                <strong>{member.name || member.id}{member.id === leader?.id ? ' · 负责人' : ''}</strong>
                                <em>{member.title || '团队成员'} · {communicationMemberStatus(Boolean(runningRunByAgent[member.id]), pendingPermissionByAgent[member.id] || 0)}</em>
                              </span>
                              <NoticeBadge count={communicationAgentUnread(messageNoticeSummary, teamConversation.id, member)} />
                            </button>
                            <div className="communication-member-actions" data-member-actions={member.id}>
                              <button
                                type="button"
                                className="communication-team-actions-trigger"
                                aria-label={`更多员工操作：${member.name || member.id}`}
                                aria-expanded={memberMenuId === member.id}
                                onClick={() => setMemberMenuId((current) => current === member.id ? null : member.id)}
                              >
                                ⋯
                              </button>
                              {memberMenuId === member.id && (
                                <div className="communication-team-actions-menu" role="menu">
                                  <button type="button" role="menuitem" onClick={() => openEmployeeDetail(member.id, 'basic')}>查看资料</button>
                                  <button type="button" role="menuitem" onClick={() => openEmployeeDetail(member.id, 'capability')}>编辑能力</button>
                                </div>
                              )}
                            </div>
                          </div>
                        ))}
                        <button
                          type="button"
                          role="option"
                          aria-selected={selectedAgentId === GROUP_CHAT_ID}
                          className={`communication-group-chat-option ${selectedAgentId === GROUP_CHAT_ID ? 'active' : ''}`}
                          onClick={() => selectMember(GROUP_CHAT_ID)}
                        >
                          <TeamGroupIcon />
                          <span><strong>团队群聊</strong><em>向所有成员同步消息</em></span>
                          <NoticeBadge count={groupUnread} />
                        </button>
                            </div>
                          </>
                        ) : null}
                      </aside>
                    </>
                  ) : (
                    <div className="communication-empty-team">
                      <strong>团队暂无负责人</strong>
                      <span>请先添加负责人，再开始聊天。</span>
                      <button type="button" onClick={onCreateEmployee}>添加负责人</button>
                    </div>
                  )}
                </div>
              ) : (
                <div className={`communication-tool-content ${activeTab}`}>{teamToolPanel}</div>
              )}
            </>
          )}

          {target === 'team' && !teamConversation && (
            <div className="communication-no-selection">
              <strong>选择一个团队</strong>
              <span>聊天、看板、Git、文件和终端都会显示在这里。</span>
            </div>
          )}
        </section>
      </div>
      {employeeDetailPanel}
    </main>
  );
}
