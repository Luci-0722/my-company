export type ShortcutKeyEvent = {
  key: string;
  repeat?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
  metaKey?: boolean;
  ctrlKey?: boolean;
  isComposing?: boolean;
};

export type OfficeDialogueShortcutAction = 'quick-dialogue' | 'open-chat' | 'none';
export type OfficeDockShortcutAction = 'team-list' | 'company-chat' | 'company-management' | 'approval-center' | 'return-office' | 'none';
export type OfficeVoiceShortcutAction = 'start' | 'none';
export type FriendComposerShortcutAction = 'send' | 'none';

export function friendComposerShortcutAction(event: ShortcutKeyEvent): FriendComposerShortcutAction {
  if (event.key !== 'Enter' || event.isComposing || event.shiftKey) return 'none';
  return 'send';
}

export function officeDialogueShortcutAction(event: ShortcutKeyEvent): OfficeDialogueShortcutAction {
  if (event.key !== 'Enter' || event.isComposing) return 'none';
  if (event.shiftKey || event.ctrlKey) return 'none';
  return event.altKey || event.metaKey ? 'open-chat' : 'quick-dialogue';
}

export function officeDockShortcutAction(event: ShortcutKeyEvent): OfficeDockShortcutAction {
  if (event.isComposing || event.altKey || event.shiftKey || event.metaKey || event.ctrlKey) return 'none';
  const key = event.key.toLowerCase();
  if (key === 'g') return 'team-list';
  if (key === 'c') return 'company-chat';
  if (key === 'm') return 'company-management';
  if (key === 'a') return 'approval-center';
  if (key === 'o') return 'return-office';
  return 'none';
}

export function officeVoiceShortcutAction(
  event: ShortcutKeyEvent,
  state: { isTextEditing: boolean; blockedByOverlay: boolean },
): OfficeVoiceShortcutAction {
  const isSpace = event.key === ' ' || event.key === 'Space' || event.key === 'Spacebar';
  if (!isSpace || event.repeat || event.isComposing) return 'none';
  if (event.altKey || event.shiftKey || event.metaKey || event.ctrlKey) return 'none';
  if (state.isTextEditing || state.blockedByOverlay) return 'none';
  return 'start';
}

export function shouldCloseSettings(hasUnsavedChanges: boolean, confirmClose: () => boolean) {
  return !hasUnsavedChanges || confirmClose();
}

export function settingsHaveUnsavedChanges(initialized: boolean, changes: boolean[]) {
  return initialized && changes.some(Boolean);
}
