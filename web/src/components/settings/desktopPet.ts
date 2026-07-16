export const desktopPetPreviewImage = '/assets/office-sprites/character-bases/assistant-01.png';
export const desktopPetAutoStartLabel = '自动启动';

export function desktopPetLaunchURL(apiBase = '') {
  const base = apiBase.replace(/\/+$/, '');
  return `${base}/api/desktop-pet/open`;
}

export function desktopPetLaunchButtonLabel(opening: boolean) {
  return opening ? '正在打开...' : '打开秘书桌宠';
}
