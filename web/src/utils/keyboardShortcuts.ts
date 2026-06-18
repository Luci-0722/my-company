export type ShortcutKeyEvent = {
  key: string;
  altKey?: boolean;
  shiftKey?: boolean;
  metaKey?: boolean;
  ctrlKey?: boolean;
  isComposing?: boolean;
};

export type OfficeDialogueShortcutAction = 'quick-dialogue' | 'open-chat' | 'none';
export type OfficeDockShortcutAction = 'team-list' | 'company-chat' | 'company-management' | 'return-office' | 'none';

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
  if (key === 'o') return 'return-office';
  return 'none';
}

export function shouldCloseSettings(hasUnsavedChanges: boolean, confirmClose: () => boolean) {
  return !hasUnsavedChanges || confirmClose();
}
