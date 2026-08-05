import type { SocialGroupMessage } from '../api/socialClient';
import { socialGroupMessagePresentation } from './socialGroupMessages';

const baseMessage: SocialGroupMessage = {
  id: 'message-1',
  group_id: 'group-1',
  sender_kind: 'human',
  sender_id: 'user-1',
  sender_name: 'luci',
  direction: 'outgoing',
  content: '你好',
  attachments: [],
  status: 'delivered',
  created_at: '2026-08-03T00:00:00Z',
  updated_at: '2026-08-03T00:00:00Z',
};

if (socialGroupMessagePresentation(baseMessage, 'user-1').direction !== 'outgoing') {
  throw new Error('当前真人账号发送的群消息必须显示在右侧');
}

const ownSecretaryMessage: SocialGroupMessage = {
  ...baseMessage,
  sender_kind: 'secretary',
  sender_id: 'secretary-1',
  sender_owner_user_id: 'user-1',
  sender_name: 'luci的秘书',
};
const secretaryPresentation = socialGroupMessagePresentation(ownSecretaryMessage, 'user-1');
if (secretaryPresentation.direction !== 'incoming' || secretaryPresentation.bubbleKind !== 'secretary') {
  throw new Error('自己的秘书也必须作为秘书消息显示在左侧');
}

const otherHumanMessage = { ...baseMessage, sender_id: 'user-2', sender_name: '好友' };
if (socialGroupMessagePresentation(otherHumanMessage, 'user-1').direction !== 'incoming') {
  throw new Error('其他真人发送的群消息必须显示在左侧');
}
