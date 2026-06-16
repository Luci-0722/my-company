export const desktopPetPreviewImage = '/assets/desktop-pet/assistant-01-idle.png';

export function desktopPetLaunchURL(apiBase = '') {
  const base = apiBase.replace(/\/+$/, '');
  return `${base}/api/desktop-pet/open`;
}

export function desktopPetLaunchButtonLabel(opening: boolean) {
  return opening ? '正在打开...' : '打开秘书桌宠';
}
