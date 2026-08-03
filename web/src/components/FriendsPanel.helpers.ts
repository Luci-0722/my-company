export type SocialGroupPrivateChatAction = 'friend' | 'own_secretary' | null;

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
