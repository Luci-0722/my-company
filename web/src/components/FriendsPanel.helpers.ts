import type { SocialFriendCandidate, SocialGroup, SocialGroupMessage, SocialProfile } from '../api/socialClient';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';

export type SocialGroupPrivateChatAction = 'friend' | 'own_secretary' | null;

export function socialFriendCandidatePresentation(relationship: SocialFriendCandidate['relationship']) {
  switch (relationship) {
    case 'none':
      return { description: '可以发送好友请求', actionLabel: '发送请求', canSend: true };
    case 'outgoing_pending':
      return { description: '请求已发送，等待对方确认', actionLabel: '请求已发送', canSend: false };
    case 'incoming_pending':
      return { description: '对方已向你发送请求，请到请求列表处理', actionLabel: '待你处理', canSend: false };
    case 'friend':
      return { description: '你们已经是好友', actionLabel: '已是好友', canSend: false };
    case 'self':
      return { description: '这是你自己的账号', actionLabel: '', canSend: false };
  }
}

export function scrollFriendMessagesToBottom(element: Pick<HTMLElement, 'scrollHeight' | 'scrollTop'> | null) {
  if (!element) return;
  element.scrollTop = element.scrollHeight;
}

export function socialGroupMessageAvatarPath(input: {
  message: SocialGroupMessage;
  group: SocialGroup | null;
  currentProfile: SocialProfile | null;
  currentSecretaryAppearance: string;
}) {
  if (input.message.sender_kind === 'human') {
    const member = input.group?.members.find((item) => item.profile.user_id === input.message.sender_id);
    const appearance = member?.profile.chairman_appearance
      || (input.message.sender_id === input.currentProfile?.user_id ? input.currentProfile.chairman_appearance : '')
      || 'chairman-01';
    return officeCharacterPortraitPath(appearance);
  }

  const secretary = input.group?.secretaries.find((item) => item.secretary_id === input.message.sender_id)
    || input.group?.secretaries.find((item) => item.owner_user_id === input.message.sender_owner_user_id);
  const appearance = secretary?.appearance
    || (input.message.sender_owner_user_id === input.currentProfile?.user_id ? input.currentSecretaryAppearance : '')
    || 'assistant-01';
  return officeCharacterPortraitPath(appearance);
}

export function socialGroupPrivateChatAction(input: {
  participantKind: 'human' | 'secretary';
  participantUserId?: string;
  participantOwnerUserId?: string;
  currentUserId: string;
  isFriend?: boolean;
}): SocialGroupPrivateChatAction {
  if (input.participantKind === 'human') {
    if (!input.participantUserId || input.participantUserId === input.currentUserId || !input.isFriend) return null;
    return 'friend';
  }
  return input.participantOwnerUserId === input.currentUserId ? 'own_secretary' : null;
}
