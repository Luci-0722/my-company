import { socialGroupPrivateChatAction } from './FriendsPanel.helpers';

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
