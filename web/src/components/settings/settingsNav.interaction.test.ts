import { SETTINGS_NAV_ITEMS } from './SettingsNav';

if (SETTINGS_NAV_ITEMS.length !== 8) {
  throw new Error('设置侧栏必须包含 8 个导航选项');
}

for (const item of SETTINGS_NAV_ITEMS) {
  if (!item.artworkSrc.startsWith('/assets/settings-nav/')) {
    throw new Error(`${item.label} 必须配置专属设置导航美术图片`);
  }
  if (!item.artworkSrc.endsWith('.png')) {
    throw new Error(`${item.label} 的设置导航美术图片必须使用 PNG`);
  }
  if (!/[\u4e00-\u9fff]/.test(item.description)) {
    throw new Error(`${item.label} 必须提供中文文字指引`);
  }
}

const artworkPaths = new Set(SETTINGS_NAV_ITEMS.map((item) => item.artworkSrc));

if (artworkPaths.size !== SETTINGS_NAV_ITEMS.length) {
  throw new Error('每个设置导航选项都必须使用互不重复的美术图片');
}
