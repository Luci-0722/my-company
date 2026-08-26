import { createComposerQueuedMessage, enqueueComposerMessage, markQueuedMessageSending, moveQueuedMessage, removeQueuedMessage, queuedMessagesForTarget, queuedMessagesReadyForFlush, type ComposerQueuedMessage } from './composerQueue';
import { appendUniqueMessageItem, itemsForAgent } from './timelineMessageHelpers';
import type { Message, TimelineItem } from './types/events';

const queued: Record<string, ComposerQueuedMessage[]> = {};

const queuedMessage = createComposerQueuedMessage({
  conversationId: 'conv-1',
  agentId: 'agent-1',
  text: '补充检查 release 文案',
  attachments: [{ id: 'file-queued', type: 'local_file', path: '/tmp/排队文件.txt', name: '排队文件.txt', sizeBytes: 18 }],
});
const afterEnqueue = enqueueComposerMessage(queued, queuedMessage);

const targetQueue = queuedMessagesForTarget(afterEnqueue, 'conv-1', 'agent-1');
if (targetQueue.length !== 1 || targetQueue[0]?.status !== 'queued') {
  throw new Error('运行中发送应先进入当前会话和员工的发送队列');
}
if (targetQueue[0]?.id !== queuedMessage.id || targetQueue[0]?.createdAt !== queuedMessage.createdAt) {
  throw new Error('队列项必须在进入 React 状态更新前固定 ID 和创建时间');
}
if (targetQueue[0]?.attachments[0]?.type !== 'local_file' || targetQueue[0].attachments[0].path !== '/tmp/排队文件.txt') {
  throw new Error('排队发送必须保留本地文件引用');
}

const strictModeReplay = enqueueComposerMessage(queued, queuedMessage);
const replayedMessage = queuedMessagesForTarget(strictModeReplay, 'conv-1', 'agent-1')[0];
if (replayedMessage?.id !== queuedMessage.id || replayedMessage?.createdAt !== queuedMessage.createdAt) {
  throw new Error('重复计算入队状态时不能重新生成队列项身份');
}

const sending = markQueuedMessageSending(afterEnqueue, targetQueue[0].id);
if (queuedMessagesForTarget(sending, 'conv-1', 'agent-1')[0]?.status !== 'sending') {
  throw new Error('点击调整方向后队列项应进入发送中状态');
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
  throw new Error('调整方向成功后应移除对应队列项');
}

const timeline: TimelineItem[] = appendUniqueMessageItem([], deliveredMessage);
const afterConfirmation = appendUniqueMessageItem(timeline, deliveredMessage);
if (afterConfirmation.length !== 1) {
  throw new Error('message.added 确认事件不应重复追加调整方向的乐观气泡');
}

const afterDirectSendResponse = appendUniqueMessageItem(afterConfirmation, deliveredMessage);
if (afterDirectSendResponse.length !== 1) {
  throw new Error('直接发送响应和实时确认使用同一条消息时不应重复显示');
}

const flushLate = createComposerQueuedMessage({ conversationId: 'conv-1', agentId: 'agent-1', text: '排队较晚的消息', attachments: [] });
flushLate.createdAt = '2026-06-18T12:01:00Z';
const flushEarly = createComposerQueuedMessage({ conversationId: 'conv-1', agentId: 'agent-1', text: '排队较早的消息', attachments: [] });
flushEarly.createdAt = '2026-06-18T12:00:00Z';
const flushSending = createComposerQueuedMessage({ conversationId: 'conv-1', agentId: 'agent-1', text: '正在发送的消息', attachments: [] });
flushSending.createdAt = '2026-06-18T11:59:00Z';
const flushOtherAgent = createComposerQueuedMessage({ conversationId: 'conv-1', agentId: 'agent-2', text: '其他员工的消息', attachments: [] });

let flushState = enqueueComposerMessage({}, flushSending);
flushState = enqueueComposerMessage(flushState, flushLate);
flushState = enqueueComposerMessage(flushState, flushEarly);
flushState = enqueueComposerMessage(flushState, flushOtherAgent);
flushState = markQueuedMessageSending(flushState, flushSending.id);

