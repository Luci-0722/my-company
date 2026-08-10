import type { SocialGroup, SocialGroupMessage, SocialProfile } from '../api/socialClient';
import { SOCIAL_SECRETARY_PRESETS, activeSocialGroupMentions, formatSocialAttachmentSize, friendMessageStatusLabel, insertSocialGroupMention, nextSocialGroupMentionSelection, reconcileSocialGroupMentionSelections, scrollFriendMessagesToBottom, selectSocialGroupMention, socialAttachmentKind, socialClipboardFiles, socialFriendCandidatePresentation, socialGroupMentionCandidates, socialGroupMentionMatch, socialGroupMessageAvatarPath, socialGroupPrivateChatAction, socialSecretaryStatusDescription, socialSecretaryStatusGlyph, socialSecretaryStatusLabel, socialSecretaryStatusPreset, validateSocialAttachmentSelection } from './FriendsPanel.helpers';

if (friendMessageStatusLabel('queued') !== '已发送' || friendMessageStatusLabel('delivered') !== '已送达' || friendMessageStatusLabel('failed') !== '发送失败') {
  throw new Error('离线消息必须区分已发送、已送达和发送失败');
}

if (socialSecretaryStatusLabel(SOCIAL_SECRETARY_PRESETS.offline) !== '离线'
  || socialSecretaryStatusLabel(SOCIAL_SECRETARY_PRESETS.listening) !== '静听'
  || socialSecretaryStatusLabel(SOCIAL_SECRETARY_PRESETS.mention) !== '仅被点名'
  || socialSecretaryStatusLabel(SOCIAL_SECRETARY_PRESETS.free) !== '自由参与') {
  throw new Error('秘书快捷状态名称必须映射到三个正交设置');
}
const broadcastOnly = { receive_messages: false, wake_mode: 'free' as const, allow_speaking: true };
if (socialSecretaryStatusPreset(broadcastOnly) !== 'custom' || socialSecretaryStatusGlyph(broadcastOnly) !== 'inbox-off') {
  throw new Error('只发不收必须保留为自定义状态，并显示不接收图案');
}
if (!socialSecretaryStatusDescription({ receive_messages: true, wake_mode: 'mention', allow_speaking: false }).includes('禁止发言')) {
  throw new Error('自定义状态说明必须明确展示发言权限');
}

const messageList = { scrollHeight: 1680, scrollTop: 0 };
scrollFriendMessagesToBottom(messageList);
if (messageList.scrollTop !== messageList.scrollHeight) {
  throw new Error('进入群聊后应定位到最新消息');
}

const sentRequest = socialFriendCandidatePresentation('outgoing_pending');
if (sentRequest.canSend || sentRequest.actionLabel !== '请求已发送') {
  throw new Error('发送好友请求后必须显示已发送状态并禁止重复发送');
}

const existingFriend = socialFriendCandidatePresentation('friend');
if (existingFriend.canSend || existingFriend.actionLabel !== '已是好友') {
  throw new Error('已经是好友时不能继续显示发送请求');
}

const currentProfile: SocialProfile = {
  user_id: 'user-1',
  display_name: 'luci',
  chairman_appearance: 'chairman-02',
};
const friendProfile: SocialProfile = {
  user_id: 'user-2',
  display_name: '清禾',
  chairman_appearance: 'chairman-03',
};
const avatarGroup: SocialGroup = {
  id: 'group-1',
  name: '测试群',
  owner_user_id: 'user-1',
  members: [
    { profile: currentProfile, role: 'owner', online: true, joined_at: '2026-08-03T00:00:00Z' },
    { profile: friendProfile, role: 'member', online: true, joined_at: '2026-08-03T00:00:00Z' },
  ],
  secretaries: [{
    owner_user_id: 'user-2', secretary_id: 'secretary-2', display_name: '好友的秘书', name: '秘书', appearance: 'assistant-03', online: true,
    receive_messages: true, wake_mode: 'mention', allow_speaking: true,
  }],
  created_at: '2026-08-03T00:00:00Z',
  updated_at: '2026-08-03T00:00:00Z',
};

const mentionCandidates = socialGroupMentionCandidates(avatarGroup, currentProfile.user_id);
if (mentionCandidates.map((item) => item.label).join(',') !== '清禾,好友的秘书') {
  throw new Error('@候选应包含群内其他真人和秘书，并排除自己');
}

if (socialGroupMentionCandidates(avatarGroup, currentProfile.user_id, '秘书').map((item) => item.label).join(',') !== '好友的秘书') {
  throw new Error('@候选应按当前输入的昵称片段过滤');
}

