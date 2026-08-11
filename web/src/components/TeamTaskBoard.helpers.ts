import type { Conversation, TeamTask } from '../types/events';

export type TeamTaskBoardAccessScope = 'auto' | 'company';

export function teamTaskBoardUsesCompanyAccess(
  conversation: Pick<Conversation, 'kind'> | null,
  accessScope: TeamTaskBoardAccessScope = 'auto',
) {
  return accessScope === 'company' || conversation?.kind === 'company';
}

export function teamTaskBoardCanAccept(
  task: Pick<TeamTask, 'status' | 'origin'> | null,
  companyAccess: boolean,
) {
  if (!task || task.status !== 'review') return false;
  return companyAccess ? task.origin === 'chairman' : task.origin === 'team';
}

export type TeamTaskProjectGroup = {
  key: string;
  name: string;
  workspacePath: string;
  teams: Conversation[];
};

function normalizedWorkspacePath(conversation: Conversation) {
  return conversation.workspacePath.trim().replace(/[\\/]+$/, '');
}

// 作战地图以完整工作目录区分项目，以目录名作为面向用户的项目名称。
export function teamTaskProjectName(conversation: Conversation) {
  const cleaned = normalizedWorkspacePath(conversation);
  if (!cleaned) return '未设置项目';
  return cleaned.split(/[\\/]+/).at(-1) || '未设置项目';
}

export function teamTaskProjectKey(conversation: Conversation) {
  return normalizedWorkspacePath(conversation) || '__unassigned_project__';
}

export function teamTaskTeamName(conversation: Conversation) {
  return conversation.team?.name?.trim() || conversation.title.trim() || '未命名团队';
}

export function teamTaskTeamLabel(conversation: Conversation) {
  return `${teamTaskTeamName(conversation)} · ${teamTaskProjectName(conversation)}`;
}

export function groupTaskBoardTeamsByProject(conversations: Conversation[]) {
  const groups = new Map<string, TeamTaskProjectGroup>();
  for (const conversation of conversations) {
    const key = teamTaskProjectKey(conversation);
    const current = groups.get(key);
    if (current) {
      current.teams.push(conversation);
      continue;
    }
    groups.set(key, {
      key,
      name: teamTaskProjectName(conversation),
      workspacePath: normalizedWorkspacePath(conversation),
      teams: [conversation],
    });
  }
  return [...groups.values()];
}
