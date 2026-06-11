import {
  CHARACTER_NAME_LABEL_GAP,
  characterAnimationFrameKeys,
  characterImageFlipX,
  characterImageKey,
  characterNameLabelY,
  characterSpriteVisual,
  officeDirectionFromVector,
  workstationAnimationFrameKeys,
  workstationImageKey,
  workstationState,
} from './officeScene';

const loafingDatum = {
  agent: { id: 'agent-a', type: '001', name: '乔一', joinedAt: '', appearance: 'style-01' },
  officeKind: 'team',
  isUser: false,
  status: 'idle',
  work: '',
  thinking: '',
  thinkingKey: '',
  speech: '',
  speechKey: '',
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

const style01WalkingFrames = characterAnimationFrameKeys(loafingDatum, 0, 'walking-s');
if (style01WalkingFrames.length < 2 || !style01WalkingFrames.includes('character-style-01-walking-step')) {
  throw new Error('行走动画必须能返回该角色自己的多帧序列');
}

const style04ScoldedFrames = characterAnimationFrameKeys(fallbackLoafingDatum, 0, 'scolded');
if (style04ScoldedFrames.length !== 1 || style04ScoldedFrames[0] !== 'character-style-04-standing') {
  throw new Error('缺少被教育多帧图时只能回落到该角色自己的 standing 图');
}

const style01SleepingFrames = workstationAnimationFrameKeys({
  ...loafingDatum,
  mood: '打瞌睡',
}, 0);
if (style01SleepingFrames.length < 2 || style01SleepingFrames.some((key) => !key.startsWith('workstation-style-01-'))) {
  throw new Error('打瞌睡工位动画必须使用该角色自己的多帧状态图');
}

const assistantDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'assistant-1', type: 'executive_assistant', role: 'executive_assistant', appearance: 'style-04' },
};

if (characterImageKey(assistantDatum, 0, 'standing') !== 'character-assistant-01-standing') {
  throw new Error('董事长助理必须强制使用 assistant-01 standing 形象');
}

if (characterImageKey(assistantDatum, 0, 'walking-e') !== 'character-assistant-01-walking-e') {
  throw new Error('董事长助理移动时必须使用 assistant-01 专用方向图');
}

const assistantVariantDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'assistant-4', type: 'executive_assistant', role: 'executive_assistant', appearance: 'assistant-04' },
};

if (characterImageKey(assistantVariantDatum, 0, 'standing') !== 'character-assistant-04-standing') {
  throw new Error('董事长助理合法新形象应使用自己的 standing 图');
}

if (characterImageKey(assistantVariantDatum, 0, 'walking-e') !== 'character-assistant-04-walking-w' || !characterImageFlipX(assistantVariantDatum, 0, 'walking-e')) {
  throw new Error('董事长助理新形象向右移动应镜像自己的左向移动图');
}

if (characterImageKey(assistantVariantDatum, 0, 'walking-step') !== 'character-assistant-04-walking-step') {
  throw new Error('董事长助理新形象应使用自己的 walking-step 图');
}

if (characterImageKey(assistantVariantDatum, 0, 'scolded') !== 'character-assistant-04-scolded') {
  throw new Error('董事长助理新形象应使用自己的 scolded 图');
}

const chairmanDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'chairman-1', type: 'chairman', role: 'chairman', appearance: 'style-01' },
};

if (characterImageKey(chairmanDatum, 0, 'standing') !== 'character-chairman-01-standing') {
  throw new Error('董事长必须使用独立董事长形象，不能复用普通员工形象');
}

if (characterImageKey(chairmanDatum, 0, 'walking-e') !== 'character-chairman-01-walking-w' || !characterImageFlipX(chairmanDatum, 0, 'walking-e')) {
  throw new Error('董事长向右移动必须镜像自己的左向移动图');
}

if (characterImageKey(chairmanDatum, 0, 'walking-n') !== 'character-chairman-01-walking-n') {
  throw new Error('董事长必须使用独立董事长纵向移动图');
}

if (characterImageKey(chairmanDatum, 0, 'scolded') !== 'character-chairman-01-scolded') {
  throw new Error('董事长必须使用独立董事长受批评动作图');
}

const assistantStandingVisual = characterSpriteVisual(assistantDatum, 0, 'standing');
const normalStandingVisual = characterSpriteVisual(loafingDatum, 0, 'standing');
if ((assistantStandingVisual.bottom - assistantStandingVisual.top) <= (normalStandingVisual.bottom - normalStandingVisual.top)) {
  throw new Error('董事长助理默认形象应比普通员工略大，保证办公室里显示清晰');
}

if (characterNameLabelY(assistantDatum, 0) !== Math.floor(assistantStandingVisual.top - CHARACTER_NAME_LABEL_GAP)) {
  throw new Error('董事长助理姓名标签应跟随人物顶部上移，避免被头顶遮挡');
}

const expectedDirections = [
  [0, -1, 'n'],
  [1, 0, 'e'],
  [0, 1, 's'],
  [-1, 0, 'w'],
  [1, -1, 'e'],
  [1, 1, 'e'],
  [-1, 1, 'w'],
  [-1, -1, 'w'],
  [0.2, -1, 'n'],
  [-0.2, 1, 's'],
] as const;

