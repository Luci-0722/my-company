import { SETTINGS_NAV_ITEMS } from './SettingsNav';

if (SETTINGS_NAV_ITEMS.length !== 13) {
  throw new Error('设置侧栏必须包含 13 个导航选项');
}

if (!SETTINGS_NAV_ITEMS.some(item => item.tab === 'observability' && item.label === '运行诊断')) throw new Error('公司管理必须包含运行诊断入口');
if (SETTINGS_NAV_ITEMS.find(item => item.tab === 'observability')?.artworkSrc !== '/assets/settings-nav/observability.png') throw new Error('运行诊断应使用与其他设置项一致的像素插画 PNG');

if (SETTINGS_NAV_ITEMS[0]?.tab !== 'companyInfo' || SETTINGS_NAV_ITEMS[0]?.label !== '公司信息') {
  throw new Error('公司信息必须作为独立设置栏目放在公司形象之前');
}

if (SETTINGS_NAV_ITEMS[1]?.tab !== 'longMemory' || SETTINGS_NAV_ITEMS[1]?.label !== '长期记忆') {
  throw new Error('长期记忆必须作为独立公司级栏目紧跟公司信息');
}

if (SETTINGS_NAV_ITEMS[2]?.tab !== 'appearance' || SETTINGS_NAV_ITEMS[2]?.label !== '公司形象') {
  throw new Error('公司形象栏目只应保留装修、字体和桌宠设置');
}

if (SETTINGS_NAV_ITEMS[4]?.tab !== 'speech' || SETTINGS_NAV_ITEMS[4]?.label !== '语音设置') {
  throw new Error('语音设置必须作为独立栏目放在模型配置之后');
}

if (!SETTINGS_NAV_ITEMS[4]?.description.includes('转写')) {
  throw new Error('语音设置说明必须包含语音转文字配置');
}

for (const item of SETTINGS_NAV_ITEMS) {
  if (!item.artworkSrc.startsWith('/assets/settings-nav/')) {
    throw new Error(`${item.label} 必须配置专属设置导航美术图片`);
  }
  if (!/\.(png|svg)$/.test(item.artworkSrc)) {
    throw new Error(`${item.label} 的设置导航美术图片必须使用 PNG 或 SVG`);
  }
  if (!/[\u4e00-\u9fff]/.test(item.description)) {
    throw new Error(`${item.label} 必须提供中文文字指引`);
  }
}

const artworkPaths = new Set(SETTINGS_NAV_ITEMS.map((item) => item.artworkSrc));

if (artworkPaths.size !== SETTINGS_NAV_ITEMS.length) {
  throw new Error('每个设置导航选项都必须使用互不重复的美术图片');
}
