import { appendUniqueMessageItem, enqueueComposerMessage, markQueuedMessageSending, removeQueuedMessage, queuedMessagesForTarget, type ComposerQueuedMessage } from './App';
import type { Message, TimelineItem } from './types/events';

const queued: Record<string, ComposerQueuedMessage[]> = {};

const afterEnqueue = enqueueComposerMessage(queued, {
  conversationId: 'conv-1',
  agentId: 'agent-1',
  text: '补充检查 release 文案',
  attachments: [],
});

const targetQueue = queuedMessagesForTarget(afterEnqueue, 'conv-1', 'agent-1');
if (targetQueue.length !== 1 || targetQueue[0]?.status !== 'queued') {
  throw new Error('运行中发送应先进入当前会话和员工的发送队列');
}

const sending = markQueuedMessageSending(afterEnqueue, targetQueue[0].id);
if (queuedMessagesForTarget(sending, 'conv-1', 'agent-1')[0]?.status !== 'sending') {
  throw new Error('点击立即发送后队列项应进入发送中状态');
}

const deliveredMessage: Message = {
  id: 'msg-inbox-1',
  conversationId: 'conv-1',
  agentId: 'agent-1',
  role: 'user',
  content: '补充检查 release 文案',
  attachments: [],
  createdAt: '2026-06-18T12:00:00Z',
};

const withoutQueuedItem = removeQueuedMessage(sending, targetQueue[0].id);
if (queuedMessagesForTarget(withoutQueuedItem, 'conv-1', 'agent-1').length !== 0) {
  throw new Error('立即发送成功后应移除对应队列项');
}

const timeline: TimelineItem[] = appendUniqueMessageItem([], deliveredMessage);
const afterConfirmation = appendUniqueMessageItem(timeline, deliveredMessage);
if (afterConfirmation.length !== 1) {
  throw new Error('message.added 确认事件不应重复追加立即发送的乐观气泡');
}
