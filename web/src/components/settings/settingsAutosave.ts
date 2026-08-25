export const SETTINGS_AUTOSAVE_DELAY_MS = 800;

export type SettingsAutosaveState = 'saved' | 'pending' | 'saving' | 'failed';

export function settingsAutosaveState(dirty: boolean, saving: boolean, failure: string): SettingsAutosaveState {
  if (failure) return 'failed';
  if (saving) return 'saving';
  if (dirty) return 'pending';
  return 'saved';
}

export function settingsAutosaveDelay(controlType: string, tagName: string, mode = ''): number | null {
  if (mode === 'blur') return null;
  const normalizedTagName = tagName.toLowerCase();
  if (normalizedTagName === 'textarea') return SETTINGS_AUTOSAVE_DELAY_MS;
  if (normalizedTagName === 'select') return 0;
  return ['checkbox', 'radio', 'range'].includes(controlType.toLowerCase())
    ? 0
    : SETTINGS_AUTOSAVE_DELAY_MS;
}

export function settingsAutosaveStateLabel(state: SettingsAutosaveState) {
  switch (state) {
    case 'pending':
      return '等待自动保存';
    case 'saving':
      return '正在自动保存…';
    case 'failed':
      return '自动保存失败';
    default:
      return '已自动保存';
  }
}
