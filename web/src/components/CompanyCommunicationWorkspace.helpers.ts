import type { Conversation, ConversationAgent, MessageNoticeSummary } from '../types/events';

export type CommunicationTarget = 'external' | 'team';

export type TeamWorkspaceTab = 'chat' | 'board' | 'git' | 'files' | 'terminal' | 'observability';

export type CommunicationProjectGroup = {
  key: string;
  name: string;
  workspacePath: string;
  teams: Conversation[];
};

export const COMMUNICATION_PROJECT_TEAM_BATCH_SIZE = 5;

export const TEAM_WORKSPACE_TABS: ReadonlyArray<{ id: TeamWorkspaceTab; label: string }> = [
  { id: 'chat', label: '聊天' },
  { id: 'board', label: '看板' },
  { id: 'git', label: 'Git' },
  { id: 'files', label: '文件' },
  { id: 'terminal', label: '终端' },
  { id: 'observability', label: '观测' },
];

function timestamp(value: string | undefined) {
  const parsed = Date.parse(value || '');
  return Number.isFinite(parsed) ? parsed : 0;
}

export function communicationTeams(conversations: readonly Conversation[]) {
  return [...conversations]
    .sort((left, right) => (
      Number(right.kind === 'company') - Number(left.kind === 'company')
      || (left.sidebarOrder == null && right.sidebarOrder != null ? -1 : 0)
      || (left.sidebarOrder != null && right.sidebarOrder == null ? 1 : 0)
      || (left.sidebarOrder != null && right.sidebarOrder != null ? left.sidebarOrder - right.sidebarOrder : 0)
      || timestamp(right.updatedAt) - timestamp(left.updatedAt)
      || timestamp(right.createdAt) - timestamp(left.createdAt)
      || communicationTeamName(left).localeCompare(communicationTeamName(right), 'zh-Hans-CN')
      || left.id.localeCompare(right.id)
    ));
}

export function communicationPreferredConversation(
  conversations: readonly Conversation[],
  preferredConversationId: string,
) {
  const preferred = preferredConversationId
    ? conversations.find((conversation) => conversation.id === preferredConversationId)
    : null;
  return preferred || communicationTeams(conversations)[0] || null;
}

export function communicationTeamName(conversation: Conversation) {
  return conversation.team?.name?.trim()
    || conversation.title?.trim()
    || conversation.teamId?.trim()
    || '未命名团队';
}

export function communicationProjectName(conversation: Conversation) {
  const path = communicationProjectPath(conversation);
  if (!path) return '未选择项目';
  return path.split(/[\\/]+/).filter(Boolean).at(-1) || path;
}

export function communicationProjectPath(conversation: Conversation) {
  return conversation.workspacePath?.trim().replace(/[\\/]+$/, '') || '';
}

// 先保持团队的最近活动顺序，再按完整工作目录聚合，避免同名项目互相合并。
export function communicationProjectGroups(conversations: readonly Conversation[]): CommunicationProjectGroup[] {
  const groups = new Map<string, CommunicationProjectGroup>();
  communicationTeams(conversations).forEach((conversation) => {
    const workspacePath = communicationProjectPath(conversation);
    const key = workspacePath || '__unassigned_project__';
    const current = groups.get(key);
    if (current) {
      current.teams.push(conversation);
      return;
    }
    groups.set(key, {
      key,
      name: communicationProjectName(conversation),
      workspacePath,
      teams: [conversation],
    });
  });
  return [...groups.values()];
}

export function communicationSidebarConversationIDs(groups: readonly CommunicationProjectGroup[]) {
  return groups.flatMap((group) => group.teams.map((conversation) => conversation.id));
}

