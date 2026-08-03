import type { SocialGroupMessage } from '../api/socialClient';

export function socialGroupMessagePresentation(message: SocialGroupMessage, currentUserId: string) {
  const sentByCurrentHuman = message.sender_kind === 'human' && message.sender_id === currentUserId;
  return {
    direction: sentByCurrentHuman ? 'outgoing' as const : 'incoming' as const,
    bubbleKind: message.sender_kind === 'secretary' ? 'secretary' as const : 'human' as const,
  };
}
