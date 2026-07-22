import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

import { MarkdownContent } from './MarkdownContent';

const markup = renderToStaticMarkup(
  <MarkdownContent>[查看结果](https://example.com/result)</MarkdownContent>,
);

if (!markup.includes('href="https://example.com/result"')) {
  throw new Error('Markdown 链接应保留原始地址');
}

if (!markup.includes('target="_blank"')) {
  throw new Error('对话中的 Markdown 链接应在新标签页打开');
}

if (!markup.includes('rel="noopener noreferrer"')) {
  throw new Error('新标签页链接应隔离 window.opener 并隐藏来源页信息');
}
