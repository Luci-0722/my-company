import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

import { MarkdownContent, parseWorkspaceFileReference } from './MarkdownContent';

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

const referenceMarkup = renderToStaticMarkup(
  <MarkdownContent onOpenWorkspaceFileReference={() => undefined}>
    [issueToken（src/auth/my file.ts:671）](&lt;nocode-file:src/auth/my%20file.ts#L671&gt;)
  </MarkdownContent>,
);

if (!referenceMarkup.includes('class="workspace-file-reference"')
  || !referenceMarkup.includes('第 671 行')
  || !referenceMarkup.includes('team-file-icon code')
  || referenceMarkup.includes('target="_blank"')) {
  throw new Error(`工作区文件引用应渲染为带文件图标的应用内按钮：${referenceMarkup}`);
}

const parsedReference = parseWorkspaceFileReference('nocode-file:src/auth/my%20file.ts#L671');
if (parsedReference?.path !== 'src/auth/my file.ts' || parsedReference.line !== 671) {
  throw new Error(`工作区文件引用解析错误：${JSON.stringify(parsedReference)}`);
}

const relativeReferenceMarkup = renderToStaticMarkup(
  <MarkdownContent onOpenWorkspaceFileReference={() => undefined}>
    [sessionService.ts:643](dev/frontend/src/api/services/sessionService.ts#L643)
  </MarkdownContent>,
);

const relativeReference = parseWorkspaceFileReference('dev/frontend/src/api/services/sessionService.ts#L643');
if (relativeReference?.path !== 'dev/frontend/src/api/services/sessionService.ts'
  || relativeReference.line !== 643
  || !relativeReferenceMarkup.includes('class="workspace-file-reference"')
  || relativeReferenceMarkup.includes('target="_blank"')) {
  throw new Error(`相对路径 #L 引用应复用应用内文件跳转：${relativeReferenceMarkup}`);
}

for (const invalid of [
  'nocode-file:/Users/name/secret.ts#L1',
  'nocode-file:C:/secret.ts#L1',
  'nocode-file:src/../secret.ts#L1',
  'nocode-file:src\\secret.ts#L1',
  'nocode-file:src/file.ts#L0',
  'nocode-file:src/file.ts#L1-L2',
  'nocode-file:src/%E0%A4%A.ts#L1',
  'https://example.com/src/file.ts#L1',
]) {
  if (parseWorkspaceFileReference(invalid) !== null) {
    throw new Error(`非法工作区文件引用不应通过解析：${invalid}`);
  }
}
