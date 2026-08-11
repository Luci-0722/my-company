import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ClipboardEvent, type DragEvent, type FormEvent, type KeyboardEvent } from 'react';
import {
  addOwnSecretaryToGroup, createSocialGroup, findFriendCandidate, inviteSocialGroupMembers, loadFriendMessages,
  loadFriendRequests, loadFriends, loadSocialGroupInvitations, loadSocialGroupMessages,
  loadSocialGroups, loadSocialProfile, loadSocialSecretaryPresence, loginSocial, logoutSocial, registerSocial,
  removeFriend, resolveFriendRequest, resolveSocialGroupInvitation,
  sendFriendMessage, sendFriendRequest, sendSocialGroupMessage, socialSession, updateSocialGroupName, updateSocialSecretaryPresence,
  uploadSocialAttachment,
  SocialRequestError,
  type FriendMessage, type SocialFriend, type SocialFriendCandidate, type SocialFriendRequest,
  type SocialGroup, type SocialGroupInvitation, type SocialGroupMessage, type SocialProfile, type SocialSecretaryPresence,
  type SocialSecretaryWakeMode,
} from '../api/socialClient';
import { friendComposerShortcutAction } from '../utils/keyboardShortcuts';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';
import { socialGroupMessagePresentation } from '../utils/socialGroupMessages';
import {
  SOCIAL_SECRETARY_PRESETS, activeSocialGroupMentions, friendMessageStatusLabel, insertSocialGroupMention, nextSocialGroupMentionSelection,
  reconcileSocialGroupMentionSelections, scrollFriendMessagesToBottom, selectSocialGroupMention, socialAttachmentKind, socialClipboardFiles,
  socialFriendCandidatePresentation, socialGroupMentionCandidates, socialGroupMentionMatch, socialGroupMessageAvatarPath,
  socialGroupPrivateChatAction, socialSecretarySettingsFromGroup, socialSecretaryStatusDescription,
  socialSecretaryStatusGlyph, socialSecretaryStatusLabel, socialSecretaryStatusPreset, validateSocialAttachmentSelection,
  type SocialGroupMentionCandidate, type SocialGroupMentionSelection, type SocialSecretarySettings,
  type SocialSecretaryStatusPreset,
} from './FriendsPanel.helpers';
import { SocialImagePreviewDialog, SocialMessageAttachments, SocialPendingAttachments, type PendingSocialAttachment, type SocialImagePreview } from './SocialAttachments';
import { BusinessCirclePanel } from './BusinessCirclePanel';

type Props = {
  chairmanAppearance: string; secretaryAppearance: string; secretaryName: string; secretaryAvailable: boolean;
  decorationTheme?: string; unreadByFriend: Record<string, number>;
  onAccountChange: (userId: string) => void; onActiveFriendChange: (userId: string) => void;
  onConversationRead: (userId: string) => void; onOpenOwnSecretaryChat: () => void; onError: (message: string) => void;
};
type View = 'chat' | 'add' | 'requests' | 'create-group';
type SocialIconName = 'back' | 'group-add' | 'user-add' | 'inbox' | 'edit' | 'logout' | 'send' | 'plus' | 'check' | 'close' | 'chat' | 'attachment' | 'chevron-left' | 'chevron-right';

function SocialIcon({ name }: { name: SocialIconName }) {
  return <svg className="social-action-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
    {name === 'back' && <><path d="M10 6 4 12l6 6" /><path d="M4 12h15" /></>}
    {name === 'group-add' && <><path d="M3 4h13v11H8l-5 4V4Z" /><path d="M7 9h5" /><path d="M19 3v7M15.5 6.5h7" /></>}
    {name === 'user-add' && <><circle cx="9" cy="8" r="4" /><path d="M2.5 21v-2a5.5 5.5 0 0 1 5.5-5.5h2A5.5 5.5 0 0 1 15.5 19v2" /><path d="M19 8v6M16 11h6" /></>}
    {name === 'inbox' && <><path d="M4 5h16l2 9v5H2v-5l2-9Z" /><path d="M2 14h5l2 3h6l2-3h5" /></>}
    {name === 'edit' && <><path d="m4 16-.8 4.8L8 20l11-11-4-4L4 16Z" /><path d="m13.8 6.2 4 4" /></>}
    {name === 'logout' && <><path d="M10 4H5v16h5" /><path d="M14 8l4 4-4 4M8 12h10" /></>}
    {name === 'send' && <><path d="m3 4 18 8-18 8 3-8-3-8Z" /><path d="M6 12h15" /></>}
    {name === 'plus' && <><path d="M12 5v14M5 12h14" /></>}
    {name === 'check' && <path d="m5 12 4 4L19 6" />}
    {name === 'close' && <path d="m6 6 12 12M18 6 6 18" />}
    {name === 'chat' && <path d="M4 5h16v11H9l-5 4V5Z" />}
    {name === 'attachment' && <path d="m8.5 12.5 6.8-6.8a3 3 0 1 1 4.2 4.2l-8.8 8.8a5 5 0 0 1-7.1-7.1l8.5-8.5" />}
    {name === 'chevron-left' && <path d="m15 5-7 7 7 7" />}
    {name === 'chevron-right' && <path d="m9 5 7 7-7 7" />}
  </svg>;
}

function SecretaryStatusIcon({ settings, online, compact = false }: { settings: SocialSecretarySettings; online: boolean; compact?: boolean }) {
  const glyph = socialSecretaryStatusGlyph(settings, online);
  const muted = online && !settings.allow_speaking;
  const description = socialSecretaryStatusDescription(settings, online);
  return <span className={`secretary-status-icon is-${glyph} ${compact ? 'compact' : ''}`} title={description} aria-label={description} role="img">
    <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      {glyph === 'offline' && <><circle cx="12" cy="12" r="7.5" /><path d="m6.5 6.5 11 11" /></>}
      {glyph === 'inbox-off' && <><path d="M4 7h16v11H4zM4 8l8 6 8-6" /><path d="m5 4 14 16" /></>}
      {glyph === 'ear' && <path d="M14.5 16.2c-.7 2.4-2.1 3.8-4.1 3.8-2.5 0-4.4-2-4.4-4.5V10a6 6 0 0 1 12 0c0 2.8-1.4 4.2-3.5 5.2-1.6.8-2.4 1.4-2.4 2.8M9 10a3 3 0 0 1 6 0c0 1.5-.8 2.2-2.1 2.9" />}
      {glyph === 'mention' && <><circle cx="12" cy="12" r="8" /><path d="M15.6 15.2V9.3M15.6 12.3a3.3 3.3 0 1 1-3.3-3.3c1.8 0 3.3 1.5 3.3 3.3Zm0 0c0 1.8.8 2.7 2 2.7 1.3 0 2.4-1.2 2.4-3a8 8 0 1 0-3 6.2" /></>}
      {glyph === 'free' && <><path d="M4 5h13v10H9l-5 4V5Z" /><path d="M8 9h5M8 12h3M20 6v5M22 8.5h-4" /></>}
    </svg>
    {muted && <svg className="secretary-speaking-muted" viewBox="0 0 14 14" aria-hidden="true" focusable="false"><path d="M5 4.5v2a2 2 0 0 0 3.4 1.4M9 5V3a2 2 0 0 0-3.8-.8M3 6.5A4 4 0 0 0 9.7 9M7 11v2M4.5 13h5M2 2l10 10" /></svg>}
  </span>;
}

