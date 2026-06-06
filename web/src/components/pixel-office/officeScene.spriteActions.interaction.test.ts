import { characterImageKey, workstationImageKey, workstationState } from './officeScene';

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
  agent: { ...loafingDatum.agent, id: 'agent-b', appearance: 'style-02' },
};

if (workstationImageKey(fallbackLoafingDatum, 0) !== 'workstation-style-02-idle') {
  throw new Error('缺少真实摸鱼状态图时只能回落到该角色自己的 idle 图');
}

if (characterImageKey(loafingDatum, 0, 'scolded') !== 'character-style-01-scolded') {
  throw new Error('被教育动作应优先使用该角色自己的独立动作图');
}

if (characterImageKey(fallbackLoafingDatum, 0, 'scolded') !== 'character-style-02-standing') {
  throw new Error('缺少被教育动作图时只能回落到该角色自己的 standing 图');
}

if (characterImageKey(loafingDatum, 0, 'walking-step') !== 'character-style-01-walking-step') {
  throw new Error('移动扩展帧应优先使用该角色自己的 walking-step 图');
}
