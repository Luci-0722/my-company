import { parseMemoryTaskGroups } from './LongMemoryPanel';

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
