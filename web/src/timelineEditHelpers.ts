import type { ConversationTurnSnapshot, Message, MessageAttachment, PluginMention, TimelineItem } from './types/events';

/**
 * 中断用户消息内联编辑的判定与内容构建 helper。
 * 规则：仅"最新 cancelled 本地 human chat user 消息"可编辑。
 * - turn.status === 'cancelled'（中断）
 * - turn.source.kind === 'human'（本地真人输入）
 * - turn.source.channel === 'chat'（聊天窗口，非 group/external/schedule/board）
 * - turn.agentId === 当前所选 agent（只编辑当前会话对应 agent 的最新 turn）
 * - 取这些可编辑 turn 中 createdAt 最新的一个
 */

/** 判断一个 turn 是否属于可编辑的本地 human chat 轮次。 */
export function isEditableHumanChatTurn(turn: ConversationTurnSnapshot, agentId?: string): boolean {
  if (turn.status !== 'cancelled') {
    return false;
  }
  if (turn.source.kind !== 'human') {
    return false;
  }
  if (turn.source.channel !== 'chat') {
    return false;
  }
  if (agentId && turn.agentId !== agentId) {
    return false;
  }
  return true;
}

/** 稳定排序：按 createdAt 升序（早→晚），同时间按 id 升序。 */
function isAfter(left: ConversationTurnSnapshot, right: ConversationTurnSnapshot): boolean {
  if (left.createdAt !== right.createdAt) {
    return left.createdAt > right.createdAt;
  }
  return left.id > right.id;
}

/**
 * 找出当前 agent 的最新整体 turn（按 createdAt + id 稳定取最晚）。
 * 注意：必须先取最新整体 turn，再判断它是否可编辑；
 * 否则当最新 turn 已 completed/queued 时，会错误地允许编辑旧 cancelled turn。
 */
export function latestTurn(turns: ConversationTurnSnapshot[], agentId?: string): ConversationTurnSnapshot | null {
  let latest: ConversationTurnSnapshot | null = null;
  for (const turn of turns) {
    if (agentId && turn.agentId !== agentId) {
      continue;
    }
    if (!latest || isAfter(turn, latest)) {
      latest = turn;
    }
  }
  return latest;
}

/** 从 turn 快照列表中找出最新可编辑 turnId；没有则返回 null。 */
export function computeEditableTurnId(turns: ConversationTurnSnapshot[], agentId?: string): string | null {
  const latest = latestTurn(turns, agentId);
  if (!latest || !isEditableHumanChatTurn(latest, agentId)) {
    return null;
  }
  return latest.id;
}

/** 从 turn 快照中找出最新可编辑 turn 的触发 user 消息；没有则返回 null。 */
export function findEditableMessage(turns: ConversationTurnSnapshot[], agentId?: string): Message | null {
  const latest = latestTurn(turns, agentId);
  if (!latest || !isEditableHumanChatTurn(latest, agentId)) {
    return null;
  }
  // 优先用 triggerMessageId 精确匹配；否则回退到该 turn 内第一条 user 消息
  const triggerId = latest.triggerMessageId;
  const candidates = latest.items
    .filter((item): item is typeof item & { message: Message } => item.kind === 'message' && Boolean(item.message))
    .map((item) => item.message);
  const byTrigger = triggerId ? candidates.find((message) => message.id === triggerId) : undefined;
  if (byTrigger && byTrigger.role === 'user') {
    return byTrigger;
  }
  return candidates.find((message) => message.role === 'user') ?? null;
}

/** 判断 TimelineItem 是否为可编辑入口候选（user 本地消息且 turnId 匹配）。 */
export function isEditableUserMessage(item: TimelineItem, editableTurnId: string | null): boolean {
  if (!editableTurnId || item.kind !== 'message') {
    return false;
  }
  if (item.role !== 'user') {
    return false;
  }
  if (item.turnId !== editableTurnId) {
    return false;
  }
  // 外部/员工输入不可编辑（本地 human chat 用户消息不带这些来源标记）
  if (item.senderKind === 'external_chairman' || item.senderKind === 'employee') {
    return false;
  }
  return true;
}

/** 构建可编辑内容：保留原文本；附件与插件引用以只读 chips 展示并保留元数据（不修改文本）。 */
export function buildEditableContent(message: Message): {
  text: string;
  pluginMentions: PluginMention[];
  attachments: MessageAttachment[];
} {
  const pluginMentions = Array.isArray(message.pluginMentions) ? message.pluginMentions : [];
  const attachments = Array.isArray(message.attachments) ? message.attachments : [];
  return { text: message.content ?? '', pluginMentions, attachments };
}
