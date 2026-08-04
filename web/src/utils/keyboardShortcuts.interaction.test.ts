import { friendComposerShortcutAction, officeDialogueShortcutAction, officeDockShortcutAction, officeVoiceShortcutAction, settingsHaveUnsavedChanges, shouldCloseSettings } from './keyboardShortcuts';

if (friendComposerShortcutAction({ key: 'Enter', shiftKey: false, isComposing: false }) !== 'send') {
  throw new Error('好友聊天输入框按 Enter 应发送消息');
}

if (friendComposerShortcutAction({ key: 'Enter', shiftKey: true, isComposing: false }) !== 'none') {
  throw new Error('好友聊天输入框按 Shift+Enter 应保留换行');
}

if (friendComposerShortcutAction({ key: 'Enter', shiftKey: false, isComposing: true }) !== 'none') {
  throw new Error('中文输入法选字时按 Enter 不应发送消息');
}

if (officeDialogueShortcutAction({ key: 'Enter', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'quick-dialogue') {
  throw new Error('Enter 应打开办公室快速聊天输入框');
}

if (officeDialogueShortcutAction({ key: 'Enter', altKey: true, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'open-chat') {
  throw new Error('Alt+Enter 应进入单独聊天页面');
}

if (officeDialogueShortcutAction({ key: 'Enter', altKey: false, shiftKey: false, metaKey: true, ctrlKey: false, isComposing: false }) !== 'open-chat') {
  throw new Error('Mac 上 Command+Enter 应进入单独聊天页面');
}

if (officeDialogueShortcutAction({ key: 'Enter', altKey: false, shiftKey: true, metaKey: false, ctrlKey: false, isComposing: false }) !== 'none') {
  throw new Error('Shift+Enter 不应触发办公室快捷聊天');
}

if (officeDialogueShortcutAction({ key: 'Enter', altKey: true, shiftKey: false, metaKey: true, ctrlKey: false, isComposing: false }) !== 'open-chat') {
  throw new Error('Alt+Command+Enter 也应进入单独聊天页面');
}

if (officeDockShortcutAction({ key: 'g', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'team-list') {
  throw new Error('G 应打开团队列表');
}

if (officeDockShortcutAction({ key: 'C', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'company-chat') {
  throw new Error('C 应打开公司通讯');
}

if (officeDockShortcutAction({ key: 'm', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'company-management') {
  throw new Error('M 应打开公司管理');
}

if (officeDockShortcutAction({ key: 'A', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'approval-center') {
  throw new Error('A 应打开审批中心');
}

if (officeDockShortcutAction({ key: 'O', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'return-office') {
  throw new Error('O 应回到董事长办公室');
}

if (officeDockShortcutAction({ key: 'g', altKey: true, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'none') {
  throw new Error('带修饰键的 G 不应触发团队列表快捷键');
}

if (officeDockShortcutAction({ key: 'g', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: true }) !== 'none') {
  throw new Error('输入法组合中不应触发办公室入口快捷键');
}

if (officeVoiceShortcutAction({ key: ' ', repeat: false, altKey: false, shiftKey: false, metaKey: false, ctrlKey: false }, { isTextEditing: false, blockedByOverlay: false }) !== 'start') {
  throw new Error('办公室场景按住空格应开始语音输入');
}

if (officeVoiceShortcutAction({ key: 'Spacebar', repeat: false, altKey: false, shiftKey: false, metaKey: false, ctrlKey: false }, { isTextEditing: false, blockedByOverlay: false }) !== 'start') {
  throw new Error('旧浏览器 Spacebar 键值也应开始语音输入');
}

if (officeVoiceShortcutAction({ key: ' ', repeat: true, altKey: false, shiftKey: false, metaKey: false, ctrlKey: false }, { isTextEditing: false, blockedByOverlay: false }) !== 'none') {
  throw new Error('按住空格的重复 keydown 不应反复开始录音');
}

if (officeVoiceShortcutAction({ key: ' ', repeat: false, altKey: false, shiftKey: false, metaKey: false, ctrlKey: false }, { isTextEditing: true, blockedByOverlay: false }) !== 'none') {
  throw new Error('正在输入文本时空格应保留给文本输入');
}

if (officeVoiceShortcutAction({ key: ' ', repeat: false, altKey: true, shiftKey: false, metaKey: false, ctrlKey: false }, { isTextEditing: false, blockedByOverlay: false }) !== 'none') {
  throw new Error('带修饰键的空格不应触发办公室语音输入');
}

if (officeVoiceShortcutAction({ key: ' ', repeat: false, altKey: false, shiftKey: false, metaKey: false, ctrlKey: false }, { isTextEditing: false, blockedByOverlay: true }) !== 'none') {
  throw new Error('聊天层或导航弹窗打开时空格不应触发办公室语音输入');
}

if (shouldCloseSettings(false, () => false) !== true) {
  throw new Error('设置没有未保存内容时 Esc 应直接退出');
}

if (shouldCloseSettings(true, () => false) !== false) {
  throw new Error('设置有未保存内容且用户取消时不应退出');
}

if (shouldCloseSettings(true, () => true) !== true) {
  throw new Error('设置有未保存内容且用户确认时应退出');
}

if (settingsHaveUnsavedChanges(false, [true]) !== false) {
  throw new Error('设置初始化完成前不应把加载中的快照差异判定为未保存内容');
}

if (settingsHaveUnsavedChanges(true, [false, false]) !== false) {
  throw new Error('设置初始化完成且没有快照差异时不应提示保存');
}

if (settingsHaveUnsavedChanges(true, [false, true]) !== true) {
  throw new Error('设置初始化完成后应保留真实修改提醒');
}
