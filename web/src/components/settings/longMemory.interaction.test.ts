// @ts-nocheck
import { readFileSync } from 'node:fs';

import { groupMemorySkills, memorySkillBody, parseMemoryTaskGroups } from './LongMemoryPanel';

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

for (const tab of ['运行概览', '记忆内容', '整理 Agent', '模型设置']) {
  if (!panelSource.includes(tab)) {
    throw new Error(`长期记忆页面缺少一级页签：${tab}`);
  }
}

if (!panelSource.includes("section === 'overview'")
  || !panelSource.includes("section === 'content'")
  || !panelSource.includes("section === 'agent'")
  || !panelSource.includes("section === 'models'")) {
  throw new Error('长期记忆的状态、内容、整理 Agent 和模型设置必须分栏展示');
}

if (!panelSource.includes('<details>')
  || !panelSource.includes('查看工具返回内容')
  || panelSource.includes('<details open')) {
  throw new Error('整理 Agent 的工具调用结果必须默认折叠并支持手动展开');
}

for (const tab of ['完整 MEMORY', '记忆 Skills']) {
  if (!panelSource.includes(tab)) {
    throw new Error(`长期记忆内容缺少视图：${tab}`);
  }
}

const memorySkills = groupMemorySkills([
  { path: 'MEMORY.md', bytes: 100 },
  { path: 'skills/release/SKILL.md', bytes: 80 },
  { path: 'skills/release/references/checklist.md', bytes: 40 },
  { path: 'skills/incomplete/README.md', bytes: 20 },
]);
if (memorySkills.length !== 1
  || memorySkills[0]?.name !== 'release'
  || memorySkills[0]?.manifestPath !== 'skills/release/SKILL.md'
  || memorySkills[0]?.files.length !== 2) {
  throw new Error('记忆 Skills 必须按包含 SKILL.md 的目录归组，并忽略不完整目录');
}

if (memorySkillBody('---\nname: release\n---\n# 发布流程') !== '# 发布流程') {
  throw new Error('记忆 Skill 的说明视图必须隐藏 YAML frontmatter');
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