export function communicationVisibleProjectTeams(
  teams: readonly Conversation[],
  visibleCount: number,
  activeConversationId: string,
) {
  const normalizedVisibleCount = Math.max(
    COMMUNICATION_PROJECT_TEAM_BATCH_SIZE,
    Math.floor(Number.isFinite(visibleCount) ? visibleCount : COMMUNICATION_PROJECT_TEAM_BATCH_SIZE),
  );
  return teams.filter((conversation, index) => (
    index < normalizedVisibleCount || conversation.id === activeConversationId
  ));
}

export function reorderCommunicationProjects(
  groups: readonly CommunicationProjectGroup[],
  sourceKey: string,
  targetKey: string,
) {
  const sourceIndex = groups.findIndex((group) => group.key === sourceKey);
  const targetIndex = groups.findIndex((group) => group.key === targetKey);
  const source = groups[sourceIndex];
  const target = groups[targetIndex];
  if (sourceIndex < 0 || targetIndex < 0 || sourceIndex === targetIndex
    || source?.teams.some((conversation) => conversation.kind === 'company')
    || target?.teams.some((conversation) => conversation.kind === 'company')) {
    return communicationSidebarConversationIDs(groups);
  }
  const next = [...groups];
  const [moved] = next.splice(sourceIndex, 1);
  next.splice(targetIndex, 0, moved);
  return communicationSidebarConversationIDs(next);
}

export function reorderCommunicationTeams(
  groups: readonly CommunicationProjectGroup[],
  projectKey: string,
  sourceID: string,
  targetID: string,
) {
  const next = groups.map((group) => ({ ...group, teams: [...group.teams] }));
  const project = next.find((group) => group.key === projectKey);
  const sourceIndex = project?.teams.findIndex((conversation) => conversation.id === sourceID) ?? -1;
  const targetIndex = project?.teams.findIndex((conversation) => conversation.id === targetID) ?? -1;
  const source = project?.teams[sourceIndex];
  const target = project?.teams[targetIndex];
  if (!project || sourceIndex < 0 || targetIndex < 0 || sourceIndex === targetIndex
    || source?.kind === 'company' || target?.kind === 'company') {
    return communicationSidebarConversationIDs(groups);
  }
  const [moved] = project.teams.splice(sourceIndex, 1);
  project.teams.splice(targetIndex, 0, moved);
  return communicationSidebarConversationIDs(next);
}

export function communicationTeamLeader(conversation: Conversation | null | undefined) {
  const members = conversation?.participants || [];
  if (conversation?.kind === 'company') {
    return members.find((member) => member.role === 'executive_assistant')
      || members[0]
      || null;
  }
  return members.find((member) => member.isLeader)
    || members.find((member) => member.role === 'team_leader')
    || members[0]
    || null;
}

export function communicationTeamMembers(conversation: Conversation | null | undefined) {
  const members = [...(conversation?.participants || [])];
  const leader = communicationTeamLeader(conversation);
  return members.sort((left, right) => {
    if (left.id === leader?.id) return -1;
    if (right.id === leader?.id) return 1;
    return (left.name || left.title || left.id).localeCompare(right.name || right.title || right.id, 'zh-Hans-CN');
  });
}

export function communicationAgentUnread(
  summary: MessageNoticeSummary | null | undefined,
  conversationId: string,
  agent: Pick<ConversationAgent, 'id' | 'employeeId'>,
) {
  const counts = summary?.conversationAgentTargetUnread?.[conversationId] || {};
  return Math.max(0, counts[agent.id] || counts[agent.employeeId || ''] || 0);
}

export function communicationTeamUnread(
  summary: MessageNoticeSummary | null | undefined,
  conversation: Conversation,
) {
  const groupUnread = Math.max(0, summary?.conversationTargetUnread?.[conversation.id] || 0);
  return groupUnread + conversation.participants.reduce((total, agent) => (
    total + communicationAgentUnread(summary, conversation.id, agent)
  ), 0);
}

export function communicationMemberStatus(running: boolean, pendingPermissionCount: number) {
  if (pendingPermissionCount > 0) return '待审批';
  return running ? '处理中' : '空闲';
}
