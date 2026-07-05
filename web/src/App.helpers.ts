import type { Conversation, Employee } from './types/events';

const GROUP_CHAT_ID = 'group';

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

export function conversationsWithEmployeeAppearance(conversations: Conversation[], employee: Employee): Conversation[] {
  const appearance = employee.appearance?.trim();
  const customAppearanceImage = employee.customAppearanceImage?.trim() || '';
  if (!appearance && !customAppearanceImage) {
    return conversations;
  }
  return conversations.map((conversation) => {
    if (conversation.id !== employee.conversationId) {
      return conversation;
    }
    let changed = false;
    const participants = conversation.participants.map((participant) => {
      if (participant.id !== employee.participantId && participant.employeeId !== employee.id) {
        return participant;
      }
      if (participant.appearance === appearance && (participant.customAppearanceImage || '') === customAppearanceImage) {
        return participant;
      }
      changed = true;
      return { ...participant, appearance, customAppearanceImage };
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
