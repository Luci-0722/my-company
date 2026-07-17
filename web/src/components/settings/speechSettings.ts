export const SPEECH_SETTINGS_TABS = [
  { id: 'models', label: '语音模型' },
  { id: 'devices', label: '听说设备' },
  { id: 'interaction', label: '交互方式' },
] as const;

export type SpeechSettingsTab = typeof SPEECH_SETTINGS_TABS[number]['id'];
