import { officeDialogueShortcutAction, officeDockShortcutAction, shouldCloseSettings } from './keyboardShortcuts';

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

if (officeDockShortcutAction({ key: 'O', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'return-office') {
  throw new Error('O 应回到董事长办公室');
}

if (officeDockShortcutAction({ key: 'g', altKey: true, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: false }) !== 'none') {
  throw new Error('带修饰键的 G 不应触发团队列表快捷键');
}

if (officeDockShortcutAction({ key: 'g', altKey: false, shiftKey: false, metaKey: false, ctrlKey: false, isComposing: true }) !== 'none') {
  throw new Error('输入法组合中不应触发办公室入口快捷键');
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
