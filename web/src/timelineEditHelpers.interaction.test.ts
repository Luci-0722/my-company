// @ts-nocheck
import { readFileSync } from 'node:fs';
import {
  buildEditableContent,
  computeEditableTurnId,
  findEditableMessage,
  isEditableHumanChatTurn,
  latestTurn,
} from './timelineEditHelpers';

function assert(condition: unknown, message: string) {
  if (!condition) throw new Error(message);
}

function makeTurn(overrides = {}) {
  return {
    id: 'turn-1',
    conversationId: 'conv-1',
    agentId: 'agent-001',
    source: { kind: 'human', channel: 'chat' },
    status: 'cancelled',
    createdAt: '2026-08-24T09:00:00.000Z',
    items: [],
    runs: [],
    ...overrides,
  };
}

// ============ 1. isEditableHumanChatTurn 资格判断 ============
assert(isEditableHumanChatTurn(makeTurn()), 'cancelled + human + chat 应可编辑');
assert(!isEditableHumanChatTurn(makeTurn({ status: 'completed' })), 'completed 不可编辑');
assert(!isEditableHumanChatTurn(makeTurn({ status: 'running' })), 'running 不可编辑');
assert(!isEditableHumanChatTurn(makeTurn({ source: { kind: 'agent', channel: 'chat' } })), 'agent 来源不可编辑');
assert(!isEditableHumanChatTurn(makeTurn({ source: { kind: 'external', channel: 'chat' } })), 'external 来源不可编辑');
assert(!isEditableHumanChatTurn(makeTurn({ source: { kind: 'human', channel: 'group' } })), 'group channel 不可编辑');
assert(!isEditableHumanChatTurn(makeTurn({ source: { kind: 'human', channel: 'schedule' } })), 'schedule channel 不可编辑');
assert(!isEditableHumanChatTurn(makeTurn({ source: { kind: 'human', channel: 'board' } })), 'board channel 不可编辑');
assert(isEditableHumanChatTurn(makeTurn(), 'agent-001'), 'agentId 匹配可编辑');
assert(!isEditableHumanChatTurn(makeTurn(), 'agent-002'), 'agentId 不匹配不可编辑');

// ============ 2. latestTurn 取最新整体 turn ============
const olderCancelled = makeTurn({ id: 'turn-old', createdAt: '2026-08-24T08:00:00.000Z' });
const newerCompleted = makeTurn({ id: 'turn-new', createdAt: '2026-08-24T09:30:00.000Z', status: 'completed' });
assert(latestTurn([olderCancelled, newerCompleted], 'agent-001')?.id === 'turn-new', '最新整体 turn 应是 completed 的新 turn');
assert(latestTurn([newerCompleted, olderCancelled], 'agent-001')?.id === 'turn-new', '乱序也应选最新');

// 稳定 tie-break：同 createdAt 按 id 升序取更晚
const tieA = makeTurn({ id: 'a', createdAt: '2026-08-24T09:00:00.000Z' });
const tieB = makeTurn({ id: 'b', createdAt: '2026-08-24T09:00:00.000Z' });
assert(latestTurn([tieA, tieB], 'agent-001')?.id === 'b', '同时间按 id 升序取更晚');

// 按 agent 过滤
assert(latestTurn([makeTurn({ agentId: 'agent-001' }), makeTurn({ id: 'other', agentId: 'agent-002' })], 'agent-001')?.id === 'turn-1', 'latestTurn 应按 agent 过滤');

// ============ 3. computeEditableTurnId 关键资格回归 ============
// 最新 turn 是 completed，旧 cancelled 不应可编辑
const turnsWithNewerCompleted = [olderCancelled, newerCompleted];
assert(computeEditableTurnId(turnsWithNewerCompleted, 'agent-001') === null, '最新 turn 是 completed 时不能编辑旧 cancelled（关键 bug 回归）');

// 最新 turn 是 cancelled human chat 时可编辑
const turnsLatestCancelled = [newerCompleted, olderCancelled];
const shuffled = [olderCancelled, makeTurn({ id: 'mid', createdAt: '2026-08-24T08:30:00.000Z', status: 'completed' }), makeTurn({ id: 'newest', createdAt: '2026-08-24T09:15:00.000Z', status: 'cancelled' })];
assert(computeEditableTurnId(shuffled, 'agent-001') === 'newest', '最新 cancelled human chat turn 应可编辑');

// 空列表
assert(computeEditableTurnId([], 'agent-001') === null, '空列表不可编辑');

// 最新 turn 是 agent 来源不可编辑
const turnsLatestAgent = [makeTurn({ id: 'latest-agent', createdAt: '2026-08-24T10:00:00.000Z', source: { kind: 'agent', channel: 'chat' }, status: 'cancelled' })];
assert(computeEditableTurnId(turnsLatestAgent, 'agent-001') === null, '最新 agent 来源 turn 不可编辑');

// ============ 4. findEditableMessage ============
const userMessage = { id: 'msg-1', role: 'user', content: '原始内容', turnId: 'turn-1', attachments: [], conversationId: 'conv-1', agentId: 'agent-001', createdAt: '2026-08-24T09:00:00.000Z' };
const turnWithMessage = makeTurn({
  id: 'turn-msg',
  triggerMessageId: 'msg-1',
  items: [{ id: 'msg-1', kind: 'message', turnId: 'turn-msg', sequence: 0, message: userMessage }],
});
assert(findEditableMessage([turnWithMessage], 'agent-001')?.id === 'msg-1', 'findEditableMessage 应返回最新可编辑 turn 的 user 消息');

