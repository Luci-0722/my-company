import type { SocialGroup, SocialGroupMessage, SocialProfile } from '../api/socialClient';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';

export type SocialGroupPrivateChatAction = 'friend' | 'own_secretary' | null;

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