const avatar = (profile?: SocialProfile | null) => `/assets/office-sprites/character-bases/${encodeURIComponent(profile?.chairman_appearance?.trim() || 'chairman-01')}.png`;
const friendlyError = (caught: unknown) => (caught instanceof Error ? caught.message : String(caught || '操作失败')).replace(/^Error:\s*/i, '');
const messageTime = (value: string) => new Date(value).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });

export function FriendsPanel({ chairmanAppearance, secretaryAppearance, secretaryName, secretaryAvailable, decorationTheme = 'classic', unreadByFriend, onAccountChange, onActiveFriendChange, onConversationRead, onOpenOwnSecretaryChat, onError }: Props) {
  const [loading, setLoading] = useState(true);
  const [loggedIn, setLoggedIn] = useState(false);
  const [authDialogOpen, setAuthDialogOpen] = useState(true);
  const [authMode, setAuthMode] = useState<'login' | 'register'>('login');
  const [authForm, setAuthForm] = useState({ email: '', password: '', displayName: '' });
  const [profile, setProfile] = useState<SocialProfile | null>(null);
  const [channel, setChannel] = useState<'conversations' | 'business-circle'>('conversations');
  const [friends, setFriends] = useState<SocialFriend[]>([]);
  const [groups, setGroups] = useState<SocialGroup[]>([]);
  const [friendRequests, setFriendRequests] = useState<SocialFriendRequest[]>([]);
  const [groupInvitations, setGroupInvitations] = useState<SocialGroupInvitation[]>([]);
  const [secretaryPresence, setSecretaryPresence] = useState<SocialSecretaryPresence | null>(null);
  const [activeKind, setActiveKind] = useState<'friend' | 'group'>('friend');
  const [activeId, setActiveId] = useState('');
  const [view, setView] = useState<View>('chat');
  const [friendMessages, setFriendMessages] = useState<FriendMessage[]>([]);
  const [groupMessages, setGroupMessages] = useState<SocialGroupMessage[]>([]);
  const [draft, setDraft] = useState('');
  const [mentionSelections, setMentionSelections] = useState<SocialGroupMentionSelection[]>([]);
  const [composerCursor, setComposerCursor] = useState(0);
  const [mentionSelectedIndex, setMentionSelectedIndex] = useState(0);
  const [mentionMenuDismissed, setMentionMenuDismissed] = useState(false);
  const [busy, setBusy] = useState('');
  const [membersOpen, setMembersOpen] = useState(true);
  const [nickname, setNickname] = useState('');
  const [candidate, setCandidate] = useState<SocialFriendCandidate | null>(null);
  const [groupName, setGroupName] = useState('');
  const [groupNameEditing, setGroupNameEditing] = useState(false);
  const [addMembersOpen, setAddMembersOpen] = useState(false);
  const [groupNameDraft, setGroupNameDraft] = useState('');
  const [invitees, setInvitees] = useState<string[]>([]);
  const [includeOwnSecretary, setIncludeOwnSecretary] = useState(false);
  const [pendingAttachments, setPendingAttachments] = useState<PendingSocialAttachment[]>([]);
  const [attachmentError, setAttachmentError] = useState('');
  const [attachmentProgress, setAttachmentProgress] = useState('');
  const [attachmentDragActive, setAttachmentDragActive] = useState(false);
  const [imagePreview, setImagePreview] = useState<SocialImagePreview>(null);
  const [friendToRemove, setFriendToRemove] = useState<SocialFriend | null>(null);
  const [secretaryStatusOpen, setSecretaryStatusOpen] = useState(false);
  const [secretaryCustomOpen, setSecretaryCustomOpen] = useState(false);
  const [secretaryStatusDraft, setSecretaryStatusDraft] = useState<SocialSecretarySettings>({
    receive_messages: true, wake_mode: 'free', allow_speaking: true,
  });
  const [secretarySavingKind, setSecretarySavingKind] = useState<'preset' | 'custom' | ''>('');
  const composerRef = useRef<HTMLTextAreaElement | null>(null);
  const mentionMenuRef = useRef<HTMLDivElement | null>(null);
  const attachmentInputRef = useRef<HTMLInputElement | null>(null);
  const removeCancelRef = useRef<HTMLButtonElement | null>(null);
  const pendingAttachmentsRef = useRef<PendingSocialAttachment[]>([]);
  const dragDepthRef = useRef(0);
  const secretaryStatusRef = useRef<HTMLDivElement | null>(null);
  const report = useCallback((caught: unknown) => {
    if (caught instanceof SocialRequestError && caught.status === 401) {
      setLoggedIn(false);
      setAuthDialogOpen(true);
      setProfile(null);
      setFriends([]);
      setGroups([]);
      setFriendRequests([]);
      setGroupInvitations([]);
      setSecretaryPresence(null);
      setActiveId('');
    }
    onError(friendlyError(caught));
  }, [onError]);

  const releasePendingAttachments = useCallback((attachments: PendingSocialAttachment[]) => {
    attachments.forEach((attachment) => { if (attachment.previewUrl) URL.revokeObjectURL(attachment.previewUrl); });
  }, []);

  const clearPendingAttachments = useCallback(() => {
    setPendingAttachments((current) => {
      releasePendingAttachments(current);
      return [];
    });
    setAttachmentError('');
    setAttachmentProgress('');
    if (attachmentInputRef.current) attachmentInputRef.current.value = '';
  }, [releasePendingAttachments]);

  const refresh = useCallback(async () => {
    const [nextProfile, nextFriends, nextGroups, nextFriendRequests, nextInvitations, nextSecretaryPresence] = await Promise.all([
      loadSocialProfile(), loadFriends(), loadSocialGroups(), loadFriendRequests(), loadSocialGroupInvitations(), loadSocialSecretaryPresence(),
    ]);
    setProfile(nextProfile); setFriends(nextFriends); setGroups(nextGroups);
    setFriendRequests(nextFriendRequests); setGroupInvitations(nextInvitations);
    setSecretaryPresence(nextSecretaryPresence);
    setActiveId((current) => {
      if (!current && nextGroups.length) setActiveKind('group');
      return current || nextGroups[0]?.id || nextFriends[0]?.profile.user_id || '';
    });
  }, []);

  const activeFriend = activeKind === 'friend' ? friends.find((item) => item.profile.user_id === activeId) || null : null;
  const activeGroup = activeKind === 'group' ? groups.find((item) => item.id === activeId) || null : null;
  const ownSecretary = activeGroup?.secretaries.find((item) => item.owner_user_id === profile?.user_id);
  const onlineGroup = Boolean(activeGroup?.members.some((item) => item.online));
  const eligibleGroupFriends = friends.filter((friend) =>
    !activeGroup?.members.some((member) => member.profile.user_id === friend.profile.user_id)
    && !groupInvitations.some((invitation) => invitation.group_id === activeGroup?.id && invitation.direction === 'outgoing' && invitation.invitee_user_id === friend.profile.user_id));
  const mentionMatch = activeKind === 'group' && activeGroup
    ? socialGroupMentionMatch(draft, composerCursor)
    : null;
  const mentionCandidates = socialGroupMentionCandidates(
    activeGroup,
    profile?.user_id || '',
    mentionMatch?.query || '',
  );
  const mentionMenuOpen = Boolean(mentionMatch && mentionCandidates.length && !mentionMenuDismissed);

  useEffect(() => {
    socialSession().then(async (session) => { setLoggedIn(session.loggedIn); if (session.loggedIn) await refresh(); }).catch(report).finally(() => setLoading(false));
  }, [refresh, report]);
  useEffect(() => { onAccountChange(loggedIn ? profile?.user_id || '' : ''); }, [loggedIn, onAccountChange, profile?.user_id]);
  useEffect(() => {
    if (!secretaryPresence) return;
    setSecretaryStatusDraft({
      receive_messages: secretaryPresence.receive_messages,
      wake_mode: secretaryPresence.wake_mode,
      allow_speaking: secretaryPresence.allow_speaking,
    });
  }, [secretaryPresence]);
  useEffect(() => {
    if (!friendToRemove) return;
    removeCancelRef.current?.focus();
  }, [friendToRemove]);
  useEffect(() => {
    if (!secretaryStatusOpen) return;
    const closeOnPointer = (event: PointerEvent) => {
      if (!secretaryStatusRef.current?.contains(event.target as Node)) {
        setSecretaryStatusOpen(false);
        setSecretaryCustomOpen(false);
      }
    };
    const closeOnEscape = (event: globalThis.KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      setSecretaryStatusOpen(false);
      setSecretaryCustomOpen(false);
    };
    document.addEventListener('pointerdown', closeOnPointer);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      document.removeEventListener('pointerdown', closeOnPointer);
      document.removeEventListener('keydown', closeOnEscape);
    };
  }, [secretaryStatusOpen]);
  useEffect(() => { pendingAttachmentsRef.current = pendingAttachments; }, [pendingAttachments]);
  useEffect(() => () => releasePendingAttachments(pendingAttachmentsRef.current), [releasePendingAttachments]);
  useEffect(() => {
    clearPendingAttachments();
    setImagePreview(null);
    setAttachmentDragActive(false);
    dragDepthRef.current = 0;
  }, [activeId, activeKind, clearPendingAttachments]);
  useEffect(() => {
    const friendId = loggedIn && channel === 'conversations' && view === 'chat' && activeKind === 'friend' ? activeId : '';
    onActiveFriendChange(friendId); if (friendId) onConversationRead(friendId);
    return () => onActiveFriendChange('');
  }, [activeId, activeKind, channel, loggedIn, onActiveFriendChange, onConversationRead, view]);
  useEffect(() => {
    if (!loggedIn || view !== 'chat' || !activeId) return;
    if (activeKind === 'group') loadSocialGroupMessages(activeId).then(setGroupMessages).catch(report);
    else loadFriendMessages(activeId).then(setFriendMessages).catch(report);
  }, [activeId, activeKind, loggedIn, report, view]);
  useEffect(() => {
    setGroupNameEditing(false);
    setAddMembersOpen(false);
    setGroupNameDraft(activeGroup?.name || '');
    setInvitees([]);
    setIncludeOwnSecretary(false);
    setMentionSelectedIndex(0);
    setMentionMenuDismissed(false);
    setMentionSelections([]);
    setComposerCursor(0);
  }, [activeGroup?.id]);
  useEffect(() => {
    if (mentionSelectedIndex < mentionCandidates.length) return;
    setMentionSelectedIndex(0);
  }, [mentionCandidates.length, mentionSelectedIndex]);
  useLayoutEffect(() => {
    if (!mentionMenuOpen) return;
    const menu = mentionMenuRef.current;
    const selected = menu?.querySelector<HTMLElement>('[aria-selected="true"]');
    if (!menu || !selected) return;
    const selectedTop = selected.offsetTop;
    const selectedBottom = selectedTop + selected.offsetHeight;
    if (selectedTop < menu.scrollTop) menu.scrollTop = selectedTop;
    else if (selectedBottom > menu.scrollTop + menu.clientHeight) menu.scrollTop = selectedBottom - menu.clientHeight;
  }, [mentionMenuOpen, mentionSelectedIndex]);
  useEffect(() => {
    if (!loggedIn) return;
    const source = new EventSource('/api/social/events');
    source.addEventListener('update', (raw) => {
      try {
        const event = JSON.parse((raw as MessageEvent<string>).data) as { type?: string; data?: { group_id?: string; sender?: { user_id?: string } } };
        if (event.type === 'social_attachment.updated') {
          if (activeKind === 'group') loadSocialGroupMessages(activeId).then(setGroupMessages).catch(report);
          else loadFriendMessages(activeId).then(setFriendMessages).catch(report);
        } else if (event.type === 'social_group.message_incoming' && event.data?.group_id === activeId && activeKind === 'group') loadSocialGroupMessages(activeId).then(setGroupMessages).catch(report);
        else if (event.type?.startsWith('social_group')) refresh().catch(report);
        else if (event.type === 'friend_message.incoming' && event.data?.sender?.user_id === activeId && activeKind === 'friend') loadFriendMessages(activeId).then(setFriendMessages).catch(report);
        else if (event.type?.startsWith('friend')) refresh().catch(report);
      } catch { /* 忽略单条损坏事件，保持实时连接。 */ }
    });
    return () => source.close();
  }, [activeId, activeKind, loggedIn, refresh, report]);

  async function submitAuth(event: FormEvent) {
    event.preventDefault(); setBusy('auth');
    try {
      if (authMode === 'register') await registerSocial({ email: authForm.email, password: authForm.password, device_name: 'My Company 本机', display_name: authForm.displayName, chairman_appearance: chairmanAppearance });
      else await loginSocial({ email: authForm.email, password: authForm.password, device_name: 'My Company 本机' });
      setLoggedIn(true); setAuthDialogOpen(false); await refresh();
    } catch (caught) { report(caught); } finally { setBusy(''); }
  }
  async function run(key: string, action: () => Promise<unknown>) {
    setBusy(key); try { await action(); await refresh(); } catch (caught) { report(caught); } finally { setBusy(''); }
  }
  async function signOut() {
    setBusy('logout');
    try {
      await logoutSocial();
      setLoggedIn(false);
      setProfile(null);
      setFriends([]);
      setGroups([]);
      setSecretaryPresence(null);
      setActiveId('');
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
    }
  }
  async function confirmRemoveFriend() {
    const target = friendToRemove;
    if (!target || busy) return;
    setBusy('remove-friend');
    try {
      await removeFriend(target.profile.user_id);
      setFriendToRemove(null);
      setFriendMessages([]);
      setActiveId('');
      await refresh();
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
    }
  }
  async function saveSecretaryPresence(settings: SocialSecretarySettings, kind: 'preset' | 'custom') {
    if (!secretaryPresence || busy === 'secretary-presence') return;
    setBusy('secretary-presence');
    setSecretarySavingKind(kind);
    try {
      const nextPresence = await updateSocialSecretaryPresence(settings);
      setSecretaryPresence(nextPresence);
      setGroups(await loadSocialGroups());
      setSecretaryStatusOpen(false);
      setSecretaryCustomOpen(false);
    } catch (caught) {
      report(caught);
    } finally {
      setSecretarySavingKind('');
      setBusy('');
    }
  }
  function selectSecretaryPreset(preset: Exclude<SocialSecretaryStatusPreset, 'custom'>) {
    void saveSecretaryPresence(SOCIAL_SECRETARY_PRESETS[preset], 'preset');
  }
  function openSecretaryCustomSettings() {
    if (!secretaryPresence) return;
    setSecretaryStatusDraft({
      receive_messages: secretaryPresence.receive_messages,
      wake_mode: secretaryPresence.wake_mode,
      allow_speaking: secretaryPresence.allow_speaking,
    });
    setSecretaryCustomOpen(true);
  }
  function submitSecretaryCustomSettings(event: FormEvent) {
    event.preventDefault();
    void saveSecretaryPresence(secretaryStatusDraft, 'custom');
  }
  function addAttachmentFiles(files: File[]) {
    if (!files.length || busy === 'message') return;
    const validationError = validateSocialAttachmentSelection(pendingAttachments.map((item) => item.file), files);
    if (validationError) {
      setAttachmentError(validationError);
      return;
    }
    const additions = files.map((file): PendingSocialAttachment => {
      const kind = socialAttachmentKind(file.type);
      return {
        id: crypto.randomUUID(), file, kind,
        previewUrl: kind === 'image' ? URL.createObjectURL(file) : '',
      };
    });
    setPendingAttachments((current) => [...current, ...additions]);
    setAttachmentError('');
  }
  function removePendingAttachment(id: string) {
    setPendingAttachments((current) => current.filter((attachment) => {
      if (attachment.id !== id) return true;
      if (attachment.previewUrl) URL.revokeObjectURL(attachment.previewUrl);
      return false;
    }));
    setAttachmentError('');
  }
  function pasteAttachments(event: ClipboardEvent<HTMLTextAreaElement>) {
    const files = socialClipboardFiles(event.clipboardData);
    if (!files.length) return;
    event.preventDefault();
    addAttachmentFiles(files);
  }
  function dragAttachments(event: DragEvent<HTMLFormElement>, phase: 'enter' | 'leave' | 'over' | 'drop') {
    if (!event.dataTransfer.types.includes('Files')) return;
    event.preventDefault();
    if (phase === 'enter') dragDepthRef.current += 1;
    if (phase === 'leave') dragDepthRef.current = Math.max(0, dragDepthRef.current - 1);
    if (phase === 'drop') {
      dragDepthRef.current = 0;
      setAttachmentDragActive(false);
      addAttachmentFiles(Array.from(event.dataTransfer.files));
      return;
    }
    if (phase === 'over') event.dataTransfer.dropEffect = 'copy';
    setAttachmentDragActive(dragDepthRef.current > 0);
  }
  async function submitMessage(event: FormEvent) {
    event.preventDefault();
    const content = draft.trim();
    if ((!content && !pendingAttachments.length) || !activeId || busy === 'message') return;
    const id = crypto.randomUUID();
    const submittedAttachments = [...pendingAttachments];
    const submittedMentions = activeSocialGroupMentions(draft, mentionSelections).map((selection) => selection.mention);
    setMentionMenuDismissed(false);
    setBusy('message');
    try {
      const attachmentIds: string[] = [];
      for (let index = 0; index < submittedAttachments.length; index += 1) {
        const attachment = submittedAttachments[index];
        setAttachmentProgress(`正在上传 ${index + 1}/${submittedAttachments.length}：${attachment.file.name}`);
        const uploaded = await uploadSocialAttachment(activeKind, activeId, attachment.id, attachment.file);
        attachmentIds.push(uploaded.id);
      }
      setAttachmentProgress('正在发送…');
      if (activeKind === 'group') await sendSocialGroupMessage(activeId, id, content, attachmentIds, submittedMentions);
      else await sendFriendMessage(activeId, id, content, attachmentIds);
      setDraft('');
      setMentionSelections([]);
      setComposerCursor(0);
      clearPendingAttachments();
      try {
        if (activeKind === 'group') setGroupMessages(await loadSocialGroupMessages(activeId));
        else setFriendMessages(await loadFriendMessages(activeId));
      } catch (caught) {
        report(caught);
      }
    } catch (caught) {
      setAttachmentProgress('');
      report(caught);
    } finally {
      setBusy('');
    }
  }
  function selectMentionCandidate(candidate: SocialGroupMentionCandidate) {
    const textarea = composerRef.current;
    const cursor = textarea?.selectionStart ?? composerCursor;
    const currentMatch = socialGroupMentionMatch(draft, cursor);
    if (!currentMatch) return;
    const inserted = insertSocialGroupMention(draft, currentMatch, candidate.label);
    setDraft(inserted.text);
    setMentionSelections((current) => selectSocialGroupMention(
      reconcileSocialGroupMentionSelections(draft, inserted.text, current),
      candidate,
      currentMatch.start,
    ));
    setComposerCursor(inserted.cursor);
    setMentionSelectedIndex(0);
    setMentionMenuDismissed(true);
    window.requestAnimationFrame(() => {
      textarea?.focus();
      textarea?.setSelectionRange(inserted.cursor, inserted.cursor);
    });
  }
  function composerKey(event: KeyboardEvent<HTMLTextAreaElement>) {
    const isComposing = event.nativeEvent.isComposing || event.nativeEvent.keyCode === 229;
    if (!isComposing && mentionMenuOpen) {
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        event.preventDefault();
        setMentionSelectedIndex((current) => nextSocialGroupMentionSelection(
          current,
          event.key === 'ArrowDown' ? 'down' : 'up',
          mentionCandidates.length,
        ));
        return;
      }
      if (event.key === 'Enter') {
        event.preventDefault();
        const candidate = mentionCandidates[mentionSelectedIndex] || mentionCandidates[0];
        if (candidate) selectMentionCandidate(candidate);
        return;
      }
      if (event.key === 'Escape') {
        event.preventDefault();
        setMentionMenuDismissed(true);
        return;
      }
    }
    if (friendComposerShortcutAction({ key: event.key, shiftKey: event.shiftKey, isComposing }) === 'send') { event.preventDefault(); event.currentTarget.form?.requestSubmit(); }
  }
  function openFriendPrivateChat(userId: string) {
    setActiveKind('friend');
    setActiveId(userId);
    setView('chat');
  }
  function openOwnSecretaryPrivateChat() {
    onOpenOwnSecretaryChat();
  }
  async function submitCandidateFriendRequest() {
    const target = candidate;
    if (!target || target.relationship !== 'none' || busy === 'add-friend') return;
    setBusy('add-friend');
    try {
      await sendFriendRequest(target.profile.user_id);
      setCandidate((current) => current?.profile.user_id === target.profile.user_id
        ? { ...current, relationship: 'outgoing_pending' }
        : current);
      await refresh();
    } catch (caught) {
      const reconciled = await findFriendCandidate(target.profile.display_name).catch(() => null);
      if (reconciled?.profile.user_id === target.profile.user_id && reconciled.relationship !== 'none') {
        setCandidate(reconciled);
        await refresh().catch(() => undefined);
      } else {
        report(caught);
      }
    } finally {
      setBusy('');
    }
  }
  async function searchNickname(event: FormEvent) { event.preventDefault(); setBusy('search'); try { setCandidate(await findFriendCandidate(nickname)); } catch (caught) { report(caught); } finally { setBusy(''); } }
  async function submitGroup(event: FormEvent) {
    event.preventDefault(); if (!groupName.trim()) return;
    await run('create-group', async () => { const group = await createSocialGroup(groupName.trim()); setGroups((items) => [group, ...items]); setActiveKind('group'); setActiveId(group.id); setView('chat'); setGroupName(''); setMembersOpen(true); });
  }
  async function renameGroup(event: FormEvent) {
    event.preventDefault(); if (!activeGroup || !groupNameDraft.trim() || groupNameDraft.trim() === activeGroup.name) return;
    await run('rename-group', async () => { const group = await updateSocialGroupName(activeGroup.id, groupNameDraft.trim()); setGroups((items) => items.map((item) => item.id === group.id ? group : item)); setGroupNameEditing(false); });
  }
  async function addGroupParticipants(event: FormEvent) {
    event.preventDefault();
    if (!activeGroup || (!invitees.length && !includeOwnSecretary)) return;
    setBusy('add-group-participants');
    try {
      await Promise.all([
        invitees.length ? inviteSocialGroupMembers(activeGroup.id, invitees) : Promise.resolve(),
        includeOwnSecretary ? addOwnSecretaryToGroup(activeGroup.id) : Promise.resolve(),
      ]);
      setAddMembersOpen(false);
      setInvitees([]);
      setIncludeOwnSecretary(false);
    } catch (caught) {
      report(caught);
    } finally {
      try { await refresh(); } catch (caught) { report(caught); }
      setBusy('');
    }
  }

  const selectedParticipantCount = invitees.length + (includeOwnSecretary ? 1 : 0);
  const incomingRequestCount = friendRequests.filter((item) => item.direction === 'incoming').length
    + groupInvitations.filter((item) => item.direction === 'incoming').length;
  const candidatePresentation = candidate ? socialFriendCandidatePresentation(candidate.relationship) : null;
  const renderedMessages = useMemo(() => activeKind === 'group' ? groupMessages.map((item) => ({
    ...item,
    ...socialGroupMessagePresentation(item, profile?.user_id || ''),
    author: item.sender_name,
    avatarSrc: socialGroupMessageAvatarPath({ message: item, group: activeGroup, currentProfile: profile, currentSecretaryAppearance: secretaryAppearance }),
  })) : friendMessages.map((item) => ({
    ...item,
    bubbleKind: 'human' as const,
    author: item.direction === 'outgoing' ? profile?.display_name || '我' : activeFriend?.profile.display_name || '好友',
    avatarSrc: item.direction === 'outgoing' ? avatar(profile) : avatar(activeFriend?.profile),
  })), [activeFriend?.profile, activeGroup, activeKind, friendMessages, groupMessages, profile, secretaryAppearance]);
  const lastRenderedMessageId = renderedMessages[renderedMessages.length - 1]?.id || '';

  useLayoutEffect(() => {
    if (view !== 'chat' || !activeId) return;
    scrollFriendMessagesToBottom(document.querySelector<HTMLDivElement>('.social-management-embedded .friend-message-list'));
  }, [activeId, activeKind, lastRenderedMessageId, renderedMessages.length, view]);

  const authDialog = authDialogOpen && (
    <div className="social-panel-backdrop" role="presentation" onMouseDown={(event) => {
      if (event.target === event.currentTarget && busy !== 'auth') setAuthDialogOpen(false);
    }}>
      <section className="social-auth-panel" role="dialog" aria-modal="true" aria-labelledby="social-auth-title">
        <button className="social-close social-icon-button" type="button" aria-label="关闭" title="关闭" onClick={() => setAuthDialogOpen(false)}><SocialIcon name="close" /></button>
        <div className="social-auth-copy"><span>公司外通讯</span><h1 id="social-auth-title">登录后联系好友</h1><p>登录后可以和在线好友私聊、创建群聊，也可以邀请自己的秘书加入群聊。</p></div>
        <form className="social-auth-form" onSubmit={submitAuth}><div className="social-auth-switch"><button type="button" className={authMode === 'login' ? 'active' : ''} onClick={() => setAuthMode('login')}>登录</button><button type="button" className={authMode === 'register' ? 'active' : ''} onClick={() => setAuthMode('register')}>注册</button></div>{authMode === 'register' && <label><span>全局唯一昵称</span><input required maxLength={80} value={authForm.displayName} onChange={(e) => setAuthForm({ ...authForm, displayName: e.target.value })} /></label>}<label><span>邮箱</span><input required type="email" value={authForm.email} onChange={(e) => setAuthForm({ ...authForm, email: e.target.value })} /></label><label><span>密码</span><input required type="password" minLength={8} value={authForm.password} onChange={(e) => setAuthForm({ ...authForm, password: e.target.value })} /></label><button className="social-primary" disabled={busy === 'auth'}>{busy === 'auth' ? '请稍候…' : '进入公司外通讯'}</button></form>
      </section>
    </div>
  );

  if (loading) return <section className="social-management-embedded social-loading-shell"><div className="social-compact-loading"><strong>正在连接公司外通讯…</strong><span>聊天记录仍保存在这台电脑上</span></div></section>;
  if (!loggedIn) return <section className="social-management-embedded social-signed-out" data-decoration-theme={decorationTheme}><div className="friend-workbench"><aside className="friend-sidebar"><div className="friend-sidebar-title"><div><strong>商业伙伴</strong><span>登录后查看好友和群聊</span></div></div><div className="friend-list social-signed-out-list"><div className="friend-list-empty">这里会显示你的在线好友和群聊。</div></div><div className="friend-self social-login-entry"><span className="social-login-avatar" aria-hidden="true">外</span><span><strong>尚未登录</strong><small>登录公司外通讯</small></span><button type="button" className="social-login-button" onClick={() => setAuthDialogOpen(true)}>登录</button></div></aside><section className="friend-main"><div className="friend-placeholder"><span className="social-signed-out-mark" aria-hidden="true">↗</span><h2>连接公司外的伙伴</h2><p>登录后可以和好友私聊、创建在线群聊，也能把自己的秘书邀请进群。</p><button type="button" className="social-primary social-signed-out-action" onClick={() => setAuthDialogOpen(true)}>登录或注册</button></div></section></div>{authDialog}</section>;

  return <section className="social-management-embedded" data-decoration-theme={decorationTheme}><nav className="social-channel-tabs" aria-label="公司外通讯功能"><button type="button" className={channel === 'conversations' ? 'active' : ''} aria-current={channel === 'conversations' ? 'page' : undefined} onClick={() => setChannel('conversations')}>商业伙伴</button><button type="button" className={channel === 'business-circle' ? 'active' : ''} aria-current={channel === 'business-circle' ? 'page' : undefined} onClick={() => setChannel('business-circle')}>商务圈</button></nav>{channel === 'business-circle' && profile ? <BusinessCirclePanel profile={profile} onError={report} /> : <><div className={`friend-workbench ${membersOpen && activeGroup ? 'with-group-members' : ''}`}>
    <aside className="friend-sidebar"><div className="friend-sidebar-title"><div><strong>商业伙伴</strong><span>{groups.length} 个群聊 · {friends.filter((item) => item.online).length} 位好友在线</span></div><div className="friend-quick-actions" aria-label="商业伙伴操作"><button type="button" className={`social-icon-button ${view === 'create-group' ? 'active' : ''}`} aria-label="创建群聊" title="创建群聊" onClick={() => setView('create-group')}><SocialIcon name="group-add" /></button><button type="button" className={`social-icon-button ${view === 'add' ? 'active' : ''}`} aria-label="添加好友" title="添加好友" onClick={() => setView('add')}><SocialIcon name="user-add" /></button><button type="button" className={`social-icon-button ${view === 'requests' ? 'active' : ''}`} aria-label={incomingRequestCount ? `请求与邀请，${incomingRequestCount} 条待处理` : '请求与邀请'} title="请求与邀请" onClick={() => setView('requests')}><SocialIcon name="inbox" />{incomingRequestCount > 0 && <em>{incomingRequestCount}</em>}</button></div></div>
      <div className="friend-list social-conversation-list"><p className="social-list-label">群聊</p>{groups.map((group) => <button type="button" key={group.id} className={view === 'chat' && activeKind === 'group' && activeId === group.id ? 'active' : ''} onClick={() => { setActiveKind('group'); setActiveId(group.id); setView('chat'); }}><span className="social-group-avatar">群</span><span><strong>{group.name}</strong><small>{group.members.length + group.secretaries.length} 位成员</small></span></button>)}<p className="social-list-label">好友</p>{friends.map((friend) => <button type="button" key={friend.profile.user_id} className={view === 'chat' && activeKind === 'friend' && activeId === friend.profile.user_id ? 'active' : ''} onClick={() => { setActiveKind('friend'); setActiveId(friend.profile.user_id); setView('chat'); }}><span className="friend-avatar"><img src={avatar(friend.profile)} alt="" /><i className={friend.online ? 'online' : ''} /></span><span><strong>{friend.profile.display_name}</strong><small>{friend.online ? '在线' : '离线'}</small></span>{Boolean(unreadByFriend[friend.profile.user_id]) && <em>{unreadByFriend[friend.profile.user_id]}</em>}</button>)}</div>
      <div className="friend-self-stack"><div className="friend-self"><span className="friend-avatar"><img src={avatar(profile)} alt="" /><i className="online" /></span><span className="friend-self-profile"><strong>{profile?.display_name}</strong><small>我的在线昵称</small></span><button type="button" className="friend-logout social-icon-button" aria-label="退出登录" title="退出登录" onClick={signOut} disabled={busy === 'logout'}><SocialIcon name="logout" /></button></div>{secretaryAvailable && secretaryPresence && <div className="friend-self friend-secretary-self"><span className="friend-avatar secretary-profile-avatar"><img src={officeCharacterPortraitPath(secretaryAppearance)} alt="" /><SecretaryStatusIcon settings={secretaryPresence} online={secretaryPresence.online} compact /></span><span className="friend-self-profile"><strong>{secretaryName}</strong><small>秘书 · {socialSecretaryStatusLabel(secretaryPresence, secretaryPresence.online)}</small></span><div className="secretary-status-control" ref={secretaryStatusRef}><button type="button" className="secretary-status-trigger" aria-haspopup="dialog" aria-expanded={secretaryStatusOpen} onClick={() => { setSecretaryStatusOpen((value) => !value); setSecretaryCustomOpen(false); }} disabled={busy === 'secretary-presence'}><SecretaryStatusIcon settings={secretaryPresence} online={secretaryPresence.online} /><span>{busy === 'secretary-presence' ? secretarySavingKind === 'custom' ? '保存中…' : '切换中…' : socialSecretaryStatusLabel(secretaryPresence, secretaryPresence.online)}</span><span className="secretary-status-chevron" aria-hidden="true">⌃</span></button>{secretaryStatusOpen && <div className="secretary-status-menu" role="dialog" aria-label="设置秘书在线群状态"><div className="secretary-status-presets">{(['offline', 'listening', 'mention', 'free'] as const).map((preset) => { const settings = SOCIAL_SECRETARY_PRESETS[preset]; const selected = socialSecretaryStatusPreset(secretaryPresence, secretaryPresence.online) === preset; return <button type="button" key={preset} className={selected ? 'selected' : ''} aria-pressed={selected} onClick={() => selectSecretaryPreset(preset)} disabled={busy === 'secretary-presence'}><SecretaryStatusIcon settings={settings} online={preset !== 'offline'} /><span><strong>{socialSecretaryStatusLabel(settings, preset !== 'offline')}</strong><small>{socialSecretaryStatusDescription(settings, preset !== 'offline')}</small></span>{selected && <SocialIcon name="check" />}</button>; })}</div><button type="button" className="secretary-custom-entry" aria-expanded={secretaryCustomOpen} onClick={openSecretaryCustomSettings}>自定义设置 <span aria-hidden="true">›</span></button>{secretaryCustomOpen && <form className="secretary-custom-settings" onSubmit={submitSecretaryCustomSettings}><label><span><strong>接收消息</strong><small>写入秘书 Inbox，不代表立即唤醒</small></span><input type="checkbox" checked={secretaryStatusDraft.receive_messages} onChange={(event) => setSecretaryStatusDraft((current) => ({ ...current, receive_messages: event.target.checked }))} /></label><label className={!secretaryStatusDraft.receive_messages ? 'disabled' : ''}><span><strong>群消息唤醒方式</strong><small>{secretaryStatusDraft.receive_messages ? '决定哪些真人消息启动秘书' : '开启接收消息后生效'}</small></span><select value={secretaryStatusDraft.wake_mode} onChange={(event) => setSecretaryStatusDraft((current) => ({ ...current, wake_mode: event.target.value as SocialSecretaryWakeMode }))} disabled={!secretaryStatusDraft.receive_messages}><option value="disabled">不允许</option><option value="mention">仅 @</option><option value="free">自由</option></select></label><label><span><strong>允许发言</strong><small>控制秘书能否向在线群发送消息</small></span><input type="checkbox" checked={secretaryStatusDraft.allow_speaking} onChange={(event) => setSecretaryStatusDraft((current) => ({ ...current, allow_speaking: event.target.checked }))} /></label><footer><button type="button" onClick={() => setSecretaryCustomOpen(false)}>取消</button><button type="submit" className="social-primary" disabled={busy === 'secretary-presence'}>{secretarySavingKind === 'custom' ? '保存中…' : '保存设置'}</button></footer></form>}</div>}</div></div>}</div></aside>
      <section className="friend-main">{view === 'chat' && (activeFriend || activeGroup) && <><header className="friend-chat-header">{activeFriend ? <span className="friend-avatar large"><img src={avatar(activeFriend.profile)} alt="" /><i className={activeFriend.online ? 'online' : ''} /></span> : <span className="social-group-avatar large">群</span>}<div className="friend-chat-identity">{activeGroup && groupNameEditing ? <form className="group-name-form" onSubmit={renameGroup}><input value={groupNameDraft} maxLength={80} onChange={(event) => setGroupNameDraft(event.target.value)} autoFocus /><button type="submit" className="social-icon-button" aria-label="保存群名" title="保存群名" disabled={!groupNameDraft.trim() || groupNameDraft.trim() === activeGroup.name || busy === 'rename-group'}><SocialIcon name="check" /></button><button type="button" className="social-icon-button" aria-label="取消修改" title="取消修改" onClick={() => { setGroupNameDraft(activeGroup.name); setGroupNameEditing(false); }}><SocialIcon name="close" /></button></form> : <div className="friend-chat-title-line"><h2>{activeFriend?.profile.display_name || activeGroup?.name}</h2>{activeGroup && <button type="button" className="group-name-edit social-icon-button" aria-label="修改群名" title="修改群名" onClick={() => setGroupNameEditing(true)}><SocialIcon name="edit" /></button>}</div>}<p>{activeGroup ? `${activeGroup.members.filter((item) => item.online).length} 位真人在线 · 消息仅实时投递` : activeFriend?.online ? '在线 · 可以聊天' : '离线 · 消息将在对方上线后送达'}</p></div>{activeFriend && <div className="friend-chat-actions"><button type="button" className="danger" disabled={Boolean(busy)} onClick={() => setFriendToRemove(activeFriend)}>删除好友</button></div>}</header><div className="friend-message-list">{!renderedMessages.length && <div className="friend-chat-empty"><strong>还没有消息</strong><span>{activeGroup ? '说句话，群里的好友和秘书会实时收到' : '现在发送，对方上线后也能收到'}</span></div>}{renderedMessages.map((message) => <article key={message.id} className={`friend-message ${message.direction} ${message.bubbleKind}`}><span className="friend-message-avatar" aria-hidden="true"><img src={message.avatarSrc} alt="" /></span><div className="friend-message-content"><strong className="friend-message-author">{message.author}</strong>{message.content && <div className="friend-message-bubble">{message.content}</div>}<SocialMessageAttachments attachments={message.attachments} onPreview={setImagePreview} /><footer><time>{messageTime(message.created_at)}</time>{message.direction === 'outgoing' && <span className={message.status}>{friendMessageStatusLabel(message.status)}</span>}</footer></div></article>)}</div><form className={`friend-composer ${attachmentDragActive ? 'attachment-drag-active' : ''}`} onSubmit={submitMessage} onDragEnter={(event) => dragAttachments(event, 'enter')} onDragLeave={(event) => dragAttachments(event, 'leave')} onDragOver={(event) => dragAttachments(event, 'over')} onDrop={(event) => dragAttachments(event, 'drop')}>{mentionMenuOpen && <div ref={mentionMenuRef} className="friend-mention-menu" role="listbox" aria-label="选择要@的群成员" id="social-group-mention-list">{mentionCandidates.map((candidate, index) => <button key={candidate.id} id={`social-group-mention-${candidate.id}`} type="button" role="option" aria-selected={index === mentionSelectedIndex} className={index === mentionSelectedIndex ? 'selected' : ''} onMouseDown={(event) => { event.preventDefault(); selectMentionCandidate(candidate); }}><span className="friend-avatar"><img src={officeCharacterPortraitPath(candidate.appearance)} alt="" /><i className={candidate.online ? 'online' : ''} /></span><span><strong>{candidate.label}</strong><small>{candidate.participantKind === 'secretary' ? '秘书' : '真人'} · {candidate.online ? '在线' : '离线'}</small></span></button>)}</div>}<SocialPendingAttachments attachments={pendingAttachments} onRemove={removePendingAttachment} onPreview={setImagePreview} disabled={busy === 'message'} />{attachmentError && <div className="social-attachment-error" role="alert">{attachmentError}</div>}{attachmentDragActive && <div className="social-attachment-drop-hint">松开即可添加附件</div>}<textarea ref={composerRef} maxLength={4000} value={draft} onChange={(event) => { const nextDraft = event.target.value; setMentionSelections((current) => reconcileSocialGroupMentionSelections(draft, nextDraft, current)); setDraft(nextDraft); setComposerCursor(event.target.selectionStart); setMentionSelectedIndex(0); setMentionMenuDismissed(false); }} onSelect={(event) => { const nextCursor = event.currentTarget.selectionStart; if (nextCursor !== composerCursor) setMentionMenuDismissed(false); setComposerCursor(nextCursor); }} onClick={(event) => { setComposerCursor(event.currentTarget.selectionStart); setMentionMenuDismissed(false); }} onKeyDown={composerKey} onPaste={pasteAttachments} aria-controls={mentionMenuOpen ? 'social-group-mention-list' : undefined} aria-activedescendant={mentionMenuOpen ? `social-group-mention-${mentionCandidates[mentionSelectedIndex]?.id || mentionCandidates[0]?.id}` : undefined} aria-expanded={activeKind === 'group' ? mentionMenuOpen : undefined} disabled={busy === 'message' || (!activeFriend && !onlineGroup)} placeholder={activeGroup ? `在“${activeGroup.name}”中发消息…` : `给 ${activeFriend?.profile.display_name || '好友'} 发消息…`} /><div className="friend-composer-actions"><span>{attachmentProgress || (activeGroup ? '输入 @ 点名成员 · 附件可粘贴或拖放' : activeFriend?.online ? 'Enter 发送 · 附件可粘贴或拖放' : '对方离线，消息会在其上线后送达')}</span><span className="friend-composer-buttons"><input ref={attachmentInputRef} type="file" multiple tabIndex={-1} onChange={(event) => { addAttachmentFiles(Array.from(event.target.files || [])); event.target.value = ''; }} /><button type="button" className="social-icon-button composer-attachment-button" aria-label="添加附件" title="添加图片或文件" onClick={() => attachmentInputRef.current?.click()} disabled={busy === 'message' || (!activeFriend && !onlineGroup)}><SocialIcon name="attachment" /></button><button className="social-primary social-icon-button composer-send-button" aria-label="发送消息" title="发送消息" disabled={(!draft.trim() && !pendingAttachments.length) || busy === 'message' || (!activeFriend && !onlineGroup)}><SocialIcon name="send" /></button></span></div></form></>}
      {view === 'chat' && !activeFriend && !activeGroup && <div className="friend-placeholder"><h2>选择一个会话</h2><p>可以和好友私聊，也可以发起在线群聊。</p></div>}
      {view === 'add' && <section className="friend-utility"><span>添加好友</span><h2>通过唯一昵称查找</h2><p>昵称全局唯一，只支持精确匹配。</p><form onSubmit={searchNickname}><input value={nickname} onChange={(e) => { setNickname(e.target.value); setCandidate(null); }} placeholder="输入对方的完整昵称" required /><button className="social-primary">查找</button></form>{candidate && candidatePresentation && <article className="friend-candidate"><span className="friend-avatar large"><img src={avatar(candidate.profile)} alt="" /></span><div><strong>{candidate.profile.display_name}</strong><p>{candidatePresentation.description}</p></div>{candidatePresentation.actionLabel && <button className="social-primary compact" type="button" disabled={!candidatePresentation.canSend || busy === 'add-friend'} onClick={submitCandidateFriendRequest}>{busy === 'add-friend' ? '发送中...' : candidatePresentation.actionLabel}</button>}</article>}</section>}
      {view === 'create-group' && <section className="group-create-panel"><header><h2>创建群聊</h2><p>先创建群聊，进入后再邀请好友或加入自己的秘书。</p></header><form onSubmit={submitGroup}><label><span>群聊名称</span><input value={groupName} onChange={(e) => setGroupName(e.target.value)} maxLength={80} placeholder="例如：周末出游讨论" autoFocus required /></label><button className="social-primary" disabled={!groupName.trim() || busy === 'create-group'}>{busy === 'create-group' ? '创建中…' : '创建并进入群聊'}</button></form></section>}
      {view === 'requests' && <section className="friend-utility"><span>请求与邀请</span><h2>等待双方确认</h2><div className="friend-request-list">{groupInvitations.map((item) => <article key={item.id}><span className="social-group-avatar">群</span><div><strong>{item.group_name}</strong><small>{item.direction === 'incoming' ? `${item.inviter.display_name} 邀请你进群` : '等待好友确认'}</small></div>{item.direction === 'incoming' && <footer><button type="button" onClick={() => run(item.id, () => resolveSocialGroupInvitation(item.id, 'reject'))}>拒绝</button><button className="social-primary compact" type="button" onClick={() => run(item.id, () => resolveSocialGroupInvitation(item.id, 'accept'))}>加入</button></footer>}</article>)}{friendRequests.map((item) => <article key={item.id}><span className="friend-avatar"><img src={avatar(item.profile)} alt="" /></span><div><strong>{item.profile.display_name}</strong><small>{item.direction === 'incoming' ? '想添加你为好友' : '等待对方确认'}</small></div>{item.direction === 'incoming' && <footer><button type="button" onClick={() => run(item.id, () => resolveFriendRequest(item.id, 'reject'))}>拒绝</button><button className="social-primary compact" type="button" onClick={() => run(item.id, () => resolveFriendRequest(item.id, 'accept'))}>接受</button></footer>}</article>)}</div></section>}</section>
    {view === 'chat' && activeGroup && <button type="button" className={`group-members-edge-toggle social-icon-button ${membersOpen ? 'open' : 'closed'}`} aria-label={membersOpen ? '收起群成员' : '展开群成员'} title={membersOpen ? '收起群成员' : '展开群成员'} aria-pressed={membersOpen} onClick={() => setMembersOpen((value) => !value)}><SocialIcon name={membersOpen ? 'chevron-right' : 'chevron-left'} /></button>}
    {view === 'chat' && activeGroup && membersOpen && <aside className="social-group-members"><header className="group-members-header"><div><strong>群成员</strong><span>{activeGroup.members.length + activeGroup.secretaries.length} 人</span></div><button type="button" className="group-add-member-button social-icon-button" aria-label="添加群成员" title="添加群成员" onClick={() => { setInvitees([]); setIncludeOwnSecretary(false); setAddMembersOpen(true); }}><SocialIcon name="plus" /></button></header><div className="group-participant-list">{activeGroup.members.map((member) => {
      const action = socialGroupPrivateChatAction({ participantKind: 'human', participantUserId: member.profile.user_id, currentUserId: profile?.user_id || '', isFriend: friends.some((friend) => friend.profile.user_id === member.profile.user_id) });
      const participantKey = `human-${member.profile.user_id}`;
      return <article key={participantKey}><span className="friend-avatar"><img src={avatar(member.profile)} alt="" /><i className={member.online ? 'online' : ''} /></span><span className="group-participant-copy"><strong>{member.profile.display_name}</strong><small>{member.role === 'owner' ? '群主' : '真人'} · {member.online ? '在线' : '离线'}</small></span>{action && <button type="button" className="social-icon-button group-participant-chat" aria-label={`和${member.profile.display_name}私聊`} title="私聊" onClick={() => openFriendPrivateChat(member.profile.user_id)}><SocialIcon name="chat" /></button>}</article>;
    })}{activeGroup.secretaries.map((item) => {
      const action = socialGroupPrivateChatAction({ participantKind: 'secretary', participantOwnerUserId: item.owner_user_id, currentUserId: profile?.user_id || '' });
      const participantKey = `secretary-${item.owner_user_id}-${item.secretary_id}`;
      const settings = socialSecretarySettingsFromGroup(item);
      const description = socialSecretaryStatusDescription(settings, item.online);
      return <article key={participantKey}><span className="friend-avatar secretary-profile-avatar"><img src={officeCharacterPortraitPath(item.appearance)} alt="" /><SecretaryStatusIcon settings={settings} online={item.online} compact /></span><span className="group-participant-copy" title={description}><strong>{item.display_name}</strong><small>秘书 · {socialSecretaryStatusLabel(settings, item.online)}</small></span>{action && <button type="button" className="social-icon-button group-participant-chat" aria-label={`和${item.display_name}私聊`} title="私聊" onClick={openOwnSecretaryPrivateChat}><SocialIcon name="chat" /></button>}</article>;
    })}</div></aside>}
  </div>{activeGroup && addMembersOpen && <div className="group-member-dialog-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget && busy !== 'add-group-participants') setAddMembersOpen(false); }}><section className="group-member-dialog" role="dialog" aria-modal="true" aria-labelledby="group-member-dialog-title"><header><div><h2 id="group-member-dialog-title">添加群成员</h2><p>选择真人或自己的秘书；好友确认邀请后加入。</p></div><button type="button" className="social-icon-button" aria-label="关闭" title="关闭" onClick={() => setAddMembersOpen(false)} disabled={busy === 'add-group-participants'}><SocialIcon name="close" /></button></header><form onSubmit={addGroupParticipants}><div className="group-member-picker">{eligibleGroupFriends.map((friend) => <label key={`candidate-human-${friend.profile.user_id}`}><input type="checkbox" checked={invitees.includes(friend.profile.user_id)} onChange={() => setInvitees((items) => items.includes(friend.profile.user_id) ? items.filter((id) => id !== friend.profile.user_id) : [...items, friend.profile.user_id])} /><span className="friend-avatar"><img src={avatar(friend.profile)} alt="" /><i className={friend.online ? 'online' : ''} /></span><span><strong>{friend.profile.display_name}</strong><small>真人 · {friend.online ? '在线' : '离线'}</small></span></label>)}{!ownSecretary && <label><input type="checkbox" checked={includeOwnSecretary} onChange={(event) => setIncludeOwnSecretary(event.target.checked)} /><span className="friend-avatar secretary-profile-avatar"><img src={officeCharacterPortraitPath(secretaryAppearance)} alt="" /></span><span><strong>{profile?.display_name}的秘书</strong><small>秘书 · 直接加入</small></span></label>}{!eligibleGroupFriends.length && ownSecretary && <p className="group-member-picker-empty">当前没有可添加的成员</p>}</div><footer><button type="button" onClick={() => setAddMembersOpen(false)} disabled={busy === 'add-group-participants'}>取消</button><button className="social-primary" type="submit" disabled={!selectedParticipantCount || busy === 'add-group-participants'}>{busy === 'add-group-participants' ? '添加中…' : `添加${selectedParticipantCount ? `（${selectedParticipantCount}）` : ''}`}</button></footer></form></section></div>}
    {friendToRemove && <div className="friend-remove-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget && busy !== 'remove-friend') setFriendToRemove(null); }}><section className="friend-remove-dialog" role="alertdialog" aria-modal="true" aria-labelledby="friend-remove-title" aria-describedby="friend-remove-description" onMouseDown={(event) => event.stopPropagation()} onKeyDown={(event) => { if (event.key === 'Escape' && busy !== 'remove-friend') { event.stopPropagation(); setFriendToRemove(null); } }}><header><h2 id="friend-remove-title">删除好友</h2><button type="button" aria-label="关闭删除确认" disabled={busy === 'remove-friend'} onClick={() => setFriendToRemove(null)}>×</button></header><div className="friend-remove-body"><span className="friend-avatar large"><img src={avatar(friendToRemove.profile)} alt="" /></span><div><strong>确定删除“{friendToRemove.profile.display_name}”吗？</strong><p id="friend-remove-description">删除后，你们将不能继续私聊或看到彼此的在线状态。共同群聊不会受影响，双方电脑中已有的聊天记录会保留。</p></div></div><footer><button ref={removeCancelRef} type="button" disabled={busy === 'remove-friend'} onClick={() => setFriendToRemove(null)}>取消</button><button className="friend-remove-confirm" type="button" disabled={busy === 'remove-friend'} onClick={confirmRemoveFriend}>{busy === 'remove-friend' ? '正在删除…' : '确认删除'}</button></footer></section></div>}
    <SocialImagePreviewDialog preview={imagePreview} onClose={() => setImagePreview(null)} /></>}</section>;
}