const mentionSource = '请 @好处理后续';
const mentionMatch = socialGroupMentionMatch(mentionSource, '请 @好'.length);
if (!mentionMatch) {
  throw new Error('输入@和昵称片段后应识别当前候选查询');
}
const mentionInserted = insertSocialGroupMention(mentionSource, mentionMatch, '好友的秘书');
if (mentionInserted.text !== '请 @好友的秘书 处理后续' || mentionInserted.cursor !== '请 @好友的秘书 '.length) {
  throw new Error('选中@候选后应替换当前片段，并把光标放到昵称后');
}
const secretaryCandidate = mentionCandidates.find((candidate) => candidate.participantKind === 'secretary');
if (!secretaryCandidate) throw new Error('必须存在秘书点名候选');
const selectedMentions = selectSocialGroupMention([], secretaryCandidate, mentionMatch.start);
if (activeSocialGroupMentions(mentionInserted.text, selectedMentions)[0]?.mention.kind !== 'secretary') {
  throw new Error('通过候选菜单选择后必须保留结构化秘书目标');
}
if (activeSocialGroupMentions('请 @手动输入的秘书', selectedMentions).length !== 0) {
  throw new Error('删除或修改候选菜单插入的文字后，结构化点名必须失效');
}
const shiftedMentions = reconcileSocialGroupMentionSelections(mentionInserted.text, `稍后${mentionInserted.text}`, selectedMentions);
if (activeSocialGroupMentions(`稍后${mentionInserted.text}`, shiftedMentions).length !== 1) {
  throw new Error('在结构化点名前编辑普通文字时，目标位置必须随文本移动');
}
const editedMentionText = '稍后请 @好友秘书 处理后续';
if (reconcileSocialGroupMentionSelections(`稍后${mentionInserted.text}`, editedMentionText, shiftedMentions).length !== 0) {
  throw new Error('修改已选择的 @ 文本后，结构化目标必须失效');
}

if (nextSocialGroupMentionSelection(0, 'up', 2) !== 1 || nextSocialGroupMentionSelection(1, 'down', 2) !== 0) {
  throw new Error('@候选应支持上下箭头循环选择');
}
const secretaryMessage: SocialGroupMessage = {
  id: 'message-1',
  group_id: avatarGroup.id,
  sender_kind: 'secretary',
  sender_id: 'secretary-2',
  sender_owner_user_id: 'user-2',
  sender_name: '好友的秘书',
  direction: 'incoming',
  content: '你好',
  attachments: [],
  status: 'delivered',
  created_at: '2026-08-03T00:00:00Z',
  updated_at: '2026-08-03T00:00:00Z',
};

if (socialGroupMessageAvatarPath({ message: secretaryMessage, group: avatarGroup, currentProfile, currentSecretaryAppearance: 'assistant-01' }) !== '/assets/office-sprites/character-bases/assistant-03.png') {
  throw new Error('群消息必须使用发送秘书自己的头像');
}

if (socialAttachmentKind('image/png') !== 'image' || socialAttachmentKind('image/svg+xml') !== 'file' || socialAttachmentKind('image/heic') !== 'file') {
  throw new Error('只有 PNG、JPEG、WebP 和 GIF 可以作为秘书视觉图片');
}

const pastedFile = { name: 'brief.pdf', size: 2048, type: 'application/pdf' } as File;
const clipboardFiles = socialClipboardFiles({
  files: [],
  items: [{ kind: 'file', getAsFile: () => pastedFile }],
});
if (clipboardFiles.length !== 1 || clipboardFiles[0] !== pastedFile) {
  throw new Error('从系统复制普通文件后，粘贴到输入框必须加入附件');
}

const oneMegabyte = 1024 * 1024;
if (validateSocialAttachmentSelection([], [{ name: 'too-large.zip', size: 51 * oneMegabyte, type: 'application/zip' }]) !== '“too-large.zip”超过 50MB，无法发送') {
  throw new Error('单文件超过 50MB 时必须在本地阻止发送');
}
if (validateSocialAttachmentSelection(
  [{ name: 'first.zip', size: 40 * oneMegabyte, type: 'application/zip' }],
  [
    { name: 'second.zip', size: 40 * oneMegabyte, type: 'application/zip' },
    { name: 'third.zip', size: 21 * oneMegabyte, type: 'application/zip' },
  ],
) !== '附件合计不能超过 100MB') {
  throw new Error('附件合计超过 100MB 时必须在本地阻止发送');
}
if (formatSocialAttachmentSize(1536) !== '1.5 KB') {
  throw new Error('附件大小必须使用易读格式');
}

if (socialGroupMessageAvatarPath({ message: { ...secretaryMessage, sender_kind: 'human', sender_id: 'user-1' }, group: avatarGroup, currentProfile, currentSecretaryAppearance: 'assistant-01' }) !== '/assets/office-sprites/character-bases/chairman-02.png') {
  throw new Error('群消息必须使用发送真人自己的头像');
}

if (socialGroupPrivateChatAction({
  participantKind: 'human',
  participantUserId: 'user-2',
  currentUserId: 'user-1',
  isFriend: true,
}) !== 'friend') {
  throw new Error('群内好友应支持切换到私聊');
}

if (socialGroupPrivateChatAction({
  participantKind: 'human',
  participantUserId: 'user-1',
  currentUserId: 'user-1',
  isFriend: true,
}) !== null) {
  throw new Error('群成员列表中的自己不应显示私聊入口');
}

if (socialGroupPrivateChatAction({
  participantKind: 'secretary',
  participantOwnerUserId: 'user-1',
  currentUserId: 'user-1',
}) !== 'own_secretary') {
  throw new Error('自己的秘书应支持切回公司内私聊');
}

if (socialGroupPrivateChatAction({
  participantKind: 'secretary',
  participantOwnerUserId: 'user-2',
  currentUserId: 'user-1',
}) !== null) {
  throw new Error('其他公司的秘书不应暴露不存在的私聊入口');
}
