import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { agentOfficeAppearance as agentAppearance } from '../utils/officeAppearance';
import type { TeamHomeTab } from './TeamHome';
import {
  COMPANY_OFFICE_AMENITY_LAYOUT,
  FIXED_OFFICE_AMENITY_LAYOUT,
  OfficeScene,
  WORKSTATION_ASSETS,
  actorUsesSeatedWorkstation,
  agentName,
  agentRole,
  buildAgentData,
  buildCompanyDirectoryGroups,
  buildMailEvents,
  compactText,
  companyContactSpriteSrc,
  companyDirectoryGroupCount,
  companyDirectoryTotal,
  contactActivityCount,
  contactTokenText,
  currentTask,
  firstCompanyDirectoryContact,
  groupConversationsByProject,
  officeAgentsWithAssistantFollower,
  officeDisplayRole,
  officeLayoutStorageKey,
  officeProjectName,
  officeRelativeTime,
  officeTeamMeta,
  officeTeamName,
  readOfficeLayout,
  statusLabel,
  workstationState,
  writeOfficeLayout,
  type CompanyDirectoryContact,
  type OfficeLayout,
  type OfficePosition,
  type Props,
} from './pixel-office/officeScene';

function NoticeBadge({ count }: { count: number }) {
  if (count <= 0) {
    return null;
  }
  return <span className="notice-badge" aria-label={`${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

export function PixelOfficeScene({
  conversation,
  conversations,
  activeConversationId,
  items,
  runningRunByAgent,
  selectedAgentId,
  pendingPermissions,
  messageNoticeSummary,
  contextUsage,
  agentContextUsage,
  ownerProfile,
  chatPanel,
  onSelectAgent,
  onCreateConversation,
  onSelectConversation,
  onSelectCompanyContact,
  companyChatOpen,
  onCompanyChatOpenChange,
  onDeleteConversation,
  onOpenConsoleTab,
  onOpenEmployeeManagement,
  onOpenCompanyManagement,
}: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const gameRef = useRef<Phaser.Game | null>(null);
  const sceneRef = useRef<OfficeScene | null>(null);
  const [, setHoveredAgentId] = useState<string | null>(null);
  const [inspectedAgentId, setInspectedAgentId] = useState<string | null>(null);
  const [taskBoardOpen, setTaskBoardOpen] = useState(false);
  const [teamListOpen, setTeamListOpen] = useState(false);
  const [chatOpen, setChatOpen] = useState(false);
  const [chatAgentId, setChatAgentId] = useState<string | null>(null);
  const [expandedCompanyDirectoryKeys, setExpandedCompanyDirectoryKeys] = useState<Set<string>>(() => new Set());
  const [sceneReady, setSceneReady] = useState(false);
  const [officeLayout, setOfficeLayout] = useState<OfficeLayout>(() => readOfficeLayout(conversation?.id));
  const officeKind = conversation?.kind === 'company' ? 'company' : 'team';
  const companyOfficeConversation = conversations.find((item) => item.kind === 'company') || null;
  const assistantFollower = companyOfficeConversation?.participants?.[0] || null;
  const teamConversations = useMemo(() => conversations.filter((item) => item.kind !== 'company'), [conversations]);
  const agents = useMemo(
    () => officeAgentsWithAssistantFollower(conversation, ownerProfile, assistantFollower),
    [assistantFollower, conversation, ownerProfile],
  );
  const data = useMemo(
    () => buildAgentData(agents, officeKind, items, runningRunByAgent, inspectedAgentId || '', contextUsage, agentContextUsage),
    [agentContextUsage, agents, contextUsage, inspectedAgentId, items, officeKind, runningRunByAgent],
  );
  const mailEvents = useMemo(() => buildMailEvents(items), [items]);
  const inspectedDatum = data.find((item) => item.agent.id === inspectedAgentId) || null;
  const chatDatum = data.find((item) => item.agent.id === chatAgentId) || inspectedDatum;
  const chatDatumIndex = chatDatum ? Math.max(0, data.findIndex((item) => item.agent.id === chatDatum.agent.id)) : 0;
  const chatAppearance = chatDatum ? agentAppearance(chatDatum.agent, chatDatumIndex) : '';
  const chatWorkstationKey = chatDatum ? `${chatAppearance}-${workstationState(chatDatum)}` : '';
  const chatWorkstationSrc = chatDatum
    ? WORKSTATION_ASSETS[chatWorkstationKey] || WORKSTATION_ASSETS[`${chatAppearance}-idle`]
    : WORKSTATION_ASSETS.empty;
  const detailDatum = inspectedDatum;
  const task = currentTask(conversation, items);
  const projectGroups = useMemo(() => groupConversationsByProject(teamConversations), [teamConversations]);
  const companyDirectoryGroups = useMemo(() => buildCompanyDirectoryGroups(conversations), [conversations]);
  const assistantDirectoryGroup = companyDirectoryGroups.find((group) => group.key === '__assistant__') || null;
  const projectDirectoryGroups = companyDirectoryGroups.filter((group) => group.key !== '__assistant__');
  const fallbackCompanyContact = firstCompanyDirectoryContact(companyDirectoryGroups);
  const selectedCompanyContact = useMemo(() => {
    for (const group of companyDirectoryGroups) {
      for (const team of group.teams) {
        const contact = team.contacts.find((item) => item.conversationId === activeConversationId && item.agent.id === selectedAgentId);
        if (contact) return contact;
      }
    }
    return fallbackCompanyContact;
  }, [activeConversationId, companyDirectoryGroups, fallbackCompanyContact, selectedAgentId]);
  const activeChatContact = companyChatOpen ? selectedCompanyContact : null;
  const chatTitle = activeChatContact
    ? `${agentName(activeChatContact.agent)} - ${activeChatContact.isGroup ? activeChatContact.teamName : activeChatContact.isAssistant ? '董事长助理' : agentRole(activeChatContact.agent)}`
    : chatDatum ? `${agentName(chatDatum.agent)} - ${agentRole(chatDatum.agent)}` : '会话聊天';
  const chatSpriteSrc = activeChatContact ? companyContactSpriteSrc(activeChatContact) : chatWorkstationSrc;
  const chatName = activeChatContact ? agentName(activeChatContact.agent) : chatDatum ? agentName(chatDatum.agent) : 'Agent';
  const chatRole = activeChatContact
    ? activeChatContact.isGroup ? `${activeChatContact.projectName} · ${activeChatContact.teamName}` : activeChatContact.isAssistant ? '董事长助理' : `${activeChatContact.teamName} · ${agentRole(activeChatContact.agent)}`
    : chatDatum ? agentRole(chatDatum.agent) : '成员';
  const chatStatus = activeChatContact
    ? activeChatContact.isGroup ? '团队群聊' : activeChatContact.isLeader ? '团队 leader' : activeChatContact.isAssistant ? '公司中枢' : '团队成员'
    : chatDatum ? `${statusLabel(chatDatum.status)} · ${chatDatum.mood}` : '等待指令';
  const chatWork = activeChatContact
    ? activeChatContact.isGroup ? `${activeChatContact.teamName} 的公开讨论频道` : activeChatContact.isAssistant ? '董事长助理' : `${activeChatContact.projectName} / ${activeChatContact.teamName}`
    : chatDatum?.work || '等待新的任务';
  const chatTokenText = activeChatContact
    ? activeChatContact.isGroup ? '群聊不统计个人 token' : contactTokenText(activeChatContact.agent, contextUsage, agentContextUsage)
    : chatDatum?.tokenText || '暂无 token';
  const chatActivityText = activeChatContact
    ? String(contactActivityCount(activeChatContact.agent, items))
    : String(chatDatum?.activityCount ?? 0);
  const currentProjectName = conversation ? officeProjectName(conversation.workspacePath) : '未选择项目';
  const currentDisplayName = conversation?.title?.trim() || '未命名团队';
  const currentTeamName = conversation ? officeTeamName(conversation) : '暂无团队';
  const showReturnToOffice = Boolean(companyOfficeConversation && companyOfficeConversation.id !== activeConversationId);
  const companyDirectoryUnread = messageNoticeSummary?.byTarget?.reduce((total, target) => (
    target.targetType === 'agent' || target.targetType === 'group' || target.targetType === 'company_communication'
      ? total + target.count
      : total
  ), 0) || 0;
  const companyCommunicationUnread = companyDirectoryUnread || messageNoticeSummary?.companyCommunicationUnread || 0;
  const activeTeamUnread = conversation?.id ? messageNoticeSummary?.byConversation?.[conversation.id] || 0 : 0;
  const teamManagementUnread = activeTeamUnread || messageNoticeSummary?.teamManagementUnread || 0;
  const activeAmenityLayout = useMemo(() => {
    const baseLayout = officeKind === 'company' ? COMPANY_OFFICE_AMENITY_LAYOUT : FIXED_OFFICE_AMENITY_LAYOUT;
    return baseLayout.map((amenity) => ({
      ...amenity,
      position: officeLayout[amenity.instanceId] ?? amenity.position,
    }));
  }, [officeKind, officeLayout]);
  const taskItems = items
    .flatMap((item) => (item.kind === 'message' && item.role === 'user' ? [compactText(item.content, 34)] : []))
    .slice(-4);
  const fileChanges = items.filter((item): item is Extract<typeof item, { kind: 'file' }> => item.kind === 'file');
  const latestFileChange = [...fileChanges].reverse()[0];
  const runningToolCount = items.filter((item) => item.kind === 'tool' && item.status === 'running').length;
  const latestTool = [...items].reverse().find((item): item is Extract<typeof item, { kind: 'tool' }> => item.kind === 'tool');
  const selfReviewRunning = items.some((item) => item.kind === 'self-review' && item.status === 'running');
  const activeAgentCount = data.filter((item) => item.status === 'running' || item.status === 'working').length;
  const pendingPermissionCount = pendingPermissions.length;
  const totalPendingWork = activeAgentCount + runningToolCount + pendingPermissionCount + (selfReviewRunning ? 1 : 0);
  const deliveryTargetTab: TeamHomeTab = latestFileChange ? 'changes' : latestTool ? 'terminal' : 'overview';
  const deliveryTitle = latestFileChange
    ? latestFileChange.path.split('/').pop() || latestFileChange.path
    : latestTool
      ? latestTool.status === 'running' ? `正在调用 ${latestTool.name}` : `${latestTool.name} 已结束`
      : '等待交付';
  const deliveryMeta = selfReviewRunning
    ? '自审运行中'
    : fileChanges.length > 0
      ? `${fileChanges.length} 个文件改动`
      : runningToolCount > 0
        ? `${runningToolCount} 个工具运行中`
        : '暂无新的改动';

  function openTeamChat() {
    onOpenConsoleTab('chat');
  }

  function renderDockButton(
    tabOrAction: TeamHomeTab | (() => void),
    title: string,
    description: string,
    status: string,
    noticeCount = 0,
  ) {
    const onClick = typeof tabOrAction === 'function' ? tabOrAction : () => onOpenConsoleTab(tabOrAction);
    return (
      <button type="button" onClick={onClick}>
        <span>{title}</span>
        <em>{description}</em>
        <strong>{status}</strong>
        <NoticeBadge count={noticeCount} />
      </button>
    );
  }
  const handleAgentMove = useCallback((agentId: string, position: OfficePosition) => {
    setOfficeLayout((currentLayout) => {
      const nextLayout = {
        ...currentLayout,
        [agentId]: position,
      };
      writeOfficeLayout(conversation?.id, nextLayout);
      return nextLayout;
    });
  }, [conversation?.id]);
  const handleSceneReady = useCallback(() => setSceneReady(true), []);

  useEffect(() => {
    setOfficeLayout(readOfficeLayout(conversation?.id));
    setHoveredAgentId(null);
    setInspectedAgentId(null);
    setChatAgentId(null);
    setChatOpen(false);
    setTaskBoardOpen(false);
    setTeamListOpen(false);
  }, [conversation?.id]);

  function openAgentChat(agentId: string) {
    const targetDatum = data.find((item) => item.agent.id === agentId);
    if (targetDatum?.isUser) return;
    onCompanyChatOpenChange(false);
    setChatAgentId(agentId);
    setInspectedAgentId(agentId);
    setChatOpen(true);
    window.setTimeout(() => onSelectAgent(agentId), 0);
  }

  function openCompanyChat() {
    setChatOpen(false);
    onCompanyChatOpenChange(true);
    if (selectedCompanyContact) {
      onSelectCompanyContact(selectedCompanyContact.conversationId, selectedCompanyContact.agent.id);
    } else if (fallbackCompanyContact) {
      onSelectCompanyContact(fallbackCompanyContact.conversationId, fallbackCompanyContact.agent.id);
    }
  }

  function closeCompanyChat() {
    onCompanyChatOpenChange(false);
    if (companyOfficeConversation) {
      onSelectConversation(companyOfficeConversation.id);
    }
  }

  function toggleCompanyDirectoryKey(key: string) {
    setExpandedCompanyDirectoryKeys((current) => {
      const next = new Set(current);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }

  function renderCompanyContactButton(contact: CompanyDirectoryContact) {
    const active = selectedCompanyContact?.key === contact.key;
    const unread = noticeCountForTarget(contact.conversationId, contact.isGroup ? 'group' : 'agent', contact.agent.id);
    const contactKind = contact.isGroup ? 'group' : contact.isAssistant ? 'assistant' : 'person';
    return (
      <button
        type="button"
        className={[
          active ? 'active' : '',
          `company-contact-${contactKind}`,
        ].filter(Boolean).join(' ')}
        key={contact.key}
        onClick={() => {
          onCompanyChatOpenChange(true);
          onSelectCompanyContact(contact.conversationId, contact.agent.id);
        }}
      >
        <img
          alt=""
          aria-hidden="true"
          className="pixel-office-company-contact-avatar"
          src={companyContactSpriteSrc(contact)}
        />
        <span className="pixel-office-company-contact-text">
          <strong>{agentName(contact.agent)}</strong>
          <span>{contact.isGroup ? contact.teamName : contact.isAssistant ? '董事长助理' : contact.teamName}</span>
        </span>
        <em>{contact.isGroup ? 'group' : contact.isLeader ? 'leader' : contact.isAssistant ? 'assistant' : agentRole(contact.agent)}</em>
        <NoticeBadge count={unread} />
      </button>
    );
  }

  function noticeCountForTarget(conversationId: string, targetType: 'agent' | 'group', targetId: string) {
    if (targetType === 'group') {
      return messageNoticeSummary?.conversationTargetUnread?.[conversationId] || 0;
    }
    return messageNoticeSummary?.conversationAgentTargetUnread?.[conversationId]?.[targetId] || 0;
  }

  function noticeCountForDirectoryTeam(team: { contacts: CompanyDirectoryContact[] }) {
    return team.contacts.reduce((total, contact) => (
      total + noticeCountForTarget(contact.conversationId, contact.isGroup ? 'group' : 'agent', contact.agent.id)
    ), 0);
  }

  function noticeCountForDirectoryGroup(group: { teams: { contacts: CompanyDirectoryContact[] }[] }) {
    return group.teams.reduce((total, team) => total + noticeCountForDirectoryTeam(team), 0);
  }

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    setSceneReady(false);
    gameRef.current?.destroy(true);
    host.replaceChildren();
    const scene = new OfficeScene({
      data,
      officeKind,
      selectedAgentId,
      layout: officeLayout,
      amenityLayout: activeAmenityLayout,
      mailEvents,
      onReady: handleSceneReady,
      onSelectAgent,
      onInspectAgent: setInspectedAgentId,
      onHoverAgent: setHoveredAgentId,
      onOpenTaskBoard: () => setTaskBoardOpen(true),
      onAgentMove: handleAgentMove,
    });
    sceneRef.current = scene;
    const game = new Phaser.Game({
      type: Phaser.CANVAS,
      parent: host,
      width: host.clientWidth,
      height: host.clientHeight,
      backgroundColor: '#12161d',
      pixelArt: true,
      roundPixels: true,
      input: {
        keyboard: {
          capture: [],
        },
      },
      scale: {
        mode: Phaser.Scale.RESIZE,
        parent: host,
        width: '100%',
        height: '100%',
      },
      scene,
    });
    const canvas = game.canvas || host.querySelector('canvas');
    canvas?.classList.add('pixel-office-canvas');
    gameRef.current = game;
    return () => {
      game.destroy(true);
      gameRef.current = null;
      sceneRef.current = null;
    };
  }, []);

  useEffect(() => {
    sceneRef.current?.refresh({
      data,
      officeKind,
      selectedAgentId,
      layout: officeLayout,
      amenityLayout: activeAmenityLayout,
      mailEvents,
      onReady: handleSceneReady,
      onSelectAgent,
      onInspectAgent: setInspectedAgentId,
      onHoverAgent: setHoveredAgentId,
      onOpenTaskBoard: () => setTaskBoardOpen(true),
      onAgentMove: handleAgentMove,
    });
  }, [activeAmenityLayout, data, handleAgentMove, mailEvents, officeKind, officeLayout, onSelectAgent, selectedAgentId]);

  return (
    <main className="pixel-office-page" aria-label="像素办公室团队场景">
      <div className="pixel-office-stage" ref={hostRef} />
      <div className={sceneReady ? 'pixel-office-loading ready' : 'pixel-office-loading'} aria-hidden={sceneReady}>
        <div className="pixel-office-loading-window">
          <div className="pixel-office-loading-title">
            <span className="pixel-office-loading-lights"><i /><i /><i /></span>
            正在布置办公室
          </div>
          <div className="pixel-office-loading-room">
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-runner" />
          </div>
          <div className="pixel-office-loading-bar"><span /></div>
          <div className="pixel-office-loading-status">搬进桌椅 / 打开灯光 / 同步团队</div>
        </div>
      </div>
      <section className="pixel-office-war-room-hud" aria-label="任务作战室">
        <button type="button" className="pixel-office-mission-board" onClick={() => setTaskBoardOpen(true)}>
          <span className="pixel-office-hud-kicker">{officeKind === 'company' ? '公司中枢' : currentTeamName}</span>
          <strong>{currentDisplayName}</strong>
          {officeKind !== 'company' && <em>{currentProjectName}</em>}
          <p>{task}</p>
          <span className="pixel-office-hud-stat">{activeAgentCount} 人处理中 · {totalPendingWork} 项待关注</span>
        </button>
        <button
          type="button"
          className="pixel-office-comms-station"
          onClick={officeKind === 'company' ? openCompanyChat : () => setTeamListOpen(true)}
        >
          <span className="pixel-office-hud-kicker">通讯站</span>
          <strong>{officeKind === 'company' ? '公司通讯' : '团队列表'}</strong>
          <em>{officeKind === 'company' ? `${companyDirectoryTotal(companyDirectoryGroups)} 个联系人` : `${teamConversations.length} 个团队`}</em>
          <p>{officeKind === 'company' ? chatTitle : `${currentTeamName} · 群聊 / 私聊入口`}</p>
          <span className="pixel-office-hud-stat">{officeKind === 'company' ? companyCommunicationUnread : teamManagementUnread} 条未读</span>
          <NoticeBadge count={officeKind === 'company' ? companyCommunicationUnread : teamManagementUnread} />
        </button>
        <button type="button" className="pixel-office-delivery-desk" onClick={() => onOpenConsoleTab(deliveryTargetTab)}>
          <span className="pixel-office-hud-kicker">交付台</span>
          <strong>{deliveryTitle}</strong>
          <em>{deliveryMeta}</em>
          <p>{pendingPermissionCount > 0 ? `${pendingPermissionCount} 个权限等待处理` : '文件、终端和自审集中验收'}</p>
          <span className="pixel-office-hud-stat">{runningToolCount} 个工具运行中</span>
        </button>
      </section>
      <nav className="pixel-office-quick-actions" aria-label="办公室辅助入口">
        {showReturnToOffice && companyOfficeConversation && (
          <button type="button" onClick={() => onSelectConversation(companyOfficeConversation.id)}>回到办公室</button>
        )}
        {officeKind !== 'company' && <button type="button" onClick={openTeamChat}>打开聊天</button>}
      </nav>
      <nav className="pixel-office-control-dock" aria-label="办公室功能入口">
        {officeKind !== 'company' && (
          <>
            {renderDockButton('overview', '概览', '项目状态 / 员工', `${activeAgentCount} 人活跃`, teamManagementUnread)}
            {renderDockButton('chat', '聊天', '群聊 / 私聊', activeTeamUnread > 0 ? `${activeTeamUnread} 条未读` : '同步讨论')}
            {renderDockButton('changes', '修改', '文件改动', fileChanges.length > 0 ? `${fileChanges.length} 个改动` : '等待提交')}
            {renderDockButton('terminal', '终端', '命令输出', runningToolCount > 0 ? `${runningToolCount} 个运行中` : '可打开')}
            {renderDockButton('files', '文件', '项目目录', latestFileChange ? latestFileChange.path.split('/').pop() || '最近文件' : '浏览工作区')}
          </>
        )}
        {officeKind === 'company' && (
          <>
            {renderDockButton(openCompanyChat, '公司通讯', '助理 / 项目组 / 员工', `${companyDirectoryTotal(companyDirectoryGroups)} 个联系人`, companyCommunicationUnread)}
            {renderDockButton(onOpenEmployeeManagement, '员工管理', '姓名 / 工号 / 权限', '组织名册')}
            {renderDockButton(onOpenCompanyManagement, '公司管理', '模型 / 岗位 / 模版', '配置中心')}
          </>
        )}
      </nav>
      {teamListOpen && (
        <aside className="pixel-office-team-panel" aria-label="团队列表">
          <header>
            <strong>团队列表</strong>
            <button type="button" onClick={() => setTeamListOpen(false)} aria-label="关闭团队列表">×</button>
          </header>
          <div className="pixel-office-team-list">
            <button
              className="pixel-office-create-team-button"
              type="button"
              onClick={() => {
                setTeamListOpen(false);
                onCreateConversation();
              }}
            >
              创建团队
            </button>
            {teamConversations.length === 0 && <p>还没有团队。</p>}
            {projectGroups.map((group) => (
              <section className="pixel-office-team-group" key={group.workspacePath || group.projectName}>
                <div className="pixel-office-team-group-title">
                  <strong>{group.projectName}</strong>
                  <span>{group.conversations.length} 个团队</span>
                </div>
                <div className="pixel-office-team-group-items">
                  {group.conversations.map((item) => {
                    const active = item.id === activeConversationId;
                    return (
                      <article className={active ? 'active' : ''} key={item.id}>
                        <button
                          type="button"
                          onClick={() => {
                            onSelectConversation(item.id);
                            setTeamListOpen(false);
                          }}
                        >
                          <strong>{officeTeamName(item)}</strong>
                          <span>{officeRelativeTime(item.updatedAt)}</span>
                          <em>{officeTeamMeta(item)}</em>
                          <NoticeBadge count={messageNoticeSummary?.byConversation?.[item.id] || 0} />
                        </button>
                        <button
                          type="button"
                          className="pixel-office-team-delete"
                          onClick={(event) => {
                            event.stopPropagation();
                            onDeleteConversation(item.id);
                          }}
                          aria-label={`删除团队 ${officeTeamName(item)}`}
                          title="删除团队"
                        >
                          ×
                        </button>
                      </article>
                    );
                  })}
                </div>
              </section>
            ))}
          </div>
        </aside>
      )}
      {taskBoardOpen && (
        <aside className="pixel-office-task-panel">
          <button type="button" aria-label="关闭任务板" onClick={() => setTaskBoardOpen(false)}>×</button>
          <strong>当前任务</strong>
          <p>{task}</p>
          <ul>
            {(taskItems.length > 0 ? taskItems : ['等待新的任务']).map((item, index) => (
              <li key={`${item}-${index}`}>{item}</li>
            ))}
          </ul>
        </aside>
      )}
      {detailDatum && (
        <aside className="pixel-office-detail" onPointerDown={(event) => event.stopPropagation()}>
          <strong>{agentName(detailDatum.agent)} - {officeDisplayRole(detailDatum)}</strong>
          {!detailDatum.isUser && <span>{statusLabel(detailDatum.status)} · {detailDatum.mood}</span>}
          <p>{detailDatum.work}</p>
          {!detailDatum.isUser && (
            <div className="pixel-office-menu-actions">
              {actorUsesSeatedWorkstation(detailDatum) && (
                <button type="button" onClick={() => sceneRef.current?.commandActorReturnToDesk(detailDatum.agent.id)}>回到座位</button>
              )}
              <button type="button" onClick={() => sceneRef.current?.commandActorTakeBreak(detailDatum.agent.id)}>休息一下</button>
              <button
                type="button"
                onMouseDown={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  openAgentChat(detailDatum.agent.id);
                }}
                onPointerDown={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  openAgentChat(detailDatum.agent.id);
                }}
                onClick={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  openAgentChat(detailDatum.agent.id);
                }}
              >
                发送消息
              </button>
              <button type="button" onClick={() => setInspectedAgentId(detailDatum.agent.id)}>查看状态</button>
            </div>
          )}
          {!detailDatum.isUser && (
            <dl>
              <div>
                <dt>Agent ID</dt>
                <dd>{detailDatum.agent.id}</dd>
              </div>
              <div>
                <dt>活动数量</dt>
                <dd>{detailDatum.activityCount}</dd>
              </div>
              <div>
                <dt>Agent Token</dt>
                <dd>{detailDatum.tokenText}</dd>
              </div>
            </dl>
          )}
        </aside>
      )}
      {(chatOpen || companyChatOpen) && (
        <section className={companyChatOpen ? 'pixel-office-chat-overlay company-directory-mode' : 'pixel-office-chat-overlay'} aria-label={companyChatOpen ? '公司通讯录' : '动画会话聊天界面'}>
          <header className="pixel-office-chat-header">
            <div>
              <strong>{companyChatOpen ? '公司通讯录' : chatTitle}</strong>
              {companyChatOpen && <span>{chatTitle}</span>}
            </div>
            <button type="button" onClick={() => (companyChatOpen ? closeCompanyChat() : setChatOpen(false))}>返回办公室</button>
          </header>
          <div className="pixel-office-chat-body">
            {companyChatOpen && (
              <aside className="pixel-office-company-directory" aria-label="公司成员">
                <header>
                  <strong>公司成员</strong>
                  <span>{companyDirectoryTotal(companyDirectoryGroups)} 个联系人</span>
                </header>
                {assistantDirectoryGroup && (
                  <div className="pixel-office-company-directory-pinned">
                    {assistantDirectoryGroup.teams.flatMap((team) => team.contacts).map((contact) => renderCompanyContactButton(contact))}
                  </div>
                )}
                <div className="pixel-office-company-directory-list">
                  {projectDirectoryGroups.map((group) => {
                    const projectExpanded = expandedCompanyDirectoryKeys.has(group.key);
                    const projectUnread = noticeCountForDirectoryGroup(group);
                    return (
                      <section key={group.key}>
                        <button
                          type="button"
                          className="pixel-office-company-directory-toggle project-toggle"
                          onClick={() => toggleCompanyDirectoryKey(group.key)}
                          aria-expanded={projectExpanded}
                        >
                          <strong>{group.label}</strong>
                          <span>{companyDirectoryGroupCount(group)}</span>
                          <NoticeBadge count={projectUnread} />
                        </button>
                        {projectExpanded && group.teams.map((team) => {
                          const teamExpanded = expandedCompanyDirectoryKeys.has(team.key);
                          const teamUnread = noticeCountForDirectoryTeam(team);
                          return (
                            <section key={team.key}>
                              <button
                                type="button"
                                className="pixel-office-company-directory-toggle team-toggle"
                                onClick={() => toggleCompanyDirectoryKey(team.key)}
                                aria-expanded={teamExpanded}
                              >
                                <strong>{team.label}</strong>
                                <span>{team.contacts.length}</span>
                                <NoticeBadge count={teamUnread} />
                              </button>
                              {teamExpanded && team.contacts.map((contact) => renderCompanyContactButton(contact))}
                            </section>
                          );
                        })}
                      </section>
                    );
                  })}
                </div>
              </aside>
            )}
            {!companyChatOpen && (
              <aside className="pixel-office-chat-agent-card" aria-label="当前员工">
                <div className="pixel-office-chat-agent-window" />
                <div className="pixel-office-chat-agent-nameplate">
                  <strong>{chatName}</strong>
                  <span>{chatRole}</span>
                  <em>{chatStatus}</em>
                </div>
                <img
                  alt={`${chatName} 的形象`}
                  className="pixel-office-chat-agent-sprite"
                  src={chatSpriteSrc}
                />
                <dl>
                  <div>
                    <dt>当前工作</dt>
                    <dd>{chatWork}</dd>
                  </div>
                  <div>
                    <dt>Agent Token</dt>
                    <dd>{chatTokenText}</dd>
                  </div>
                  <div>
                    <dt>活动数量</dt>
                    <dd>{chatActivityText}</dd>
                  </div>
                </dl>
              </aside>
            )}
            <section className="pixel-office-chat-panel" aria-label="员工聊天记录">
              {chatPanel}
            </section>
          </div>
        </section>
      )}
    </main>
  );
}
