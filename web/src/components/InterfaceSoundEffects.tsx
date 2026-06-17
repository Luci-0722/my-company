import { useEffect } from 'react';
import { playUiSound, type UiSoundEffect } from '../utils/uiSoundEffects';

function isEditableTarget(target: EventTarget | null) {
  return target instanceof HTMLElement
    && Boolean(target.closest('input, textarea, select, [contenteditable="true"]'));
}

function buttonText(element: HTMLElement) {
  return [
    element.getAttribute('aria-label') || '',
    element.getAttribute('title') || '',
    element.textContent || '',
  ].join(' ');
}

function effectForTarget(element: HTMLElement): UiSoundEffect {
  const text = buttonText(element);
  if (/返回办公室|回到办公室|进入办公室/.test(text)) {
    return 'enter-office';
  }
  if (
    element.closest('.pixel-office-control-dock, .pixel-office-quick-actions, .pixel-office-company-directory')
    || /团队聊天|团队管理|团队列表|公司通讯|公司管理|配置模型|创建团队/.test(text)
  ) {
    return 'open-entry';
  }
  if (
    element.closest('.team-tabs, .team-chat-detail-tabs, .employee-detail-tabs, .employee-memory-tabs, .skill-market-tabs, .model-config-tabs')
    || element.getAttribute('role') === 'tab'
  ) {
    return 'switch-tab';
  }
  return 'select';
}

export function InterfaceSoundEffects() {
  useEffect(() => {
    function handlePointerDown(event: PointerEvent) {
      if (event.defaultPrevented || event.button !== 0 || isEditableTarget(event.target)) {
        return;
      }
      const target = event.target;
      if (!(target instanceof HTMLElement)) {
        return;
      }
      const control = target.closest<HTMLElement>('button, a[href], [role="button"], [role="tab"]');
      if (!control || control.closest('.background-music-control')) {
        return;
      }
      if (control instanceof HTMLButtonElement && control.disabled) {
        return;
      }
      if (control.getAttribute('aria-disabled') === 'true') {
        return;
      }
      playUiSound(effectForTarget(control));
    }

    document.addEventListener('pointerdown', handlePointerDown, true);
    return () => document.removeEventListener('pointerdown', handlePointerDown, true);
  }, []);

  return null;
}
