import { officeDialogueShortcutAction, shouldCloseSettings } from './keyboardShortcuts';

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

if (shouldCloseSettings(false, () => false) !== true) {
  throw new Error('设置没有未保存内容时 Esc 应直接退出');
}

if (shouldCloseSettings(true, () => false) !== false) {
  throw new Error('设置有未保存内容且用户取消时不应退出');
}

if (shouldCloseSettings(true, () => true) !== true) {
  throw new Error('设置有未保存内容且用户确认时应退出');
}