for (const [dx, dy, direction] of expectedDirections) {
  if (officeDirectionFromVector(dx, dy) !== direction) {
    throw new Error(`移动向量 ${dx},${dy} 应映射到 ${direction}`);
  }
}

if (officeDirectionFromVector(0, 0, 'w') !== 'w') {
  throw new Error('零向量应保留上一次朝向');
}

const style02DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-c', appearance: 'style-02' },
};

if (characterImageKey(style02DirectionalDatum, 1, 'walking-step') !== 'character-style-02-walking-step') {
  throw new Error('style-02 应使用自己的 walking-step 补帧图');
}

const style03DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-d', appearance: 'style-03' },
};

const style05DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-e', appearance: 'style-05' },
};

const style06DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-f', appearance: 'style-06' },
};

const style07DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-g', appearance: 'style-07' },
};

const style08DirectionalDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-h', appearance: 'style-08' },
};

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

const cardinalDirections = ['n', 'e', 's', 'w'] as const;

const newRoleAppearances = [
  ['assistant-02', 'executive_assistant'],
  ['assistant-03', 'executive_assistant'],
  ['assistant-04', 'executive_assistant'],
  ['chairman-01', 'chairman'],
  ['chairman-02', 'chairman'],
  ['chairman-03', 'chairman'],
] as const;

for (const [appearance, role] of newRoleAppearances) {
  const datum = {
    ...loafingDatum,
    agent: { ...loafingDatum.agent, id: `${appearance}-datum`, type: role, role, appearance },
  };
  for (const direction of cardinalDirections) {
    const expectedKey = direction === 'e' ? `character-${appearance}-walking-w` : `character-${appearance}-walking-${direction}`;
    if (characterImageKey(datum, 0, `walking-${direction}`) !== expectedKey) {
      throw new Error(`${appearance} 必须使用自己的 ${direction} 方向移动图或镜像图`);
    }
    if (direction === 'e' && !characterImageFlipX(datum, 0, `walking-${direction}`)) {
      throw new Error(`${appearance} 向右移动必须水平镜像`);
    }
    if (direction !== 'e' && characterImageFlipX(datum, 0, `walking-${direction}`)) {
      throw new Error(`${appearance} 非右向移动不应水平镜像`);
    }
    if (characterImageKey(datum, 0, `walking-step-${direction}`) !== expectedKey) {
      throw new Error(`${appearance} 四方向补帧必须复用自己的 ${direction} 方向移动图或镜像图`);
    }
  }
  if (characterImageKey(datum, 0, 'walking-step') !== `character-${appearance}-walking-step`) {
    throw new Error(`${appearance} 必须使用自己的 walking-step 图`);
  }
  if (characterImageKey(datum, 0, 'scolded') !== `character-${appearance}-scolded`) {
    throw new Error(`${appearance} 必须使用自己的 scolded 图`);
  }
  const standingVisual = characterSpriteVisual(datum, 0, 'standing');
  const walkingVisual = characterSpriteVisual(datum, 0, 'walking-s');
  if (Math.abs((standingVisual.bottom - standingVisual.top) - (walkingVisual.bottom - walkingVisual.top)) > 0.001) {
    throw new Error(`${appearance} 正面和移动姿态的显示高度应一致`);
  }
}

for (const [index, datum] of directionalDatums.entries()) {
  for (const direction of cardinalDirections) {
    if (characterImageKey(datum, index, `walking-${direction}`) !== `character-${datum.agent.appearance}-walking-${direction}`) {
      throw new Error(`${datum.agent.appearance} 四方向移动应按该角色自己的 ${direction} 方向 PNG 选择`);
    }
    if (characterImageKey(datum, index, `walking-step-${direction}`) !== `character-${datum.agent.appearance}-walking-${direction}`) {
      throw new Error(`${datum.agent.appearance} 四方向补帧应继续使用该角色自己的 ${direction} 方向 PNG`);
    }
    if (characterImageFlipX(datum, index, `walking-step-${direction}`)) {
      throw new Error(`四方向补帧复用 ${datum.agent.appearance} 的 ${direction} 方向 PNG 时不应再水平翻转`);
    }
  }
}

for (const [index, datum] of directionalDatums.entries()) {
  const southVisual = characterSpriteVisual(datum, index, 'walking-s');
  const southHeight = southVisual.bottom - southVisual.top;
  for (const direction of cardinalDirections) {
    const visual = characterSpriteVisual(datum, index, `walking-${direction}`);
    const height = visual.bottom - visual.top;
    if (Math.abs(height - southHeight) > 0.001) {
      throw new Error(`${datum.agent.appearance} 四方向移动的显示高度应统一，避免方向切换时高矮跳动`);
    }
  }
}

const style05SouthVisual = characterSpriteVisual(style05DirectionalDatum, 4, 'walking-s');
const style05WestVisual = characterSpriteVisual(style05DirectionalDatum, 4, 'walking-w');
if (Math.abs((style05SouthVisual.bottom - style05SouthVisual.top) - (style05WestVisual.bottom - style05WestVisual.top)) > 0.001) {
  throw new Error('style-05 四方向移动的显示高度应统一，避免侧向行走比正脸小一圈');
}
