import { SPEECH_SETTINGS_TABS } from './speechSettings';

const expectedTabs = [
  ['models', '语音模型'],
  ['devices', '听说设备'],
  ['interaction', '交互方式'],
];

if (JSON.stringify(SPEECH_SETTINGS_TABS.map((tab) => [tab.id, tab.label])) !== JSON.stringify(expectedTabs)) {
  throw new Error('语音设置必须按模型、设备、交互三个层级组织');
}
