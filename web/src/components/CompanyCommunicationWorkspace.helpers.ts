import type { Conversation, ConversationAgent, MessageNoticeSummary } from '../types/events';

export type CommunicationTarget = 'external' | 'team';

export type TeamWorkspaceTab = 'chat' | 'board' | 'git' | 'files' | 'terminal';

export type CommunicationProjectGroup = {
  key: string;
  name: string;
  workspacePath: string;
  teams: Conversation[];
};

export const TEAM_WORKSPACE_TABS: ReadonlyArray<{ id: TeamWorkspaceTab; label: string }> = [
  { id: 'chat', label: '聊天' },
  { id: 'board', label: '看板' },
  { id: 'git', label: 'Git' },
  { id: 'files', label: '文件' },
  { id: 'terminal', label: '终端' },
];

function timestamp(value: string | undefined) {
  const parsed = Date.parse(value || '');
  return Number.isFinite(parsed) ? parsed : 0;
}

export function communicationTeams(conversations: readonly Conversation[]) {
  return [...conversations]
    .sort((left, right) => (
      timestamp(right.updatedAt) - timestamp(left.updatedAt)
      || timestamp(right.createdAt) - timestamp(left.createdAt)
      || communicationTeamName(left).localeCompare(communicationTeamName(right), 'zh-Hans-CN')
      || left.id.localeCompare(right.id)
    ));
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
