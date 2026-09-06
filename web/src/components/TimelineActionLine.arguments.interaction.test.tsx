import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

import type { TimelineItem } from '../types/events';
import { TimelineActionLine } from './TimelineActionLine';

const requestedPermissions = {
  filesystem: [
    { path: '/projects/other', access: 'read', recursive: true },
    { path: `/projects/${'nested-directory/'.repeat(20)}output.txt`, access: 'write', recursive: false },
  ],
  network: ['example.com'],
};
const argumentsValue = {
  command: 'printf "first\nsecond"',
  requested_permissions: requestedPermissions,
  options: [{ name: '文件', enabled: false }, null, 0, '含  连续空格'],
  empty_object: {},
  empty_array: [],
  timeout: 30,
  enabled: false,
  count: 0,
  unsafe_text: '<script>alert("test")</script>',
  unsafe_object: { text: '<img src=x onerror=alert(1)>' },
  empty: '',
  unset: undefined,
  nullable: null,
  runId: 'internal-run',
};
const item: Extract<TimelineItem, { kind: 'tool' }> = {
  id: 'tool-arguments', kind: 'tool', toolCallId: 'tool-arguments', name: 'bash',
  displayName: '执行命令', status: 'completed', arguments: argumentsValue,
};
const markup = renderToStaticMarkup(<TimelineActionLine action={{
  id: 'action-arguments', kind: 'command', groupKey: 'command', items: [item],
}} />);

function expectArgument(key: string, text: string) {
  const expected = renderToStaticMarkup(<div><dt>{key}</dt><dd>{text}</dd></div>);
  if (!markup.includes(expected)) {
    throw new Error(`工具参数 ${key} 必须完整显示，保留结构、换行与空格`);
  }
}

// 嵌套对象与数组必须展开，长权限列表不能被摘要截断。
expectArgument('requested_permissions', JSON.stringify(requestedPermissions, null, 2));
expectArgument('options', JSON.stringify(argumentsValue.options, null, 2));
expectArgument('empty_object', '{}');
expectArgument('empty_array', '[]');
expectArgument('command', argumentsValue.command);
expectArgument('timeout', '30');
expectArgument('enabled', 'false');
expectArgument('count', '0');
expectArgument('unsafe_text', argumentsValue.unsafe_text);
expectArgument('unsafe_object', JSON.stringify(argumentsValue.unsafe_object, null, 2));
if (markup.includes('[object Object]') || markup.includes('<script>') || markup.includes('<img src=x')) {
  throw new Error('工具参数不能被隐式转成对象占位文字，也不能作为 HTML 执行');
}
for (const key of ['empty', 'unset', 'nullable', 'runId']) {
  if (markup.includes(`<dt>${key}</dt>`)) {
    throw new Error(`空值或内部参数 ${key} 不应展示`);
  }
}
