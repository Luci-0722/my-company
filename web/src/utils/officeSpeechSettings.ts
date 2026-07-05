import type { TextToSpeechSettings, TextToSpeechVoiceInputMode } from '../types/events';

export function officeSpeechSettingsWithEnabled(settings: TextToSpeechSettings, enabled: boolean): TextToSpeechSettings {
  return {
    ...settings,
    enabled,
  };
}

export function officeSpeechSettingsWithVoiceInputMode(settings: TextToSpeechSettings, voiceInputMode: TextToSpeechVoiceInputMode): TextToSpeechSettings {
  return {
    ...settings,
    voiceInputMode,
  };
}

export function officeSpeechToggleAriaLabel(enabled: boolean, saving = false) {
  if (saving) return '正在保存秘书语音播报设置';
  return enabled ? '关闭秘书语音播报' : '开启秘书语音播报';
}

export function officeSpeechVoiceInputModeLabel(mode: TextToSpeechVoiceInputMode) {
  return mode === 'always_on' ? '常开' : '按空格';
}