// 最新 turn 非 cancelled → 找不到
const turnCompletedWithMessage = makeTurn({
  id: 'turn-completed',
  status: 'completed',
  createdAt: '2026-08-24T10:00:00.000Z',
  triggerMessageId: 'msg-2',
  items: [{ id: 'msg-2', kind: 'message', turnId: 'turn-completed', sequence: 0, message: { ...userMessage, id: 'msg-2', turnId: 'turn-completed' } }],
});
assert(findEditableMessage([turnWithMessage, turnCompletedWithMessage], 'agent-001') === null, '最新 completed turn 不应找到可编辑消息');

// 无 message items → null
assert(findEditableMessage([makeTurn({ items: [] })], 'agent-001') === null, '无 user 消息时返回 null');

// ============ 5. buildEditableContent 保留原文本与元数据，不追加 token ============
const richMessage = {
  ...userMessage,
  content: '你好世界',
  attachments: [
    { id: 'att-1', name: 'pic.png', type: 'image', mimeType: 'image/png', dataUrl: 'data:image/png;base64,xxx' },
    { id: 'file-1', name: '计划.md', type: 'local_file', path: '/tmp/计划.md', sizeBytes: 12 },
  ],
  pluginMentions: [{ kind: 'plugin', pluginId: 'p1', pluginName: '插件一' }],
};
const content = buildEditableContent(richMessage);
assert(content.text === '你好世界', '文本应保持原样，不追加 @token');
assert(content.attachments.length === 2, '应保留原图片和文件附件');
assert(content.attachments[0].id === 'att-1', '图片附件元数据完整');
assert(content.attachments[1].type === 'local_file' && content.attachments[1].path === '/tmp/计划.md', '本地文件路径元数据完整');
assert(content.pluginMentions.length === 1, '应保留原插件引用');
assert(content.pluginMentions[0].pluginName === '插件一', '插件引用元数据完整');

// ============ 6. 组件源码检查（文案/提交/保留） ============
const editorSource = readFileSync(new URL('./components/InlineMessageEditor.tsx', import.meta.url), 'utf8');
const timelineSource = readFileSync(new URL('./components/ChatTimeline.tsx', import.meta.url), 'utf8');
const appSource = readFileSync(new URL('./App.tsx', import.meta.url), 'utf8');
const clientSource = readFileSync(new URL('./api/client.ts', import.meta.url), 'utf8');
const helpersSource = readFileSync(new URL('./timelineEditHelpers.ts', import.meta.url), 'utf8');

for (const value of ['重新发送', '将丢弃本轮对话记录；已经执行的文件修改和外部操作不会自动回滚']) {
  if (!editorSource.includes(value)) {
    throw new Error(`编辑器缺少文案：${value}`);
  }
}
assert(!editorSource.includes('⚠️') && !editorSource.includes('🖼') && !editorSource.includes('🔫'), '编辑提示不应包含 emoji');
assert(editorSource.includes("!content && attachments.length === 0"), '仅在文本和附件都为空时才应拒绝重新发送');
assert(editorSource.includes("!text.trim() && attachments.length === 0"), '附件消息应保持重新发送按钮可用');
for (const value of ['attachments', 'pluginMentions', 'onError', 'onCancel']) {
  if (!editorSource.includes(value)) {
    throw new Error(`编辑器缺少保留/失败处理逻辑：${value}`);
  }
}
for (const value of ['message-inline-editor-file', 'formatFileSize(attachment.sizeBytes)', 'parentPath(attachment.path)']) {
  if (!editorSource.includes(value)) {
    throw new Error(`重写编辑器缺少本地文件卡片信息：${value}`);
  }
}
for (const value of ['attachments', 'pluginMentions']) {
  if (!clientSource.includes(`rewriteTurn`)) {
    throw new Error(`client 缺少 rewriteTurn：${value}`);
  }
}
if (!clientSource.includes('attachments: attachments.map')) {
  throw new Error('rewriteTurn 必须提交原 attachments');
}
if (!helpersSource.includes('latestTurn')) {
  throw new Error('helper 必须实现 latestTurn 最新整体 turn 判定');
}
if (!appSource.includes("event.type === 'run.cancelled'")
  || !appSource.includes("refreshEditableMessageAfterCancellation(conversationId, agentId, 'active')")
  || !appSource.includes("refreshEditableMessageAfterCancellation(conversationId, agentId, 'office')")) {
  throw new Error('run 中断后必须立即刷新主会话与员工会话的可编辑消息入口');
}
if (!timelineSource.includes('editableMessage')) {
  throw new Error('ChatTimeline 缺少 editableMessage 接线');
}
for (const value of ['onEditError', 'onTurnRewritten', 'onRewriteTurn']) {
  if (!timelineSource.includes(value)) {
    throw new Error(`ChatTimeline 缺少 ${value} 接线`);
  }
}

console.log('timelineEditHelpers + InlineMessageEditor interaction tests passed');
