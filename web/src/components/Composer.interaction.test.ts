// @ts-nocheck
import { readFileSync } from 'node:fs';
import { composerDraftKey, readComposerDraft, writeComposerDraft } from '../utils/composerDrafts';
import { appendVoiceTranscript, cacheUsageFromContext, clipboardHasFileCandidates, composerPrimaryAction, composerSuggestionsKey, composerSuggestionText, composerVoiceErrorMessage, formatComposerAttachmentSize, formatContextPercent, localFileParentPath, permissionArgumentsPreview, permissionArgumentsText, permissionResourceText } from './Composer';

const teamHomeCss = readFileSync(new URL('../styles/team-home.css', import.meta.url), 'utf8');
const responsiveCss = readFileSync(new URL('../styles/responsive.css', import.meta.url), 'utf8');
const composerSource = readFileSync(new URL('./Composer.tsx', import.meta.url), 'utf8');
if (composerSource.includes('记录本次详情') || composerSource.includes('composer-diagnostics')) {
  throw new Error('诊断详情开关不能占用聊天输入工具栏，应放在公司管理');
}
if ((composerSource.match(/consumeNextRunDiagnostics\(\)/g) || []).length !== 2) {
  throw new Error('文字发送和快捷语音发送都必须消费公司管理中设置的一次性诊断授权');
}
const appSource = readFileSync(new URL('../App.tsx', import.meta.url), 'utf8');
const slashCommandSource = readFileSync(new URL('../utils/composerSlashCommands.ts', import.meta.url), 'utf8');
const pixelOfficeSource = readFileSync(new URL('./PixelOfficeScene.tsx', import.meta.url), 'utf8');

for (const value of ['listPluginMentions', 'pluginMentionTrigger', 'plugin-mention-picker', 'pluginMentions: submittedMentions']) {
  if (!composerSource.includes(value)) {
    throw new Error(`Composer 缺少 @插件交互：${value}`);
  }
}

for (const value of ["startVoiceRecording('shortcut')", "startVoiceRecording('button')", 'appendVoiceTranscript', 'composer-voice-capture', 'composer-voice-wave', '正在转写', 'composer-voice-primary', 'voiceStartAbortRef.current?.abort()', 'onPointerDown={handleVoiceButtonPointerDown}', 'data-voice-active', 'data-error-active', 'role="alertdialog"']) {
  if (!composerSource.includes(value)) {
    throw new Error(`Composer 缺少波纹语音交互：${value}`);
  }
}
if (composerSource.includes('activeElement !== textareaRef.current')) {
  throw new Error('焦点在输入框时必须保留正常空格输入，不能触发语音');
}
if (appendVoiceTranscript('', '  请安排会议  ') !== '请安排会议') {
  throw new Error('空草稿应直接写入转写结果');
}
if (appendVoiceTranscript('先确认时间', '请安排会议') !== '先确认时间\n请安排会议') {
  throw new Error('点击麦克风的转写结果应追加到现有草稿');
}
if (appendVoiceTranscript('先确认时间', '   ') !== '先确认时间') {
  throw new Error('空转写结果不能改动现有草稿');
}
if (composerVoiceErrorMessage(new Error('没有识别到语音内容')) !== '' || composerVoiceErrorMessage(new Error('没有录到语音内容')) !== '') {
  throw new Error('没有录到或识别到语音时必须静默结束，不能弹出错误弹窗');
}
if (composerVoiceErrorMessage(new Error('实时语音连接失败，请稍后重试')) !== '实时语音连接失败，请稍后重试') {
  throw new Error('真实语音错误仍应保留面向用户的错误提示');
}
const primaryVoiceIndex = composerSource.lastIndexOf('composer-voice-primary');
const primarySendIndex = composerSource.lastIndexOf('className="composer-send"');
if (!(primaryVoiceIndex > composerSource.lastIndexOf('className="composer-spacer"') && primaryVoiceIndex < primarySendIndex)) {
  throw new Error('麦克风按钮必须位于发送按钮旁边');
}
if (composerPrimaryAction(true, false) !== 'stop') {
  throw new Error('运行中且输入为空时，主按钮必须显示停止');
}
if (composerPrimaryAction(true, true) !== 'send') {
  throw new Error('运行中输入文字或添加附件后，主按钮必须切换为发送');
}
if (composerPrimaryAction(false, false) !== 'send') {
  throw new Error('未运行时主按钮必须保留发送形态，并由禁用状态表达空输入');
}
if (!composerSource.includes("{primaryAction === 'stop' ? (")
  || composerSource.indexOf('className="composer-stop"') > composerSource.indexOf('className="composer-send"')) {
  throw new Error('停止和发送必须共用语音按钮右侧的同一个主按钮位置');
}
if (!pixelOfficeSource.includes('.composer[data-voice-active="true"]') || !appSource.includes('.composer[data-voice-active="true"]')) {
  throw new Error('语音录制中按 Esc 必须优先取消录音，不能退出公司通讯');
}
for (const value of ['dialoguePluginPickerOpen', 'selectDialoguePlugin', 'pluginMentions: activePluginMentions']) {
  if (!pixelOfficeSource.includes(value)) {
    throw new Error(`像素办公室快捷聊天缺少 @插件交互：${value}`);
  }
}
for (const value of ['queued.pluginMentions', 'pluginMentions: options.pluginMentions']) {
  if (!appSource.includes(value)) {
    throw new Error(`排队消息没有保留插件引用：${value}`);
  }
}

