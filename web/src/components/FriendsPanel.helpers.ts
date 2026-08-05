import type { SocialFriendCandidate, SocialGroup, SocialGroupMessage, SocialProfile } from '../api/socialClient';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';

export type SocialGroupPrivateChatAction = 'friend' | 'own_secretary' | null;
export type SocialGroupMentionCandidate = {
  id: string;
  label: string;
  participantKind: 'human' | 'secretary';
  appearance: string;
  online: boolean;
};

export type SocialGroupMentionMatch = {
  start: number;
  end: number;
  query: string;
};

export const SOCIAL_ATTACHMENT_LIMITS = {
  count: 6,
  fileBytes: 50 * 1024 * 1024,
  totalBytes: 100 * 1024 * 1024,
} as const;

export const SOCIAL_VISUAL_IMAGE_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp', 'image/gif']);

export type SocialAttachmentCandidate = Pick<File, 'name' | 'size' | 'type'>;

type SocialClipboardData = {
  files: ArrayLike<File>;
  items: ArrayLike<Pick<DataTransferItem, 'kind' | 'getAsFile'>>;
};

export function socialClipboardFiles(data: SocialClipboardData) {
  const directFiles = Array.from(data.files);
  if (directFiles.length) return directFiles;
  return Array.from(data.items)
    .filter((item) => item.kind === 'file')
    .map((item) => item.getAsFile())
    .filter((file): file is File => Boolean(file));
}

export function socialAttachmentKind(type: string): 'image' | 'file' {
  return SOCIAL_VISUAL_IMAGE_TYPES.has(type.toLowerCase()) ? 'image' : 'file';
}

export function validateSocialAttachmentSelection(current: SocialAttachmentCandidate[], incoming: SocialAttachmentCandidate[]) {
  if (current.length + incoming.length > SOCIAL_ATTACHMENT_LIMITS.count) {
    return `每条消息最多添加 ${SOCIAL_ATTACHMENT_LIMITS.count} 个附件`;
  }
  const empty = incoming.find((file) => file.size <= 0);
  if (empty) return `“${empty.name}”是空文件，无法发送`;
  const oversized = incoming.find((file) => file.size > SOCIAL_ATTACHMENT_LIMITS.fileBytes);
  if (oversized) return `“${oversized.name}”超过 50MB，无法发送`;
  const totalBytes = [...current, ...incoming].reduce((total, file) => total + file.size, 0);
  if (totalBytes > SOCIAL_ATTACHMENT_LIMITS.totalBytes) return '附件合计不能超过 100MB';
  return '';
}

export function formatSocialAttachmentSize(bytes: number) {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(bytes < 10 * 1024 ? 1 : 0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(bytes < 10 * 1024 * 1024 ? 1 : 0)} MB`;
}

export function socialSecretaryPresenceStatus(enabled: boolean) {
  return enabled ? '在线' : '离线';
}

export function socialSecretaryPresenceAction(enabled: boolean, saving: boolean) {
  if (saving) return '处理中…';
  return enabled ? '离线' : '上线';
}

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

export function socialGroupMentionMatch(text: string, cursor: number): SocialGroupMentionMatch | null {
  const safeCursor = Math.max(0, Math.min(cursor, text.length));
  const prefix = text.slice(0, safeCursor);
  const match = prefix.match(/@([^@\s]*)$/u);
  if (!match || match.index === undefined) return null;
  return {
    start: match.index,
    end: safeCursor,
    query: match[1],
  };
}

export function socialGroupMentionCandidates(
  group: SocialGroup | null,
  currentUserId: string,
  query = '',
): SocialGroupMentionCandidate[] {
  if (!group) return [];
  const normalizedQuery = query.trim().toLocaleLowerCase('zh-CN');
  const candidates: SocialGroupMentionCandidate[] = [
    ...group.members
      .filter((member) => member.profile.user_id !== currentUserId)
      .map((member) => ({
        id: `human-${member.profile.user_id}`,
        label: member.profile.display_name,
        participantKind: 'human' as const,
        appearance: member.profile.chairman_appearance,
        online: member.online,
      })),
    ...group.secretaries.map((secretary) => ({
      id: `secretary-${secretary.owner_user_id}-${secretary.secretary_id}`,
      label: secretary.display_name,
      participantKind: 'secretary' as const,
      appearance: secretary.appearance,
      online: secretary.online,
    })),
  ];
  const labels = new Set<string>();
  return candidates.filter((candidate) => {
    const normalizedLabel = candidate.label.trim().toLocaleLowerCase('zh-CN');
    if (!normalizedLabel || labels.has(normalizedLabel)) return false;
    labels.add(normalizedLabel);
    return !normalizedQuery || normalizedLabel.includes(normalizedQuery);
  });
}

export function insertSocialGroupMention(
  text: string,
  match: SocialGroupMentionMatch,
  label: string,
) {
  const mention = `@${label.trim()} `;
  return {
    text: `${text.slice(0, match.start)}${mention}${text.slice(match.end)}`,
    cursor: match.start + mention.length,
  };
}

export function nextSocialGroupMentionSelection(current: number, direction: 'up' | 'down', count: number) {
  if (count <= 0) return 0;
  const safeCurrent = Math.max(0, Math.min(current, count - 1));
  return direction === 'down'
    ? (safeCurrent + 1) % count
    : (safeCurrent - 1 + count) % count;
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