let readyForFlush = queuedMessagesReadyForFlush(flushState, 'conv-1', 'agent-1', new Set([flushSending.id]));
if (readyForFlush.length !== 2 || readyForFlush[0]?.id !== flushLate.id || readyForFlush[1]?.id !== flushEarly.id) {
  throw new Error('运行结束后应按队列数组顺序 flush，并跳过发送中的队列项');
}

const movedUp = moveQueuedMessage(flushState, flushEarly.id, -1);
if (queuedMessagesForTarget(movedUp, 'conv-1', 'agent-1').map((item) => item.id).join(',') !== `${flushSending.id},${flushEarly.id},${flushLate.id}`) {
  throw new Error('上移应交换相邻队列项的位置');
}
const topBoundary = moveQueuedMessage(flushState, flushSending.id, -1);
if (topBoundary !== flushState) {
  throw new Error('队首继续上移必须保持原状态');
}
const bottomBoundary = moveQueuedMessage(flushState, flushOtherAgent.id, 1);
if (bottomBoundary !== flushState) {
  throw new Error('队尾继续下移必须保持原状态');
}

readyForFlush = queuedMessagesReadyForFlush(movedUp, 'conv-1', 'agent-1', new Set([flushSending.id]));
if (readyForFlush.length !== 2 || readyForFlush[0]?.id !== flushEarly.id || readyForFlush[1]?.id !== flushLate.id) {
  throw new Error('手动排序后 flush 顺序应跟随用户调整的顺序');
}
if (queuedMessagesReadyForFlush(flushState, 'conv-1', 'agent-2', new Set()).length !== 1) {
  throw new Error('flush 应只处理当前会话和当前员工的队列项');
}
if (queuedMessagesReadyForFlush(flushState, null, 'agent-1', new Set()).length !== 0) {
  throw new Error('缺少会话或员工时不应触发 flush');
}

const streamedAssistant: TimelineItem[] = [{
  id: 'assistant-run-1',
  kind: 'message',
  role: 'assistant',
  content: '路总在问我是否在，简单回复就好。',
  thinkingContent: '路总在问我是否在，简单回复就好。',
  showingThinking: true,
  runId: 'run-1',
  runStatus: 'running',
}];
const persistedAssistant: Message = {
  id: 'msg-assistant-1',
  conversationId: 'conv-1',
  agentId: 'agent-1',
  role: 'assistant',
  content: '在，路总。有什么事？',
  reasoningContent: '路总在问我是否在，简单回复就好。',
  runId: 'run-1',
  attachments: [],
  createdAt: '2026-08-04T06:08:45Z',
};
const reconciledAssistant = appendUniqueMessageItem(streamedAssistant, persistedAssistant);
if (reconciledAssistant.length !== 1) {
  throw new Error('持久化 assistant 消息必须替换同 Run 的临时流式消息');
}
const reconciledItem = reconciledAssistant[0];
if (reconciledItem.kind !== 'message' || reconciledItem.id !== persistedAssistant.id || reconciledItem.content !== persistedAssistant.content || reconciledItem.showingThinking) {
  throw new Error('替换后必须保留正式回复并退出临时思考展示状态');
}

const mixedTimeline: TimelineItem[] = [
  { id: 'msg-user', kind: 'message', role: 'user', content: '请检查', agentId: 'agent-1' },
  { id: 'tool-agent-2', kind: 'tool', runId: 'run-2', toolCallId: 'call-2', name: 'bash', status: 'completed', arguments: { command: 'pwd' }, resultSummary: '其他员工的结果', agentId: 'agent-2' },
  { id: 'tool-unscoped', kind: 'tool', runId: 'run-old', toolCallId: 'call-old', name: 'bash', status: 'completed', arguments: { command: 'cat secret' }, resultSummary: '缺少员工归属的旧结果' },
];

const agentTimeline = itemsForAgent(mixedTimeline, 'agent-1', false);
if (agentTimeline.some((item) => item.id === 'tool-agent-2' || item.id === 'tool-unscoped')) {
  throw new Error('多员工聊天视图不能显示其他员工或缺少归属的工具卡片');
}

const singleAgentTimeline = itemsForAgent(mixedTimeline, 'agent-1', true);
if (!singleAgentTimeline.some((item) => item.id === 'tool-unscoped')) {
  throw new Error('单员工会话仍应保留旧的无归属工具卡片');
}
