import { shouldLoadAudioDevices, SPEECH_SETTINGS_TABS } from './speechSettings';

const expectedTabs = [
  ['models', '语音模型'],
  ['devices', '听说设备'],
  ['interaction', '交互方式'],
];

if (JSON.stringify(SPEECH_SETTINGS_TABS.map((tab) => [tab.id, tab.label])) !== JSON.stringify(expectedTabs)) {
  throw new Error('语音设置必须按模型、设备、交互三个层级组织');
}

if (shouldLoadAudioDevices('companyInfo', 'devices', false)) {
  throw new Error('打开公司管理时不能提前读取音频设备');
}
if (!shouldLoadAudioDevices('speech', 'devices', false)) {
  throw new Error('进入听说设备页时必须读取音频设备');
}
if (shouldLoadAudioDevices('speech', 'devices', true)) {
  throw new Error('同一次公司管理会话不能重复自动读取音频设备');
}
