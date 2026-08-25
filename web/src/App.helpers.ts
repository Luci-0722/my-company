import type { AgentEvent, Conversation, Employee, PermissionRecord } from './types/events';

const GROUP_CHAT_ID = 'group';
const COMPANY_DIRECTORY_MUTATION_TOOLS = new Set(['create_team', 'delete_team', 'recruit_employee']);
const AGENT_MESSAGE_NOTICE_TYPE = 'agent_message_notice';

export type FriendUnreadCounts = Record<string, number>;

export function agentMessageNoticeText(content: string) {
  try {
    const parsed = JSON.parse(content);
    if (!parsed || typeof parsed !== 'object') {
      return null;
    }
    const notice = parsed as {
      type?: unknown;
      system_message?: unknown;
      content?: unknown;
      instruction?: unknown;
      metadata?: { instruction?: unknown; need_reply?: unknown };
    };
    if (notice.type !== AGENT_MESSAGE_NOTICE_TYPE) {
      return null;
    }
    const explicitInstruction = typeof notice.instruction === 'string'
      ? notice.instruction
      : notice.metadata?.instruction;
    const instruction = typeof explicitInstruction === 'string' && explicitInstruction.trim()
      ? explicitInstruction
      : notice.metadata?.need_reply === true ? '发送方需要你回复。' : '';
    const lines = [notice.system_message, notice.content, instruction]
      .map((value) => typeof value === 'string' ? value.trim() : '')
      .filter(Boolean);
    return lines.length > 0 ? lines.join('\n') : '收到一条员工消息。';
  } catch {
    return null;
  }
}

export function normalizeFriendUnreadCounts(value: unknown): FriendUnreadCounts {
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    return {};
  }
  return Object.fromEntries(Object.entries(value).flatMap(([friendUserId, count]) => {
    const normalized = typeof count === 'number' && Number.isFinite(count) ? Math.max(0, Math.floor(count)) : 0;
    return friendUserId && normalized > 0 ? [[friendUserId, normalized]] : [];
  }));
}

export function incrementFriendUnread(counts: FriendUnreadCounts, friendUserId: string): FriendUnreadCounts {
  if (!friendUserId) {
    return counts;
  }
  return { ...counts, [friendUserId]: (counts[friendUserId] || 0) + 1 };
}

export function clearFriendUnread(counts: FriendUnreadCounts, friendUserId: string): FriendUnreadCounts {
  if (!friendUserId || !counts[friendUserId]) {
    return counts;
  }
  const next = { ...counts };
  delete next[friendUserId];
  return next;
}

export function totalFriendUnread(counts: FriendUnreadCounts) {
  return Object.values(counts).reduce((total, count) => total + count, 0);
}

export function shouldCountIncomingFriendMessage(activeFriendUserId: string, senderUserId: string) {
  return Boolean(senderUserId) && activeFriendUserId !== senderUserId;
}

export function toolEventRefreshesCompanyDirectory(event: AgentEvent) {
  return event.type === 'tool.completed'
    && !event.isError
    && COMPANY_DIRECTORY_MUTATION_TOOLS.has(event.name);
}

export function agentSelectValueForConversation(activeAgentId: string, conversation: Conversation | null, pendingAgentId: string | null | undefined = '') {
  const agents = conversation?.participants || [];
  const pending = pendingAgentId || '';
  if (activeAgentId === GROUP_CHAT_ID && conversation) {
    return GROUP_CHAT_ID;
  }
  if (agents.some((agent) => agent.id === activeAgentId)) {
    return activeAgentId;
  }
  if (pending === GROUP_CHAT_ID && conversation) {
    return GROUP_CHAT_ID;
  }
  if (agents.some((agent) => agent.id === pending)) {
    return pending;
  }
  return agents[0]?.id || activeAgentId;
}

export function composerModelName(
  agents: Conversation['participants'],
  selectedAgentId: string,
  employees: Employee[],
  defaultModel: string,
) {
  if (selectedAgentId === GROUP_CHAT_ID) {
    return agents.length > 0 ? '按成员各自配置' : defaultModel.trim();
  }
  const participant = agents.find((agent) => agent.id === selectedAgentId);
  const employee = participant?.employeeId
    ? employees.find((item) => item.id === participant.employeeId)
    : undefined;
  return employee?.modelName?.trim() || defaultModel.trim();
}

export function nextDefaultTeamName(conversations: Conversation[]) {
  const teamNames = conversations
    .filter((conversation) => conversation.kind !== 'company')
    .map((conversation) => conversation.team.name.trim() || conversation.title.trim());
  const usedNames = new Set(teamNames);
  let number = teamNames.length + 1;
  while (usedNames.has(`团队${number}`)) {
    number += 1;
  }
  return `团队${number}`;
}

export function conversationHistoryAgentId(agentId: string) {
  return agentId && agentId !== GROUP_CHAT_ID ? agentId : undefined;
}

export function permissionRecordsForTarget(records: PermissionRecord[], conversationId: string, agentId: string) {
  if (!conversationId || !agentId) {
    return [];
  }
  return records.filter((record) => {
    const recordConversationId = record.request.conversationId || record.context.conversationId || '';
    if (recordConversationId !== conversationId) {
      return false;
    }
    if (agentId === GROUP_CHAT_ID) {
      return true;
    }
    const recordAgentId = record.request.agentId || record.context.agentId || '';
    return recordAgentId === agentId;
  });
}

export function conversationsWithEmployeeProfile(conversations: Conversation[], employee: Employee): Conversation[] {
  const appearance = employee.appearance?.trim();
  const customAppearanceImage = employee.customAppearanceImage?.trim() || '';
  return conversations.map((conversation) => {
    if (conversation.id !== employee.conversationId) {
      return conversation;
    }
    let changed = false;
    const participants = conversation.participants.map((participant) => {
      if (participant.id !== employee.participantId && participant.employeeId !== employee.id) {
        return participant;
      }
      const next = {
        ...participant,
        name: employee.name || participant.name,
        title: employee.title || participant.title,
        description: employee.description ?? participant.description,
        appearance: appearance || participant.appearance,
        customAppearanceImage,
        gender: employee.gender || participant.gender,
      };
      if (participant.name === next.name
        && participant.title === next.title
        && participant.description === next.description
        && participant.appearance === next.appearance
        && (participant.customAppearanceImage || '') === next.customAppearanceImage
        && participant.gender === next.gender) {
        return participant;
      }
      changed = true;
      return next;
    });
    return changed ? { ...conversation, participants } : conversation;
  });
}

export function officeSpeechFailureNotice(caught: unknown, fallback = '文字转语音失败，请稍后重试。') {
  const raw = caught instanceof Error ? caught.message : String(caught || '');
  const message = raw.replace(/^Error:\s*/i, '').trim();
  if (!message || message.includes('<!doctype') || message.includes('<html') || message === 'Failed to fetch') {
    return fallback;
  }
  return message;
}
