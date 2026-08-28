// @ts-nocheck
import { readFileSync } from 'node:fs';

import {
  agentMessageNoticeText,
  agentSelectValueForConversation,
  clearFriendUnread,
  composerModelName,
  conversationHistoryAgentId,
  conversationsWithEmployeeProfile,
  incrementFriendUnread,
  nextDefaultTeamName,
  normalizeFriendUnreadCounts,
  officeSpeechFailureNotice,
  permissionRecordsForTarget,
  shouldCountIncomingFriendMessage,
  toolEventRefreshesCompanyDirectory,
  totalFriendUnread,
} from './App.helpers';
import type { AgentEvent, Conversation, Employee, PermissionRecord } from './types/events';

const appSource = readFileSync(new URL('./App.tsx', import.meta.url), 'utf8');

if (appSource.includes('deleteTeamForgetMemory')
  || appSource.includes('同时忘记这个会话产生的长期记忆')
  || !appSource.includes('deleteConversationById(deleteTeamConfirmation.id)')) {
  throw new Error('解散团队时不应向用户暴露长期记忆删除选项');
}

if (!appSource.includes("setCommunicationWorkspaceTab('files')")
  || !appSource.includes("setTeamHomeTab('files')")
  || !appSource.includes('onOpenWorkspaceFileReference={officeChatQueueConversationId && officeChatWorkspacePath')
  || !appSource.includes('selectConversation(officeChatQueueConversationId, officeChatSelectedAgentId)')
  || !appSource.includes("&& communicationScope === 'internal'\n    ) {\n      setCommunicationWorkspaceTab('files');")
  || appSource.includes("&& activeConversation?.kind !== 'company'\n    ) {\n      setCommunicationWorkspaceTab('files');")) {
  throw new Error('代码引用应从内部聊天进入当前会话文件面板，并在跨会话时先切换到引用所属会话');
}

if (!appSource.includes("const showFloatingContextCompression = compressing && sessionView === 'workspace'")
  || appSource.includes('{compressing && <div className="team-floating-compact"')) {
  throw new Error('上下文压缩浮层不应显示在董事长办公室等办公室场景里，只能显示在工作台视图');
}

const directAgentMessage = agentMessageNoticeText(JSON.stringify({
  type: 'agent_message_notice',
  system_message: '收到来自 “傅舟” 的消息。',
  content: '请检查登录流程。',
  metadata: {
    need_reply: true,
    instruction: '必须使用 send_message 回复发送方，target_id=0007。',
  },
}));
if (directAgentMessage !== '收到来自 “傅舟” 的消息。\n请检查登录流程。\n必须使用 send_message 回复发送方，target_id=0007。') {
  throw new Error(`员工消息时间线没有直接展示正文和回复要求：${directAgentMessage}`);
}

if (agentMessageNoticeText('{"type":"other"}') !== null) {
  throw new Error('非员工消息不应按内部消息格式展示');
}

const groupMessage = agentMessageNoticeText(JSON.stringify({
  type: 'agent_message_notice',
  system_message: '群聊收到一条消息。',
  content: '请大家确认排期。',
  metadata: { need_reply: true },
}));
if (groupMessage !== '群聊收到一条消息。\n请大家确认排期。\n发送方需要你回复。') {
  throw new Error(`群聊消息没有展示回复要求：${groupMessage}`);
}

const conversations: Conversation[] = [
  {
    id: 'conv-a',
    title: '开发团队',
    threadId: 'thread-a',
    team: { teamTemplateId: 'T0001', name: '开发团队', leaderAgentType: '001', agentTypes: [] },
    participants: [
      { id: 'agent-a', employeeId: '0007', type: '001', name: '傅舟', joinedAt: '', appearance: 'style-02' },
      { id: 'agent-b', employeeId: '0008', type: '001', name: '林夕', joinedAt: '', appearance: 'style-03' },
    ],
    workspacePath: '',
    reasoningEffort: '',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'conv-b',
    title: '运营团队',
    threadId: 'thread-b',
    team: { teamTemplateId: 'T0002', name: '运营团队', leaderAgentType: '001', agentTypes: [] },
    participants: [
      { id: 'agent-c', employeeId: '0009', type: '001', name: '南星', joinedAt: '', appearance: 'style-04' },
    ],
    workspacePath: '',
    reasoningEffort: '',
    createdAt: '',
    updatedAt: '',
  },
];

