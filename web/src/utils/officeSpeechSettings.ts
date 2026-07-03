import type { TextToSpeechSettings } from '../types/events';

export function officeSpeechSettingsWithEnabled(settings: TextToSpeechSettings, enabled: boolean): TextToSpeechSettings {
  return {
    ...settings,
    enabled,
  };
}

export function officeSpeechToggleAriaLabel(enabled: boolean, saving = false) {
  if (saving) return '正在保存秘书语音播报设置';
  return enabled ? '关闭秘书语音播报' : '开启秘书语音播报';
}
