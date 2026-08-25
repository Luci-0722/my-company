import { SETTINGS_AUTOSAVE_DELAY_MS, settingsAutosaveDelay, settingsAutosaveState, settingsAutosaveStateLabel } from './settingsAutosave';

if (settingsAutosaveState(false, false, '') !== 'saved') {
  throw new Error('没有修改和保存任务时应显示已自动保存');
}

if (settingsAutosaveState(true, false, '') !== 'pending') {
  throw new Error('有待保存修改时应显示等待自动保存');
}

if (settingsAutosaveState(true, true, '') !== 'saving') {
  throw new Error('保存进行中应优先显示正在自动保存');
}

if (settingsAutosaveState(false, false, '网络不可用') !== 'failed') {
  throw new Error('保存失败时应显示失败状态');
}

if (settingsAutosaveDelay('text', 'input') !== SETTINGS_AUTOSAVE_DELAY_MS) {
  throw new Error('文本输入应使用防抖自动保存');
}

if (settingsAutosaveDelay('checkbox', 'input') !== 0 || settingsAutosaveDelay('', 'select') !== 0) {
  throw new Error('选择项和开关应立即自动保存');
}

if (settingsAutosaveDelay('password', 'input', 'blur') !== null) {
  throw new Error('密钥输入过程中不应触发定时自动保存');
}

if (settingsAutosaveStateLabel('saving') !== '正在自动保存…') {
  throw new Error('自动保存状态应使用面向用户的中文文案');
}
