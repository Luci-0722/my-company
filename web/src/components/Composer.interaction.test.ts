// @ts-nocheck
import { readFileSync } from 'node:fs';
import { composerDraftKey, readComposerDraft, writeComposerDraft } from '../utils/composerDrafts';
import { composerSuggestionsKey, composerSuggestionText } from './Composer';

const teamHomeCss = readFileSync(new URL('../styles/team-home.css', import.meta.url), 'utf8');
const responsiveCss = readFileSync(new URL('../styles/responsive.css', import.meta.url), 'utf8');
const composerSource = readFileSync(new URL('./Composer.tsx', import.meta.url), 'utf8');
const appSource = readFileSync(new URL('../App.tsx', import.meta.url), 'utf8');
const slashCommandSource = readFileSync(new URL('../utils/composerSlashCommands.ts', import.meta.url), 'utf8');

for (const value of ['onOpenApprovalCenter', 'onApprovePermission', 'onRejectPermission', "resolvePendingPermission('approve')", "resolvePendingPermission('reject')"]) {
  if (!composerSource.includes(value)) {
    throw new Error(`Composer 缺少输入区审批交互：${value}`);
  }
}

if (composerSource.indexOf('composer-permission-queue') > composerSource.indexOf('<form className="composer"')) {
  throw new Error('待审批操作必须位于会话底部、输入框上方，不能混入输入工具栏');
}

if (!responsiveCss.includes('grid-area: approval;') || !responsiveCss.includes('justify-content: flex-end;')) {
  throw new Error('待审批操作必须使用独立、紧凑的会话底部布局');
}

if (!teamHomeCss.includes('"approval"')) {
  throw new Error('员工会话必须为审批操作保留独立网格行');
}

for (const value of ['pendingPermissions={pendingPermissions}', 'onApprovePermission={approveToolPermission}', 'onRejectPermission={rejectToolPermission}']) {
  if (!appSource.includes(value)) {
    throw new Error(`App 缺少 Composer 审批接线：${value}`);
  }
}

if (!slashCommandSource.includes("name: 'compress'") || !slashCommandSource.includes("label: '压缩上下文'")) {
  throw new Error('斜杠菜单必须提供 /compress 命令');
}

if (/\.employee-chat-panel\s+\.composer\s+button(?:\s*,|\s*\{)/.test(teamHomeCss)) {
  throw new Error('员工聊天不能统一压缩全部输入区按钮，否则斜杠命令和技能会被裁掉');
}

const firstAgentDraftKey = composerDraftKey('conversation-a', 'agent-a');
const secondAgentDraftKey = composerDraftKey('conversation-a', 'agent-b');
const secondConversationDraftKey = composerDraftKey('conversation-b', 'agent-a');

if (composerSuggestionText('', '帮我招聘一个新员工') !== '帮我招聘一个新员工') {
  throw new Error('空草稿应直接填入提示文本');
}
if (composerSuggestionText('先确认岗位', '帮我招聘一个新员工') !== '先确认岗位\n帮我招聘一个新员工') {
  throw new Error('已有草稿时应追加提示文本');
}

const suggestionsKey = composerSuggestionsKey(['帮我招聘一个新员工', '让大家同步进度']);
if (suggestionsKey !== '帮我招聘一个新员工\u0000让大家同步进度') {
  throw new Error('快捷建议内容应生成稳定的关闭状态标识');
}

writeComposerDraft(firstAgentDraftKey, { text: '先帮我整理接口方案', attachments: [] });
writeComposerDraft(secondAgentDraftKey, { text: '你负责检查样式问题', attachments: [] });
writeComposerDraft(secondConversationDraftKey, { text: '另一个团队的草稿', attachments: [] });

if (readComposerDraft(firstAgentDraftKey).text !== '先帮我整理接口方案') {
  throw new Error('同一会话不同员工的输入草稿不应串台');
}

if (readComposerDraft(secondAgentDraftKey).text !== '你负责检查样式问题') {
  throw new Error('切回员工会话时应恢复该员工自己的草稿');
}

if (readComposerDraft(secondConversationDraftKey).text !== '另一个团队的草稿') {
  throw new Error('不同团队会话的输入草稿应独立保存');
}

writeComposerDraft(firstAgentDraftKey, { text: '', attachments: [] });

if (readComposerDraft(firstAgentDraftKey).text !== '') {
  throw new Error('发送或清空后不应继续保留旧草稿');
}
