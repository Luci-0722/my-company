import { characterImageFlipX, characterImageKey, characterSpriteVisual, officeDirectionFromVector, workstationImageKey, workstationState } from './officeScene';

const loafingDatum = {
  agent: { id: 'agent-a', type: '001', name: '乔一', joinedAt: '', appearance: 'style-01' },
  officeKind: 'team',
  isUser: false,
  status: 'idle',
  work: '',
  thinking: '',
  speech: '',
  activityCount: 0,
  tokenText: '',
  mood: '听音乐',
} as const;

if (workstationState(loafingDatum) !== 'loafing') {
  throw new Error('听音乐待命员工应优先使用摸鱼状态图');
}

if (workstationImageKey(loafingDatum, 0) !== 'workstation-style-01-loafing') {
  throw new Error('已入库的摸鱼状态图应按 appearance + state 精确选择');
}

const fallbackLoafingDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-b', appearance: 'style-04' },
};

if (workstationImageKey(fallbackLoafingDatum, 0) !== 'workstation-style-04-idle') {
  throw new Error('缺少真实摸鱼状态图时只能回落到该角色自己的 idle 图');
}

if (characterImageKey(loafingDatum, 0, 'scolded') !== 'character-style-01-scolded') {
  throw new Error('被教育动作应优先使用该角色自己的独立动作图');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'scolded') !== 'character-style-04-standing') {
  throw new Error('缺少被教育动作图时只能回落到该角色自己的 standing 图');
}

if (characterImageKey(loafingDatum, 0, 'walking-step') !== 'character-style-01-walking-step') {
  throw new Error('移动扩展帧应优先使用该角色自己的 walking-step 图');
}

const expectedDirections = [
  [0, -1, 'n'],
  [1, -1, 'ne'],
  [1, 0, 'e'],
  [1, 1, 'se'],
  [0, 1, 's'],
  [-1, 1, 'sw'],
  [-1, 0, 'w'],
  [-1, -1, 'nw'],
] as const;

for (const [dx, dy, direction] of expectedDirections) {
  if (officeDirectionFromVector(dx, dy) !== direction) {
    throw new Error(`移动向量 ${dx},${dy} 应映射到 ${direction}`);
  }
}

if (officeDirectionFromVector(0, 0, 'nw') !== 'nw') {
  throw new Error('零向量应保留上一次朝向');
}

if (characterImageKey(loafingDatum, 0, 'walking-ne') !== 'character-style-01-walking-ne') {
  throw new Error('八向移动应优先使用该角色自己的方向 PNG');
}

if (characterImageKey(loafingDatum, 0, 'walking-step-sw') !== 'character-style-01-walking-sw') {
  throw new Error('八向补帧缺少独立 step 时应继续使用该角色自己的方向 PNG');
}

const style02DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-c', appearance: 'style-02' },
};

