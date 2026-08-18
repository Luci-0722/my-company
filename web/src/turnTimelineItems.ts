import { messageToItem } from './timelineMessageHelpers';
import type { ConversationTurnSource, Message, TimelineItem } from './types/events';

export function externalInputLabel(source: ConversationTurnSource) {
  const sender = source.senderName?.trim() || (source.kind === 'human' ? '我' : '外部消息');
  if (source.channel === 'group' || source.channel === 'social_group') return '收到群聊消息';
  if (source.channel === 'company') return `由${sender}从跨公司通讯发来`;
  if (source.kind === 'agent') return `由${sender}从员工私聊发来`;
  if (source.kind === 'schedule') return '由定时任务触发';
  if (source.kind === 'board') return '由看板触发';
  if (source.kind === 'system_action') return '由系统操作触发';
  return `由${sender}发来`;
}

// publicGroupMessageItem 统一群聊公开消息在实时发送、SSE 和恢复快照中的投影。
export function publicGroupMessageItem(
  message: Message,
  source: ConversationTurnSource = { kind: 'human', channel: 'group', senderName: '我' },
): Extract<TimelineItem, { kind: 'group-message' }> {
  const base = messageToItem(message) as Extract<TimelineItem, { kind: 'message' }>;
  return {
    id: source.sourceMessageId || message.id,
    kind: 'group-message',
    content: base.content,
    attachments: base.attachments,
    senderName: source.senderName?.trim() || '我',
    senderAppearance: source.senderAppearance,
    direction: 'outgoing',
    agentId: 'group',
    turnId: message.turnId || undefined,
    createdAt: message.createdAt,
  };
}

// messageItemsForTurn 将同一触发输入投影到群聊公共时间线和员工私有时间线。
export function messageItemsForTurn(message: Message, source: ConversationTurnSource, turnAgentId?: string, turnId?: string): TimelineItem[] {
  const resolvedTurnId = turnId || message.turnId || undefined;
  const base = { ...messageToItem(message), turnId: resolvedTurnId } as Extract<TimelineItem, { kind: 'message' }>;
  if (source.kind === 'human' && source.channel !== 'group') {
    return [base];
  }
  const external: TimelineItem = {
    ...base,
    id: message.id,
    role: 'system',
    agentId: turnAgentId || base.agentId,
    externalInput: true,
    sourceLabel: externalInputLabel(source),
    sourceDetail: source.channel === 'group' || source.channel === 'social_group'
      ? [source.senderName?.trim(), source.channelName?.trim()].filter(Boolean).join(' · ')
      : undefined,
    sourceMessageId: source.sourceMessageId || message.id,
  };
  if (source.kind !== 'human' || source.channel !== 'group') {
    return [external];
  }
  return [{ ...publicGroupMessageItem(message, source), turnId: resolvedTurnId }, external];
}
