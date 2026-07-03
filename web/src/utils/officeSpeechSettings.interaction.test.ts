import type { TextToSpeechSettings } from '../types/events';
import { officeSpeechSettingsWithEnabled, officeSpeechToggleAriaLabel } from './officeSpeechSettings';

const baseSettings: TextToSpeechSettings = {
  apiKey: '',
  apiKeyConfigured: true,
  workspaceId: 'llm-voice-space',
  model: 'qwen3-tts-flash',
  voice: 'Cherry',
  language: 'Chinese',
  instructions: '用冷静、干练的语气朗读。',
  endpoint: 'https://llm-voice-space.cn-beijing.maas.aliyuncs.com/api/v1',
  enabled: true,
  playbackMode: 'interrupt',
};

const disabled = officeSpeechSettingsWithEnabled(baseSettings, false);
if (disabled.enabled !== false) {
  throw new Error('快捷关闭秘书语音播报时必须把 enabled 设为 false');
}
if (disabled.model !== baseSettings.model || disabled.voice !== baseSettings.voice || disabled.playbackMode !== baseSettings.playbackMode) {
  throw new Error('快捷开关不能覆盖语音模型、音色或播放方式配置');
}
if (baseSettings.enabled !== true) {
  throw new Error('快捷开关不能直接修改原始设置对象');
}

const enabled = officeSpeechSettingsWithEnabled(disabled, true);
if (enabled.enabled !== true) {
  throw new Error('快捷开启秘书语音播报时必须把 enabled 设为 true');
}
if (officeSpeechToggleAriaLabel(true) !== '关闭秘书语音播报') {
  throw new Error('开启状态下按钮文案必须提示可关闭秘书语音播报');
}
if (officeSpeechToggleAriaLabel(false) !== '开启秘书语音播报') {
  throw new Error('关闭状态下按钮文案必须提示可开启秘书语音播报');
}
if (officeSpeechToggleAriaLabel(true, true) !== '正在保存秘书语音播报设置') {
  throw new Error('保存中按钮文案必须说明正在保存秘书语音播报设置');
}