for (const value of ['onApprovePermission', 'onRejectPermission', "resolvePendingPermission('approve', 'once')", "resolvePendingPermission('approve', 'run')", "resolvePendingPermission('reject')", 'aria-expanded={permissionExpanded}', 'composer-permission-detail', '调用参数', '申请权限', '申请说明']) {
  if (!composerSource.includes(value)) {
    throw new Error(`Composer 缺少输入区审批交互：${value}`);
  }
}

if (composerSource.includes('onClick={onOpenApprovalCenter}')) {
  throw new Error('点击会话内权限申请必须原地展开详情，不能跳转审批中心');
}

if (composerSource.indexOf('composer-permission-queue') > composerSource.indexOf('<form className="composer"')) {
  throw new Error('待审批操作必须位于会话底部、输入框上方，不能混入输入工具栏');
}

if (!responsiveCss.includes('grid-area: approval;') || !responsiveCss.includes('.composer-permission-detail {')) {
  throw new Error('待审批操作必须使用独立、可展开的会话底部布局');
}

if (!teamHomeCss.includes('"approval"')) {
  throw new Error('员工会话必须为审批操作保留独立网格行');
}

for (const value of ['pendingPermissions={officeChatPendingPermissions}', 'onApprovePermission={approveToolPermission}', 'onRejectPermission={rejectToolPermission}']) {
  if (!appSource.includes(value)) {
    throw new Error(`App 缺少 Composer 审批接线：${value}`);
  }
}

if (!composerSource.includes('className="composer-model-control"')
  || !composerSource.includes('className="composer-model-trigger"')
  || !composerSource.includes('aria-label="切换模型和思考强度"')
  || !composerSource.includes('selectComposerModel')
  || !composerSource.includes('selectComposerReasoningEffort')
  || !appSource.includes('onModelConfigChange={officeChatEmployee ? updateOfficeChatModelConfig : undefined}')
  || !responsiveCss.includes('.composer-model-menu {')) {
  throw new Error('输入框工具栏必须支持切换当前员工的模型和思考强度');
}

const composerToolbarIndex = composerSource.indexOf('<div className="composer-toolbar"');
const contextUsageIndex = composerSource.indexOf('{contextUsageDetails && (', composerToolbarIndex);
const currentModelIndex = composerSource.indexOf('className="composer-model-control"', composerToolbarIndex);
const composerSpacerIndex = composerSource.indexOf('<div className="composer-spacer"', composerToolbarIndex);
if (!(composerToolbarIndex < contextUsageIndex && contextUsageIndex < currentModelIndex && currentModelIndex < composerSpacerIndex)) {
  throw new Error('当前模型必须位于输入框最下层工具栏，并紧跟在上下文占用百分比右侧');
}

