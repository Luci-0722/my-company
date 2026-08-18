import { appendUniqueMessageItem, itemsForAgent } from './timelineMessageHelpers';
import { externalInputLabel, messageItemsForTurn, publicGroupMessageItem } from './turnTimelineItems';
import type { Message, TimelineItem } from './types/events';

const groupTrigger: Message = {
  id: 'trigger-agent-a',
  conversationId: 'conv-group',
  agentId: 'agent-a',
  role: 'user',
  content: '这个项目取消了，之前的内容也删掉吧',
  attachments: [],
  createdAt: '2026-08-04T06:13:00.000Z',
};
const source = { kind: 'human' as const, channel: 'group', sourceMessageId: 'public-group-message' };
const immediateGroupMessage = publicGroupMessageItem({ ...groupTrigger, id: 'public-group-message', agentId: 'group' });
if (immediateGroupMessage.kind !== 'group-message' || immediateGroupMessage.senderName !== '我' || immediateGroupMessage.direction !== 'outgoing') {
  throw new Error('群聊发送接口返回后必须立即显示为带头像的公开群消息');
}
const firstProjection = messageItemsForTurn(groupTrigger, source, 'agent-a');
const secondProjection = messageItemsForTurn({ ...groupTrigger, id: 'trigger-agent-b', agentId: 'agent-b' }, source, 'agent-b');
const deduped = [...firstProjection, ...secondProjection].filter((item, index, all) => all.findIndex((candidate) => candidate.id === item.id) === index);

const publicMessages = itemsForAgent(deduped, 'group').filter((item) => item.kind === 'group-message');
if (publicMessages.length !== 1 || publicMessages[0]?.id !== 'public-group-message' || publicMessages[0].direction !== 'outgoing') {
  throw new Error('群聊恢复必须只保留一条带成员样式的公开消息');
}

const agentATimeline: TimelineItem[] = itemsForAgent(deduped, 'agent-a');
const agentAInput = agentATimeline.find((item) => item.id === 'trigger-agent-a');
if (!agentAInput || agentAInput.kind !== 'message') {
  throw new Error('员工会话必须把群聊触发显示为右侧外部输入');
}
if (agentAInput.role !== 'system' || !agentAInput.externalInput || agentAInput.sourceLabel !== '收到群聊消息') {
  throw new Error(`员工私聊中的群聊触发必须使用右侧外部输入：${JSON.stringify(agentAInput)}`);
}
if (agentATimeline.some((item) => item.id === 'public-group-message')) {
  throw new Error('群聊公开消息不能串入员工私有时间线');
}

const agentTrigger = messageItemsForTurn({
  ...groupTrigger,
  id: 'agent-direct-trigger',
  notice: { channel: 'direct', senderName: '叶鑫', title: '发来一条消息', summary: '请确认仓库状态' },
}, { kind: 'agent', channel: 'direct', senderName: '叶鑫' }, 'agent-a', 'turn-agent-direct')[0];
if (agentTrigger.kind !== 'message' || agentTrigger.role !== 'system' || agentTrigger.sourceLabel !== '由叶鑫从员工私聊发来') {
  throw new Error('其他 Agent 的触发消息必须显示为带来源标记的右侧外部输入');
}
if (agentTrigger.turnId !== 'turn-agent-direct') {
  throw new Error('外部触发消息必须保留 turnId，供排队 run 在时间线中原子归组');
}

if (externalInputLabel({ kind: 'board', channel: 'board' }) !== '由看板触发') {
  throw new Error('看板派发的 Agent 轮次必须显示为由看板触发');
}

const injectedExternal: TimelineItem = {
  id: 'runtime-message-1',
  kind: 'message',
  role: 'system',
  content: '运行时收到的新消息',
  externalInput: true,
  sourceLabel: '由叶鑫从员工私聊发来',
};
const dedupedRuntimeMessage = appendUniqueMessageItem([injectedExternal], {
  ...groupTrigger,
  id: 'runtime-message-1',
  role: 'system',
  content: '运行时收到的新消息',
});
if (dedupedRuntimeMessage.length !== 1) {
  throw new Error('同一条运行时外部消息不得同时显示为注入事件和消息气泡');
}
