import { desktopPetAutoStartLabel, desktopPetLaunchButtonLabel, desktopPetLaunchURL, desktopPetPreviewImage } from './desktopPet';

if (desktopPetLaunchURL('http://127.0.0.1:8765/') !== 'http://127.0.0.1:8765/api/desktop-pet/open') {
  throw new Error('桌宠打开入口应复用当前 API 地址并指向打开桌宠接口');
}

if (desktopPetLaunchURL('') !== '/api/desktop-pet/open') {
  throw new Error('未配置 API_BASE 时桌宠打开入口应使用同源 API');
}

if (desktopPetLaunchButtonLabel(false) !== '打开秘书桌宠') {
  throw new Error('空闲状态下按钮应提示打开秘书桌宠');
}

if (desktopPetLaunchButtonLabel(true) !== '正在打开...') {
  throw new Error('打开中按钮应显示处理中状态');
}

if (desktopPetPreviewImage !== '/assets/office-sprites/character-bases/assistant-01.png') {
  throw new Error('秘书桌宠设置区应使用精致桌宠图作为预览');
}

if (desktopPetAutoStartLabel !== '自动启动') {
  throw new Error('秘书桌宠设置区应提供“自动启动”配置项');
}
