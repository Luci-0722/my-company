export type ShortcutKeyEvent = {
  key: string;
  altKey?: boolean;
  shiftKey?: boolean;
  metaKey?: boolean;
  ctrlKey?: boolean;
  isComposing?: boolean;
};

export type OfficeDialogueShortcutAction = 'quick-dialogue' | 'open-chat' | 'none';

export function officeDialogueShortcutAction(event: ShortcutKeyEvent): OfficeDialogueShortcutAction {
  if (event.key !== 'Enter' || event.isComposing) return 'none';
  if (event.shiftKey || event.ctrlKey) return 'none';
  return event.altKey || event.metaKey ? 'open-chat' : 'quick-dialogue';
}

export function shouldCloseSettings(hasUnsavedChanges: boolean, confirmClose: () => boolean) {
  return !hasUnsavedChanges || confirmClose();
}
