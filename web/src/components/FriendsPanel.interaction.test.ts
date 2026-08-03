import type { SocialGroup, SocialGroupMessage, SocialProfile } from '../api/socialClient';
import { scrollFriendMessagesToBottom, socialFriendCandidatePresentation, socialGroupMessageAvatarPath, socialGroupPrivateChatAction } from './FriendsPanel.helpers';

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
const avatarGroup: SocialGroup = {
  id: 'group-1',
  name: '测试群',
  owner_user_id: 'user-1',
  members: [{ profile: currentProfile, role: 'owner', online: true, joined_at: '2026-08-03T00:00:00Z' }],
  secretaries: [{ owner_user_id: 'user-2', secretary_id: 'secretary-2', display_name: '好友的秘书', name: '秘书', appearance: 'assistant-03', online: true }],
  created_at: '2026-08-03T00:00:00Z',
  updated_at: '2026-08-03T00:00:00Z',
};
const secretaryMessage: SocialGroupMessage = {
  id: 'message-1',
  group_id: avatarGroup.id,
  sender_kind: 'secretary',
  sender_id: 'secretary-2',
  sender_owner_user_id: 'user-2',
  sender_name: '好友的秘书',
  direction: 'incoming',
  content: '你好',
  status: 'delivered',
  created_at: '2026-08-03T00:00:00Z',
  updated_at: '2026-08-03T00:00:00Z',
};

if (socialGroupMessageAvatarPath({ message: secretaryMessage, group: avatarGroup, currentProfile, currentSecretaryAppearance: 'assistant-01' }) !== '/assets/office-sprites/character-bases/assistant-03.png') {
  throw new Error('群消息必须使用发送秘书自己的头像');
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
