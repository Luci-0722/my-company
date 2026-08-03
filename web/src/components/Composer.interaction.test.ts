import { composerDraftKey, readComposerDraft, writeComposerDraft } from '../utils/composerDrafts';
import { composerSuggestionsKey, composerSuggestionText } from './Composer';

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
