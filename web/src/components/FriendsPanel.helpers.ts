import type { FriendMessage, SocialFriendCandidate, SocialGroup, SocialGroupMention, SocialGroupMessage, SocialGroupSecretary, SocialProfile, SocialSecretaryPresence, SocialSecretaryWakeMode } from '../api/socialClient';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';

export type SocialGroupPrivateChatAction = 'friend' | 'own_secretary' | null;
export type SocialGroupMentionCandidate = {
  id: string;
  label: string;
  participantKind: 'human' | 'secretary';
  appearance: string;
  online: boolean;
  mention: SocialGroupMention;
};

export type SocialGroupMentionSelection = {
  key: string;
  token: string;
  start: number;
  end: number;
  mention: SocialGroupMention;
};

export type SocialSecretaryStatusPreset = 'offline' | 'listening' | 'mention' | 'free' | 'custom';

export type SocialSecretarySettings = Pick<SocialSecretaryPresence, 'receive_messages' | 'wake_mode' | 'allow_speaking'>;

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

export function friendMessageStatusLabel(status: FriendMessage['status']) {
  if (status === 'failed') return '发送失败';
  if (status === 'delivered') return '已送达';
  return '已发送';
}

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

export const SOCIAL_SECRETARY_PRESETS: Record<Exclude<SocialSecretaryStatusPreset, 'custom'>, SocialSecretarySettings> = {
  offline: { receive_messages: false, wake_mode: 'disabled', allow_speaking: false },
  listening: { receive_messages: true, wake_mode: 'disabled', allow_speaking: false },
  mention: { receive_messages: true, wake_mode: 'mention', allow_speaking: true },
  free: { receive_messages: true, wake_mode: 'free', allow_speaking: true },
};

export function socialSecretaryStatusPreset(settings: SocialSecretarySettings, online = true): SocialSecretaryStatusPreset {
  if (!online || (!settings.receive_messages && !settings.allow_speaking)) return 'offline';
  const matched = (Object.entries(SOCIAL_SECRETARY_PRESETS) as Array<[Exclude<SocialSecretaryStatusPreset, 'custom'>, SocialSecretarySettings]>).find(([, preset]) =>
    preset.receive_messages === settings.receive_messages
    && preset.wake_mode === settings.wake_mode
    && preset.allow_speaking === settings.allow_speaking);
  return matched?.[0] || 'custom';
}

export function socialSecretaryStatusLabel(settings: SocialSecretarySettings, online = true) {
  switch (socialSecretaryStatusPreset(settings, online)) {
    case 'offline': return '离线';
    case 'listening': return '静听';
    case 'mention': return '仅被点名';
    case 'free': return '自由参与';
    default: return '自定义';
  }
}

export function socialSecretaryStatusDescription(settings: SocialSecretarySettings, online = true) {
  if (!online) return '当前未连接；连接后恢复原状态';
  const receiving = settings.receive_messages ? '接收消息' : '不接收消息';
  const wake = settings.wake_mode === 'disabled' ? '不允许唤醒' : settings.wake_mode === 'mention' ? '仅 @ 唤醒' : '自由唤醒';
  const speaking = settings.allow_speaking ? '允许发言' : '禁止发言';
  return `${receiving}；${wake}；${speaking}`;
}

export function socialSecretaryStatusGlyph(settings: SocialSecretarySettings, online = true): 'offline' | 'inbox-off' | 'ear' | 'mention' | 'free' {
  if (!online || (!settings.receive_messages && !settings.allow_speaking)) return 'offline';
  if (!settings.receive_messages) return 'inbox-off';
  if (settings.wake_mode === 'disabled') return 'ear';
  if (settings.wake_mode === 'mention') return 'mention';
  return 'free';
}

export function socialSecretaryWakeModeLabel(mode: SocialSecretaryWakeMode) {
  if (mode === 'disabled') return '不允许';
  if (mode === 'mention') return '仅 @';
  return '自由';
}

export function socialSecretarySettingsFromGroup(secretary: SocialGroupSecretary): SocialSecretarySettings {
  return {
    receive_messages: secretary.receive_messages,
    wake_mode: secretary.wake_mode,
    allow_speaking: secretary.allow_speaking,
  };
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
        mention: { kind: 'human' as const, user_id: member.profile.user_id },
      })),
    ...group.secretaries.map((secretary) => ({
      id: `secretary-${secretary.owner_user_id}-${secretary.secretary_id}`,
      label: secretary.display_name,
      participantKind: 'secretary' as const,
      appearance: secretary.appearance,
      online: secretary.online,
      mention: {
        kind: 'secretary' as const,
        owner_user_id: secretary.owner_user_id,
        secretary_id: secretary.secretary_id,
      },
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

export function activeSocialGroupMentions(text: string, selections: SocialGroupMentionSelection[]) {
  return selections.filter((selection) => text.slice(selection.start, selection.end) === selection.token);
}

export function reconcileSocialGroupMentionSelections(previousText: string, nextText: string, selections: SocialGroupMentionSelection[]) {
  let prefix = 0;
  while (prefix < previousText.length && prefix < nextText.length && previousText[prefix] === nextText[prefix]) prefix += 1;
  let suffix = 0;
  while (
    suffix < previousText.length - prefix
    && suffix < nextText.length - prefix
    && previousText[previousText.length - 1 - suffix] === nextText[nextText.length - 1 - suffix]
  ) suffix += 1;
  const previousChangeEnd = previousText.length - suffix;
  const delta = nextText.length - previousText.length;
  return selections.flatMap((selection) => {
    if (selection.end <= prefix) return [selection];
    if (selection.start >= previousChangeEnd) {
      const shifted = { ...selection, start: selection.start + delta, end: selection.end + delta };
      return nextText.slice(shifted.start, shifted.end) === shifted.token ? [shifted] : [];
    }
    return [];
  });
}

export function selectSocialGroupMention(selections: SocialGroupMentionSelection[], candidate: SocialGroupMentionCandidate, start: number) {
  const token = `@${candidate.label.trim()}`;
  const next = selections.filter((selection) => selection.key !== candidate.id);
  return [...next, { key: candidate.id, token, start, end: start + token.length, mention: candidate.mention }];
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
