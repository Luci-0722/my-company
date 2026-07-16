import type { MessageSubmitOptions, TextToSpeechSettings, TextToSpeechVoiceInputMode, TextToSpeechVoiceSendMode } from '../types/events';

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

export function officeSpeechSettingsWithVoiceSendMode(settings: TextToSpeechSettings, voiceSendMode: TextToSpeechVoiceSendMode): TextToSpeechSettings {
  return {
    ...settings,
    voiceSendMode,
  };
}

export function officeSpeechToggleAriaLabel(enabled: boolean, saving = false) {
  if (saving) return '正在保存秘书语音播报设置';
  return enabled ? '关闭秘书语音播报' : '开启秘书语音播报';
}

export function officeSpeechVoiceInputModeLabel(mode: TextToSpeechVoiceInputMode) {
  return mode === 'always_on' ? '常开' : '按空格';
}

export function officeSpeechVoiceSendModeLabel(mode: TextToSpeechVoiceSendMode) {
  return mode === 'interrupt' ? '打断' : '排队';
}

export function shouldInterruptVoiceSubmission(
  activeRunId: string,
  source: MessageSubmitOptions['source'],
  voiceSendMode: TextToSpeechVoiceSendMode,
) {
  return Boolean(activeRunId) && source === 'voice' && voiceSendMode === 'interrupt';
}
