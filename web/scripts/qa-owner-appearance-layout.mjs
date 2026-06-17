import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { dirname, resolve } from 'node:path';

const scriptDir = dirname(fileURLToPath(import.meta.url));
const cssPath = resolve(scriptDir, '../src/styles/pixel-office.css');
const css = readFileSync(cssPath, 'utf8');

const ownerPickerRule = css.match(/\.owner-appearance-picker\s*\{(?<body>[^}]*)\}/)?.groups?.body || '';
const mobileOwnerPickerRule = css.match(/@media[^{]*max-width:\s*720px[\s\S]*?\.owner-appearance-picker\s*\{(?<body>[^}]*)\}/)?.groups?.body || '';
const ownerButtonRule = css.match(/\.owner-appearance-option\s*\{(?<body>[^}]*)\}/)?.groups?.body || '';

if (!/grid-template-columns:\s*repeat\(auto-fit,\s*minmax\(128px,\s*1fr\)\)/.test(ownerPickerRule)) {
  throw new Error('首次引导形象卡片列宽不能低于 128px，否则中文名称会被压成逐字换行');
}

if (/grid-template-columns:\s*repeat\(4,\s*minmax\(0,\s*1fr\)\)/.test(mobileOwnerPickerRule)) {
  throw new Error('移动端形象卡片不能强制四列，窄屏会把头像和名称挤坏');
}

if (!/align-content:\s*start/.test(ownerButtonRule)) {
  throw new Error('形象卡片内容需要从顶部稳定排列，避免头像和名称在高卡片中错位');
}