if (nextDefaultTeamName([
  { ...conversations[0], team: { ...conversations[0].team, name: '团队1' } },
  { ...conversations[1], team: { ...conversations[1].team, name: '团队3' } },
]) !== '团队4') {
  throw new Error('新建团队应提示未占用的下一个临时顺序名称');
}

function pendingPermission(id: string, conversationId?: string, agentId?: string): PermissionRecord {
  return {
    request: {
      id,
      runId: `run-${id}`,
      conversationId,
      agentId,
      toolCall: { id: `call-${id}`, name: 'bash' },
      toolSpec: { name: 'bash', description: '执行命令', permissionMode: 'ask' },
      workspacePath: '',
      createdAt: '',
    },
    status: 'pending',
    context: {},
  };
}

const permissionRecords = [
  pendingPermission('permission-a', 'conv-a', 'agent-a'),
  pendingPermission('permission-b', 'conv-a', 'agent-b'),
  pendingPermission('permission-c', 'conv-b', 'agent-c'),
  pendingPermission('permission-unknown'),
];

if (permissionRecordsForTarget(permissionRecords, 'conv-a', 'agent-a').map((record) => record.request.id).join(',') !== 'permission-a') {
  throw new Error('员工输入区只能显示当前会话、当前员工的权限申请');
}
if (permissionRecordsForTarget(permissionRecords, 'conv-a', 'agent-b').map((record) => record.request.id).join(',') !== 'permission-b') {
  throw new Error('切换员工时必须同步切换输入区权限申请');
}
if (permissionRecordsForTarget(permissionRecords, 'conv-a', 'group').map((record) => record.request.id).join(',') !== 'permission-a,permission-b') {
  throw new Error('群聊输入区应显示当前会话内所有员工的权限申请');
}
if (permissionRecordsForTarget(permissionRecords, '', 'agent-a').length !== 0) {
  throw new Error('缺少当前会话时不能内联显示全局权限申请');
}

const updatedEmployee: Employee = {
  id: '0007',
  sourceTemplateId: '001',
  participantId: 'agent-a',
  conversationId: 'conv-a',
  workspacePath: '',
  teamId: 'T0001',
  teamName: '开发团队',
  name: '傅舟新名',
  title: '通用工程师',
  role: 'employee',
  status: 'active',
  appearance: 'style-06',
  modelName: 'anthropic/claude-sonnet-4-6',
  createdAt: '',
  updatedAt: '',
};

const updatedConversations = conversationsWithEmployeeProfile(conversations, updatedEmployee);

if (updatedConversations[0]?.participants[0]?.appearance !== 'style-06') {
  throw new Error('员工整容成功后应同步更新办公室会话参与者形象，返回办公室不能依赖刷新页面');
}

if (updatedConversations[0]?.participants[0]?.name !== '傅舟新名') {
  throw new Error('员工改名后应立即同步更新通讯成员列表');
}

if (updatedConversations[0]?.participants[1]?.appearance !== 'style-03') {
  throw new Error('同步员工整容结果时不应影响同会话里的其他员工形象');
}

if (updatedConversations[1] !== conversations[1]) {
  throw new Error('同步员工整容结果时不应改动无关会话对象');
}

if (composerModelName(conversations[0].participants, 'agent-a', [updatedEmployee], 'openai/gpt-5.2') !== 'anthropic/claude-sonnet-4-6') {
  throw new Error('输入框下方应优先展示当前员工自己的模型');
}

if (composerModelName(conversations[0].participants, 'agent-b', [updatedEmployee], 'openai/gpt-5.2') !== 'openai/gpt-5.2') {
  throw new Error('员工没有单独配置模型时应展示公司默认模型');
}