if (characterImageKey(style02DirectionalDatum, 0, 'walking-ne') !== 'character-style-02-walking-ne') {
  throw new Error('新增员工八向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style02DirectionalDatum, 0, 'walking-step-se') !== 'character-style-02-walking-se') {
  throw new Error('新增员工补帧缺少独立 step 时应继续使用该角色自己的方向 PNG');
}

if (characterImageKey(style02DirectionalDatum, 0, 'walking-sw') !== 'character-style-02-walking-sw') {
  throw new Error('新增员工西南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style02DirectionalDatum, 0, 'walking-w') !== 'character-style-02-walking-w') {
  throw new Error('新增员工西向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style02DirectionalDatum, 0, 'walking-step-nw') !== 'character-style-02-walking-nw') {
  throw new Error('新增员工西北向补帧应继续使用该角色自己的方向 PNG');
}

const style03DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-d', appearance: 'style-03' },
};

if (characterImageKey(style03DirectionalDatum, 0, 'walking-s') !== 'character-style-03-walking-s') {
  throw new Error('新增员工南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style03DirectionalDatum, 0, 'walking-ne') !== 'character-style-03-walking-ne') {
  throw new Error('新增员工东北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style03DirectionalDatum, 0, 'walking-step-nw') !== 'character-style-03-walking-nw') {
  throw new Error('新增员工西北向补帧应继续使用该角色自己的方向 PNG');
}

if (characterImageKey(style03DirectionalDatum, 0, 'walking-e') !== 'character-style-03-walking-e') {
  throw new Error('新增员工东向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style03DirectionalDatum, 0, 'walking-w') !== 'character-style-03-walking-w') {
  throw new Error('新增员工西向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style03DirectionalDatum, 0, 'walking-se') !== 'character-style-03-walking-se') {
  throw new Error('新增员工东南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style03DirectionalDatum, 0, 'walking-step-sw') !== 'character-style-03-walking-sw') {
  throw new Error('新增员工西南向补帧应继续使用该角色自己的方向 PNG');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'walking-s') !== 'character-style-04-walking-s') {
  throw new Error('新增员工南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'walking-n') !== 'character-style-04-walking-n') {
  throw new Error('新增员工北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'walking-ne') !== 'character-style-04-walking-ne') {
  throw new Error('新增员工东北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'walking-e') !== 'character-style-04-walking-e') {
  throw new Error('新增员工东向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'walking-se') !== 'character-style-04-walking-se') {
  throw new Error('新增员工东南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'walking-w') !== 'character-style-04-walking-w') {
  throw new Error('新增员工西向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'walking-step-nw') !== 'character-style-04-walking-nw') {
  throw new Error('新增员工西北向补帧应继续使用该角色自己的方向 PNG');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'walking-step-sw') !== 'character-style-04-walking-sw') {
  throw new Error('新增员工西南向补帧应继续使用该角色自己的方向 PNG');
}

const style05DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-e', appearance: 'style-05' },
};

if (characterImageKey(style05DirectionalDatum, 0, 'walking-n') !== 'character-style-05-walking-n') {
  throw new Error('新增员工北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style05DirectionalDatum, 0, 'walking-ne') !== 'character-style-05-walking-ne') {
  throw new Error('新增员工东北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style05DirectionalDatum, 0, 'walking-e') !== 'character-style-05-walking-e') {
  throw new Error('新增员工东向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style05DirectionalDatum, 0, 'walking-se') !== 'character-style-05-walking-se') {
  throw new Error('新增员工东南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style05DirectionalDatum, 0, 'walking-w') !== 'character-style-05-walking-w') {
  throw new Error('新增员工西向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style05DirectionalDatum, 0, 'walking-step-sw') !== 'character-style-05-walking-sw') {
  throw new Error('新增员工西南向补帧应继续使用该角色自己的方向 PNG');
}

if (characterImageKey(style05DirectionalDatum, 0, 'walking-step-nw') !== 'character-style-05-walking-nw') {
  throw new Error('新增员工西北向补帧应继续使用该角色自己的方向 PNG');
}

const style06DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-f', appearance: 'style-06' },
};

if (characterImageKey(style06DirectionalDatum, 0, 'walking-s') !== 'character-style-06-walking-s') {
  throw new Error('新增员工南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style06DirectionalDatum, 0, 'walking-n') !== 'character-style-06-walking-n') {
  throw new Error('新增员工北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style06DirectionalDatum, 0, 'walking-se') !== 'character-style-06-walking-se') {
  throw new Error('新增员工东南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style06DirectionalDatum, 0, 'walking-step-nw') !== 'character-style-06-walking-nw') {
  throw new Error('新增员工西北向补帧应继续使用该角色自己的方向 PNG');
}

const style07DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-g', appearance: 'style-07' },
};

if (characterImageKey(style07DirectionalDatum, 0, 'walking-s') !== 'character-style-07-walking-s') {
  throw new Error('新增员工南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style07DirectionalDatum, 0, 'walking-n') !== 'character-style-07-walking-n') {
  throw new Error('新增员工北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style07DirectionalDatum, 0, 'walking-e') !== 'character-style-07-walking-e') {
  throw new Error('新增员工东向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style07DirectionalDatum, 0, 'walking-step-sw') !== 'character-style-07-walking-sw') {
  throw new Error('新增员工西南向补帧应继续使用该角色自己的方向 PNG');
}

const style08DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-h', appearance: 'style-08' },
};

if (characterImageKey(style08DirectionalDatum, 0, 'walking-s') !== 'character-style-08-walking-s') {
  throw new Error('新增员工南向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style08DirectionalDatum, 0, 'walking-n') !== 'character-style-08-walking-n') {
  throw new Error('新增员工北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style08DirectionalDatum, 0, 'walking-ne') !== 'character-style-08-walking-ne') {
  throw new Error('新增员工东北向移动图应按该角色自己的方向 PNG 选择');
}

if (characterImageKey(style08DirectionalDatum, 0, 'walking-step-w') !== 'character-style-08-walking-w') {
  throw new Error('新增员工西向补帧应继续使用该角色自己的方向 PNG');
}

const directionalDatums = [
  loafingDatum,
  style02DirectionalDatum,
  style03DirectionalDatum,
  fallbackLoafingDatum,
  style05DirectionalDatum,
  style06DirectionalDatum,
  style07DirectionalDatum,
  style08DirectionalDatum,
] as const;

for (const [index, datum] of directionalDatums.entries()) {
  for (const direction of expectedDirections.map(([, , item]) => item)) {
    if (characterImageFlipX(datum, index, `walking-step-${direction}`)) {
      throw new Error(`八向补帧复用 ${datum.agent.appearance} 的 ${direction} 方向 PNG 时不应再水平翻转`);
    }
  }
}

for (const [index, datum] of directionalDatums.entries()) {
  const southVisual = characterSpriteVisual(datum, index, 'walking-s');
  for (const direction of expectedDirections.map(([, , item]) => item)) {
    const visual = characterSpriteVisual(datum, index, `walking-${direction}`);
    if (visual.scale !== southVisual.scale) {
      throw new Error(`${datum.agent.appearance} 八向移动应使用同一个人物缩放，避免方向切换时大小跳动`);
    }
  }
}

const style05SouthVisual = characterSpriteVisual(style05DirectionalDatum, 4, 'walking-s');
const style05NorthWestVisual = characterSpriteVisual(style05DirectionalDatum, 4, 'walking-nw');
if (style05SouthVisual.scale !== style05NorthWestVisual.scale) {
  throw new Error('style-05 八向移动应使用同一个人物缩放，避免左上行走比正脸小一圈');
}
