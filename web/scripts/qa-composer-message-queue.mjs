import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const responsiveCss = fs.readFileSync(path.join(root, 'src/styles/responsive.css'), 'utf8');
const pixelOfficeChatCss = fs.readFileSync(path.join(root, 'src/styles/pixel-office-chat.css'), 'utf8');

function requireRule(css, selector, checks) {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const match = css.match(new RegExp(`${escaped}\\s*\\{([^}]*)\\}`, 'm'));
  if (!match) {
    throw new Error(`缺少 ${selector} 样式规则`);
  }
  const body = match[1];
  for (const check of checks) {
    if (!body.includes(check)) {
      throw new Error(`${selector} 需要包含 ${check}`);
    }
  }
}

requireRule(responsiveCss, '.composer-message-queue', [
  'position: absolute',
  'bottom: calc(100% + 8px)',
  'max-height:',
  'overflow: auto',
]);

requireRule(responsiveCss, '.composer-message-queue-item', [
  'min-height: 36px',
  'padding: 6px 8px',
]);

requireRule(pixelOfficeChatCss, '.pixel-office-chat-panel .composer-message-queue-item button', [
  'display: inline-flex',
  'width: auto',
  'white-space: nowrap',
]);