const permissionRecord = {
  request: {
    toolCall: { arguments: { command: 'echo test', timeout: 30 } },
  },
};
if (permissionArgumentsPreview(permissionRecord as never) !== 'command: echo test · timeout: 30') {
  throw new Error('折叠权限申请必须直接展示参数摘要');
}
if (!permissionArgumentsText(permissionRecord as never).includes('"command": "echo test"')) {
  throw new Error('展开权限申请必须展示完整结构化参数');
}
if (permissionResourceText({ kind: 'filesystem', path: '/tmp/example', access: 'write', recursive: true }) !== '写入目录：/tmp/example') {
  throw new Error('权限申请必须清楚展示文件访问范围');
}
if (permissionResourceText({ kind: 'network', domain: '*.example.com' }) !== '访问网络：*.example.com') {
  throw new Error('权限申请必须清楚展示网络域名范围');
}

if (!slashCommandSource.includes("name: 'compress'") || !slashCommandSource.includes("label: '压缩上下文'")) {
  throw new Error('斜杠菜单必须提供 /compress 命令');
}

if (/\.employee-chat-panel\s+\.composer\s+button(?:\s*,|\s*\{)/.test(teamHomeCss)) {
  throw new Error('员工聊天不能统一压缩全部输入区按钮，否则斜杠命令和技能会被裁掉');
}

for (const value of ['grid-template-rows: minmax(0, 1fr) auto auto auto;', 'flex-direction: column;', '.employee-chat-panel .composer-attachments {', 'max-height: 126px;']) {
  if (!teamHomeCss.includes(value)) {
    throw new Error(`员工聊天输入区必须向上占用空间并限制附件高度：${value}`);
  }
}

for (const value of ['border-top: 2px solid var(--office-ui-line, #caa96f);', 'background: var(--office-ui-panel-2, #f1dfbd);', 'background: transparent;', 'padding: 0;']) {
  if (!teamHomeCss.includes(value)) {
    throw new Error(`员工聊天输入区必须使用外部聊天的单层底栏样式：${value}`);
  }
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

if (formatComposerAttachmentSize(76 * 1024) !== '76 KB') {
  throw new Error('待发送图片应显示与在线聊天一致的文件大小');
}

const cacheUsageBase = { output: 20, contextWindow: 1000, tokensLeft: 880, tokensLeftPercent: 88 };
if (cacheUsageFromContext({ ...cacheUsageBase, input: 100, cacheRead: 80 })?.rate !== 80) {
  throw new Error('缓存命中率应使用命中输入 token 除以本轮输入 token');
}
if (cacheUsageFromContext({ ...cacheUsageBase, input: 116_403, cacheRead: 116_224 })?.rate !== 99.8) {
  throw new Error('未完全命中时应保留一位小数，不能过度取整为 100%');
}
if (cacheUsageFromContext({ ...cacheUsageBase, input: 100_000, cacheRead: 99_958 })?.rate !== 99.9) {
  throw new Error('接近 100% 但未完全命中时最高只能显示 99.9%');
}
if (cacheUsageFromContext({ ...cacheUsageBase, input: 100, cacheRead: 100 })?.rate !== 100) {
  throw new Error('只有完全命中时才应显示 100%');
}
const zeroCacheUsage = cacheUsageFromContext({ ...cacheUsageBase, input: 100, cacheRead: 0 });
if (zeroCacheUsage?.rate !== 0 || zeroCacheUsage.tokens !== 0) {
  throw new Error('真实零命中必须展示 0% 和 0 token');
}
if (cacheUsageFromContext({ ...cacheUsageBase, input: 100 }) !== null) {
  throw new Error('供应商未返回缓存统计时必须隐藏缓存项');
}
if (cacheUsageFromContext({ ...cacheUsageBase, input: 0, cacheRead: 0 }) !== null) {
  throw new Error('本轮输入为零时必须隐藏缓存项');
}
if (cacheUsageFromContext({ ...cacheUsageBase, input: 100, cacheRead: 120 })?.rate !== 100) {
  throw new Error('异常缓存命中率必须限制在 100%');
}
if (formatContextPercent(0.33016204833984375) !== '0.3' || formatContextPercent(99.66983795166016) !== '99.7') {
  throw new Error('背景信息窗口百分比必须限制为一位小数');
}
if (formatContextPercent(0.04) !== '<0.1' || formatContextPercent(100.4) !== '100') {
  throw new Error('背景信息窗口必须友好展示极小值并限制百分比范围');
}
for (const value of ['缓存命中率', 'cacheUsageDetails.rate', '缓存命中', 'cacheUsageDetails.tokens']) {
  if (!composerSource.includes(value)) {
    throw new Error(`背景信息窗口缺少缓存统计展示：${value}`);
  }
}

for (const value of ["usageKind === 'context_compression'", '压缩后上下文', '压缩前上下文', '覆盖消息']) {
  if (!composerSource.includes(value)) {
    throw new Error(`压缩完成后的背景信息窗口缺少快照语义：${value}`);
  }
}

for (const value of ['composer-attachment-copy', "attachment.name || '图片'", 'attachment.sizeBytes || 0']) {
  if (!composerSource.includes(value)) {
    throw new Error(`内部聊天待发送图片缺少行式文件信息：${value}`);
  }
}

for (const value of ['readDesktopClipboardFiles', "attachment.type === 'local_file'", 'addLocalFiles', '一次最多添加 6 个图片或文件附件', 'composer-message-queue-file']) {
  if (!composerSource.includes(value)) {
    throw new Error(`Composer 缺少本地文件粘贴链路：${value}`);
  }
}

if (!clipboardHasFileCandidates({ files: [], items: [], types: ['text/uri-list'] } as never)) {
  throw new Error('Finder file URL 必须触发原生路径读取');
}
if (clipboardHasFileCandidates({ files: [], items: [], types: ['text/plain'] } as never)) {
  throw new Error('普通文本粘贴必须保持原生行为');
}
if (localFileParentPath('C:\\Users\\路成\\报告.xlsx') !== 'C:\\Users\\路成') {
  throw new Error('Windows 文件卡片必须正确显示父目录');
}

const localFileDraftKey = composerDraftKey('conversation-file', 'agent-file');
writeComposerDraft(localFileDraftKey, {
  text: '',
  attachments: [{ id: 'local-1', type: 'local_file', path: '/tmp/计划.md', name: '计划.md', sizeBytes: 12 }],
  pluginMentions: [],
});
if (readComposerDraft(localFileDraftKey).attachments[0]?.type !== 'local_file') {
  throw new Error('切换会话草稿时必须保留本地文件引用');
}

writeComposerDraft(firstAgentDraftKey, { text: '先帮我整理接口方案', attachments: [], pluginMentions: [] });
writeComposerDraft(secondAgentDraftKey, { text: '你负责检查样式问题', attachments: [], pluginMentions: [] });
writeComposerDraft(secondConversationDraftKey, { text: '另一个团队的草稿', attachments: [], pluginMentions: [] });

if (readComposerDraft(firstAgentDraftKey).text !== '先帮我整理接口方案') {
  throw new Error('同一会话不同员工的输入草稿不应串台');
}

if (readComposerDraft(secondAgentDraftKey).text !== '你负责检查样式问题') {
  throw new Error('切回员工会话时应恢复该员工自己的草稿');
}

if (readComposerDraft(secondConversationDraftKey).text !== '另一个团队的草稿') {
  throw new Error('不同团队会话的输入草稿应独立保存');
}

writeComposerDraft(firstAgentDraftKey, { text: '', attachments: [], pluginMentions: [] });

if (readComposerDraft(firstAgentDraftKey).text !== '') {
  throw new Error('发送或清空后不应继续保留旧草稿');
}
