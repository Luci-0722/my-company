// @ts-nocheck
import { readFileSync } from 'node:fs';

import { parseMemoryTaskGroups } from './LongMemoryPanel';

const panelSource = readFileSync(new URL('./LongMemoryPanel.tsx', import.meta.url), 'utf8');
if (!panelSource.includes('开始整理')
  || !panelSource.includes('startLongMemoryExtraction()')
  || !panelSource.includes('overview?.extractionRunning')
  || !panelSource.includes('memoryFailureText(overview.lastError)')
  || !panelSource.includes('loadLongMemoryAgentSession()')
  || !panelSource.includes("handleModelChange('extract'")
  || !panelSource.includes("handleModelChange('consolidation'")
  || !panelSource.includes('整理 Agent 会话')) {
  throw new Error('长期记忆页面必须支持主动整理、运行状态和失败原因展示');
}

const groups = parseMemoryTaskGroups(`# Task Group: Long memory architecture

scope: project
applies_to: /workspace/nocode

## Reusable knowledge

- 使用持久 staging。

# Task Group: Chairman preferences

scope: boss_preference
applies_to: global

## User preferences

- 先看证据。`);

if (groups.length !== 2) {
  throw new Error('长期记忆页面必须按 Task Group 拆分 MEMORY.md');
}

if (groups[0]?.title !== 'Long memory architecture' || groups[0]?.appliesTo !== '/workspace/nocode') {
  throw new Error('项目记忆必须保留标题和 applies_to 分类');
}

if (groups[1]?.scope !== 'boss_preference' || !groups[1]?.content.includes('先看证据')) {
  throw new Error('董事长偏好必须显示为跨项目 Task Group');
}