if (composerModelName(conversations[0].participants, 'group', [updatedEmployee], 'openai/gpt-5.2') !== '按成员各自配置') {
  throw new Error('群聊输入框不能误报为某一名员工的模型');
}

const pendingAgentSelection = agentSelectValueForConversation('', conversations[0], 'agent-b');

if (pendingAgentSelection !== 'agent-b') {
  throw new Error('跨团队打开员工聊天时，应先保留待选员工，不能短暂回落到团队第一个成员造成会话闪烁');
}

if (conversationHistoryAgentId('agent-b') !== 'agent-b') {
  throw new Error('员工私聊历史必须使用员工 agentId 独立分页');
}

if (conversationHistoryAgentId('group') !== undefined) {
  throw new Error('群聊历史依赖多个员工运行事件，不能按 group 过滤后丢失消息');
}

if (officeSpeechFailureNotice(new Error('Error: 文字转语音失败，请稍后重试。')) !== '文字转语音失败，请稍后重试。') {
  throw new Error('秘书语音失败提示应使用轻量中文文案，不应保留 Error 前缀');
}

if (officeSpeechFailureNotice('<!doctype html>bad gateway') !== '文字转语音失败，请稍后重试。') {
  throw new Error('秘书语音失败提示不应暴露后端 HTML 响应');
}

const restoredFriendUnread = normalizeFriendUnreadCounts({ 'friend-a': 2.8, 'friend-b': -1, 'friend-c': '3' });
if (JSON.stringify(restoredFriendUnread) !== JSON.stringify({ 'friend-a': 2 })) {
  throw new Error('恢复好友未读数时应忽略无效值并取整数');
}

const incrementedFriendUnread = incrementFriendUnread(restoredFriendUnread, 'friend-b');
if (totalFriendUnread(incrementedFriendUnread) !== 3) {
  throw new Error('收到好友消息后入口未读总数应增加');
}

if (clearFriendUnread(incrementedFriendUnread, 'friend-a')['friend-a']) {
  throw new Error('打开好友会话后应清除该好友的未读数');
}

if (shouldCountIncomingFriendMessage('friend-a', 'friend-a')) {
  throw new Error('正在查看的好友发来消息时不应显示未读红点');
}

if (!shouldCountIncomingFriendMessage('', 'friend-a')) {
  throw new Error('公司外通讯未打开对应好友时收到消息必须显示未读红点');
}

for (const name of ['create_team', 'delete_team', 'recruit_employee']) {
  const event: AgentEvent = {
    type: 'tool.completed',
    runId: `run-${name}`,
    toolCallId: `call-${name}`,
    name,
    resultSummary: '{}',
  };
  if (!toolEventRefreshesCompanyDirectory(event)) {
    throw new Error(`${name} 成功后必须刷新公司成员目录`);
  }
}

const failedTeamCreation: AgentEvent = {
  type: 'tool.completed',
  runId: 'run-create-failed',
  toolCallId: 'call-create-failed',
  name: 'create_team',
  resultSummary: '团队名称已存在',
  isError: true,
};
if (toolEventRefreshesCompanyDirectory(failedTeamCreation)) {
  throw new Error('创建团队失败时不应刷新公司成员目录');
}

const cancelledRecruitment: AgentEvent = {
  type: 'tool.cancelled',
  runId: 'run-recruit-cancelled',
  toolCallId: 'call-recruit-cancelled',
  name: 'recruit_employee',
  resultSummary: '已取消',
};
if (toolEventRefreshesCompanyDirectory(cancelledRecruitment)) {
  throw new Error('招聘员工取消时不应刷新公司成员目录');
}

const readOnlyTool: AgentEvent = {
  type: 'tool.completed',
  runId: 'run-list-teams',
  toolCallId: 'call-list-teams',
  name: 'list_teams',
  resultSummary: '{}',
};
if (toolEventRefreshesCompanyDirectory(readOnlyTool)) {
  throw new Error('只读团队工具完成时不应刷新公司成员目录');
}
