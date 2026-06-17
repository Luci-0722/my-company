import {
  CHARACTER_NAME_LABEL_GAP,
  characterAnimationFrameKeys,
  characterImageFlipX,
  characterImageKey,
  characterNameLabelY,
  characterSpriteVisual,
  officeDirectionFromVector,
  workstationAnimationFrameKeys,
  workstationDeskFrontImageKey,
  workstationImageKey,
  workstationState,
} from './officeScene';
import {
  characterActionFromPose,
  characterAnimationTextureKeys,
  frameKeyAtTime,
} from './officeSpriteAnimations';
import { mergeCharacterAnimationManifest } from './characterAnimationManifest';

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

if (workstationImageKey(loafingDatum, 0) !== 'workstation-person-style-01-loafing') {
  throw new Error('已入库的摸鱼状态图应按 appearance + state 精确选择');
}

const style01LoafingFrames = workstationAnimationFrameKeys(loafingDatum, 0);
if (style01LoafingFrames.join(',') !== 'workstation-person-style-01-loafing-01,workstation-person-style-01-loafing-02,workstation-person-style-01-loafing-03,workstation-person-style-01-loafing-04') {
  throw new Error(`style-01 听音乐应播放自己的坐姿摸鱼多帧: ${style01LoafingFrames.join(',')}`);
}

if (workstationDeskFrontImageKey(loafingDatum, 0) !== 'workstation-desk-front-style-01') {
  throw new Error(`普通员工坐姿应使用固定桌子前景层: ${workstationDeskFrontImageKey(loafingDatum, 0)}`);
}

if (workstationDeskFrontImageKey({
  ...loafingDatum,
  agent: { ...loafingDatum.agent, appearance: 'style-missing' },
}, 0) !== '') {
  throw new Error('未知形象不应回落使用其他角色的桌子前景层');
}

const fallbackLoafingDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'agent-b', appearance: 'style-04' },
};

const style04LoafingFrames = workstationAnimationFrameKeys(fallbackLoafingDatum, 0);
if (style04LoafingFrames.join(',') !== 'workstation-person-style-04-loafing-01,workstation-person-style-04-loafing-02,workstation-person-style-04-loafing-03,workstation-person-style-04-loafing-04') {
  throw new Error(`style-04 听音乐应播放自己的坐姿摸鱼多帧: ${style04LoafingFrames.join(',')}`);
}

const runningDatum = {
  ...loafingDatum,
  status: 'running',
  mood: '',
} as const;

if (workstationState(runningDatum) !== 'working') {
  throw new Error('运行中的员工应切换到 working 工位状态');
}

const style01WorkingFrames = workstationAnimationFrameKeys(runningDatum, 0);
if (style01WorkingFrames.join(',') !== 'workstation-person-style-01-working-01,workstation-person-style-01-working-02,workstation-person-style-01-working-03,workstation-person-style-01-working-04') {
  throw new Error(`style-01 工作中应播放自己的坐姿工作多帧: ${style01WorkingFrames.join(',')}`);
}

const coffeeDatum = {
  ...loafingDatum,
  mood: '喝咖啡',
};

if (workstationState(coffeeDatum) !== 'coffee') {
  throw new Error('喝咖啡待命员工应切换到 coffee 工位状态');
}

const style01CoffeeFrames = workstationAnimationFrameKeys(coffeeDatum, 0);
if (style01CoffeeFrames.join(',') !== 'workstation-person-style-01-coffee-01,workstation-person-style-01-coffee-02,workstation-person-style-01-coffee-03,workstation-person-style-01-coffee-04') {
  throw new Error(`style-01 喝咖啡应播放自己的坐姿多帧: ${style01CoffeeFrames.join(',')}`);
}

const style02CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeDatum,
  agent: { ...coffeeDatum.agent, appearance: 'style-02' },
}, 0);
if (style02CoffeeFrames.join(',') !== 'workstation-person-style-02-coffee-01,workstation-person-style-02-coffee-02,workstation-person-style-02-coffee-03,workstation-person-style-02-coffee-04') {
  throw new Error(`style-02 喝咖啡应播放自己的坐姿多帧: ${style02CoffeeFrames.join(',')}`);
}

const style03CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeDatum,
  agent: { ...coffeeDatum.agent, appearance: 'style-03' },
}, 0);
if (style03CoffeeFrames.join(',') !== 'workstation-person-style-03-coffee-01,workstation-person-style-03-coffee-02,workstation-person-style-03-coffee-03,workstation-person-style-03-coffee-04') {
  throw new Error(`style-03 喝咖啡应播放自己的坐姿多帧: ${style03CoffeeFrames.join(',')}`);
}

const style04CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeDatum,
  agent: { ...coffeeDatum.agent, appearance: 'style-04' },
}, 0);
if (style04CoffeeFrames.join(',') !== 'workstation-person-style-04-coffee-01,workstation-person-style-04-coffee-02,workstation-person-style-04-coffee-03,workstation-person-style-04-coffee-04') {
  throw new Error(`style-04 喝咖啡应播放自己的坐姿多帧: ${style04CoffeeFrames.join(',')}`);
}

const style05CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeDatum,
  agent: { ...coffeeDatum.agent, appearance: 'style-05' },
}, 0);
if (style05CoffeeFrames.join(',') !== 'workstation-person-style-05-coffee-01,workstation-person-style-05-coffee-02,workstation-person-style-05-coffee-03,workstation-person-style-05-coffee-04') {
  throw new Error(`style-05 喝咖啡应播放自己的坐姿多帧: ${style05CoffeeFrames.join(',')}`);
}

const style06CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeDatum,
  agent: { ...coffeeDatum.agent, appearance: 'style-06' },
}, 0);
if (style06CoffeeFrames.join(',') !== 'workstation-person-style-06-coffee-01,workstation-person-style-06-coffee-02,workstation-person-style-06-coffee-03,workstation-person-style-06-coffee-04') {
  throw new Error(`style-06 喝咖啡应播放自己的坐姿多帧: ${style06CoffeeFrames.join(',')}`);
}

const style07CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeDatum,
  agent: { ...coffeeDatum.agent, appearance: 'style-07' },
}, 0);
if (style07CoffeeFrames.join(',') !== 'workstation-person-style-07-coffee-01,workstation-person-style-07-coffee-02,workstation-person-style-07-coffee-03,workstation-person-style-07-coffee-04') {
  throw new Error(`style-07 喝咖啡应播放自己的坐姿多帧: ${style07CoffeeFrames.join(',')}`);
}

const style08CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeDatum,
  agent: { ...coffeeDatum.agent, appearance: 'style-08' },
}, 0);
if (style08CoffeeFrames.join(',') !== 'workstation-person-style-08-coffee-01,workstation-person-style-08-coffee-02,workstation-person-style-08-coffee-03,workstation-person-style-08-coffee-04') {
  throw new Error(`style-08 喝咖啡应播放自己的坐姿多帧: ${style08CoffeeFrames.join(',')}`);
}

const dazeDatum = {
  ...loafingDatum,
  mood: '思考中',
};

if (workstationState(dazeDatum) !== 'daze') {
  throw new Error('思考中待命员工应切换到 daze 工位状态');
}

const style01DazeFrames = workstationAnimationFrameKeys(dazeDatum, 0);
if (style01DazeFrames.join(',') !== 'workstation-person-style-01-daze-01,workstation-person-style-01-daze-02,workstation-person-style-01-daze-03,workstation-person-style-01-daze-04') {
  throw new Error(`style-01 思考中应播放自己的坐姿发呆多帧: ${style01DazeFrames.join(',')}`);
}

const fallbackDazeFrames = workstationAnimationFrameKeys({
  ...dazeDatum,
  agent: { ...dazeDatum.agent, appearance: 'style-missing' },
}, 0);
if (fallbackDazeFrames.join(',') !== 'workstation-empty') {
  throw new Error(`未知形象缺少发呆和 idle 工位图时应回落 empty: ${fallbackDazeFrames.join(',')}`);
}

const style02DazeFrames = workstationAnimationFrameKeys({
  ...dazeDatum,
  agent: { ...dazeDatum.agent, appearance: 'style-02' },
}, 0);
if (style02DazeFrames.join(',') !== 'workstation-person-style-02-daze-01,workstation-person-style-02-daze-02,workstation-person-style-02-daze-03,workstation-person-style-02-daze-04') {
  throw new Error(`style-02 思考中应播放自己的坐姿发呆多帧: ${style02DazeFrames.join(',')}`);
}

const style03DazeFrames = workstationAnimationFrameKeys({
  ...dazeDatum,
  agent: { ...dazeDatum.agent, appearance: 'style-03' },
}, 0);
if (style03DazeFrames.join(',') !== 'workstation-person-style-03-daze-01,workstation-person-style-03-daze-02,workstation-person-style-03-daze-03,workstation-person-style-03-daze-04') {
  throw new Error(`style-03 思考中应播放自己的坐姿发呆多帧: ${style03DazeFrames.join(',')}`);
}

const style04DazeFrames = workstationAnimationFrameKeys({
  ...dazeDatum,
  agent: { ...dazeDatum.agent, appearance: 'style-04' },
}, 0);
if (style04DazeFrames.join(',') !== 'workstation-person-style-04-daze-01,workstation-person-style-04-daze-02,workstation-person-style-04-daze-03,workstation-person-style-04-daze-04') {
  throw new Error(`style-04 思考中应播放自己的坐姿发呆多帧: ${style04DazeFrames.join(',')}`);
}

const style05DazeFrames = workstationAnimationFrameKeys({
  ...dazeDatum,
  agent: { ...dazeDatum.agent, appearance: 'style-05' },
}, 0);
if (style05DazeFrames.join(',') !== 'workstation-person-style-05-daze-01,workstation-person-style-05-daze-02,workstation-person-style-05-daze-03,workstation-person-style-05-daze-04') {
  throw new Error(`style-05 思考中应播放自己的坐姿发呆多帧: ${style05DazeFrames.join(',')}`);
}

const style06DazeFrames = workstationAnimationFrameKeys({
  ...dazeDatum,
  agent: { ...dazeDatum.agent, appearance: 'style-06' },
}, 0);
if (style06DazeFrames.join(',') !== 'workstation-person-style-06-daze-01,workstation-person-style-06-daze-02,workstation-person-style-06-daze-03,workstation-person-style-06-daze-04') {
  throw new Error(`style-06 思考中应播放自己的坐姿发呆多帧: ${style06DazeFrames.join(',')}`);
}

const style07DazeFrames = workstationAnimationFrameKeys({
  ...dazeDatum,
  agent: { ...dazeDatum.agent, appearance: 'style-07' },
}, 0);
if (style07DazeFrames.join(',') !== 'workstation-person-style-07-daze-01,workstation-person-style-07-daze-02,workstation-person-style-07-daze-03,workstation-person-style-07-daze-04') {
  throw new Error(`style-07 思考中应播放自己的坐姿发呆多帧: ${style07DazeFrames.join(',')}`);
}

const style08DazeFrames = workstationAnimationFrameKeys({
  ...dazeDatum,
  agent: { ...dazeDatum.agent, appearance: 'style-08' },
}, 0);
if (style08DazeFrames.join(',') !== 'workstation-person-style-08-daze-01,workstation-person-style-08-daze-02,workstation-person-style-08-daze-03,workstation-person-style-08-daze-04') {
  throw new Error(`style-08 思考中应播放自己的坐姿发呆多帧: ${style08DazeFrames.join(',')}`);
}

const tidyingDatum = {
  ...loafingDatum,
  mood: '整理桌面',
};

if (workstationState(tidyingDatum) !== 'tidying') {
  throw new Error('整理桌面待命员工应切换到 tidying 工位状态');
}

const style01TidyingFrames = workstationAnimationFrameKeys(tidyingDatum, 0);
if (style01TidyingFrames.join(',') !== 'workstation-person-style-01-tidying-01,workstation-person-style-01-tidying-02,workstation-person-style-01-tidying-03,workstation-person-style-01-tidying-04') {
  throw new Error(`style-01 整理桌面应播放自己的独立人物层四帧: ${style01TidyingFrames.join(',')}`);
}

const style08TidyingFrames = workstationAnimationFrameKeys({
  ...tidyingDatum,
  agent: { ...tidyingDatum.agent, appearance: 'style-08' },
}, 0);
if (style08TidyingFrames.join(',') !== 'workstation-person-style-08-tidying-01,workstation-person-style-08-tidying-02,workstation-person-style-08-tidying-03,workstation-person-style-08-tidying-04') {
  throw new Error(`style-08 整理桌面应播放自己的独立人物层四帧: ${style08TidyingFrames.join(',')}`);
}

if (characterImageKey(loafingDatum, 0, 'walking-s') !== 'character-style-01-standing') {
  throw new Error('场景动作不应再直接引用旧 walking 单图，静态图只作为 standing 兜底');
}

if (characterActionFromPose('walking-s') !== 'walk-s') {
  throw new Error('walking-s 姿态必须映射到 walk-s 动画动作');
}

if (characterActionFromPose('scolded') !== 'scolded') {
  throw new Error('被教育姿态必须映射到 scolded 动画动作');
}

if (frameKeyAtTime(['a', 'b', 'c'], 0, 0, 100) !== 'a') {
  throw new Error('动画第 0ms 应选择第 1 帧');
}

if (frameKeyAtTime(['a', 'b', 'c'], 101, 0, 100) !== 'b') {
  throw new Error('动画超过单帧时长后应切到下一帧');
}

const mergedAnimationManifest = mergeCharacterAnimationManifest({
  'style-01': {
    'walk-s': { fps: 10, keys: ['character-style-01-walk-s-01', 'character-style-01-walk-s-02'] },
  },
});

const manifestWalkFrames = characterAnimationTextureKeys('style-01', 'walk-s', mergedAnimationManifest);
if (manifestWalkFrames[0] !== 'character-style-01-walk-s-01') {
  throw new Error('sheet manifest 动画帧必须优先于旧单帧回退');
}

const style01WalkingFrames = characterAnimationFrameKeys(loafingDatum, 0, 'walking-s');
if (style01WalkingFrames.length !== 6 || style01WalkingFrames[0] !== 'character-style-01-walk-s-01') {
  throw new Error('行走动画必须返回该角色自己的 Q 版多帧序列');
}

const style01EastFrames = characterAnimationFrameKeys(loafingDatum, 0, 'walking-e');
if (style01EastFrames.length !== 6 || style01EastFrames[0] !== 'character-style-01-walk-w-01' || !characterImageFlipX(loafingDatum, 0, 'walking-e')) {
  throw new Error('向右移动必须复用该角色自己的 walk-w 序列并水平镜像');
}

const style01ScoldedFrames = characterAnimationFrameKeys(loafingDatum, 0, 'scolded');
if (style01ScoldedFrames.length !== 4 || style01ScoldedFrames[0] !== 'character-style-01-scolded-01') {
  throw new Error('被教育动作必须使用该角色自己的 Q 版多帧序列');
}

const style01SleepingFrames = workstationAnimationFrameKeys({
  ...loafingDatum,
  mood: '打瞌睡',
}, 0);
if (style01SleepingFrames.length < 2 || style01SleepingFrames.some((key) => !key.startsWith('workstation-person-style-01-'))) {
  throw new Error('打瞌睡工位动画必须使用该角色自己的多帧状态图');
}

const style05SleepingFrames = workstationAnimationFrameKeys({
  ...loafingDatum,
  agent: { ...loafingDatum.agent, appearance: 'style-05' },
  mood: '打瞌睡',
}, 0);
if (style05SleepingFrames.length < 2 || style05SleepingFrames.some((key) => !key.startsWith('workstation-person-style-05-'))) {
  throw new Error('style-05 打瞌睡工位动画必须使用该角色自己的多帧状态图');
}

const style06SleepingFrames = workstationAnimationFrameKeys({
  ...loafingDatum,
  agent: { ...loafingDatum.agent, appearance: 'style-06' },
  mood: '打瞌睡',
}, 0);
if (style06SleepingFrames.length < 2 || style06SleepingFrames.some((key) => !key.startsWith('workstation-person-style-06-'))) {
  throw new Error('style-06 打瞌睡工位动画必须使用该角色自己的多帧状态图');
}

const style07SleepingFrames = workstationAnimationFrameKeys({
  ...loafingDatum,
  agent: { ...loafingDatum.agent, appearance: 'style-07' },
  mood: '打瞌睡',
}, 0);
if (style07SleepingFrames.length < 2 || style07SleepingFrames.some((key) => !key.startsWith('workstation-person-style-07-'))) {
  throw new Error('style-07 打瞌睡工位动画必须使用该角色自己的多帧状态图');
}

const style08SleepingFrames = workstationAnimationFrameKeys({
  ...loafingDatum,
  agent: { ...loafingDatum.agent, appearance: 'style-08' },
  mood: '打瞌睡',
}, 0);
if (style08SleepingFrames.length < 2 || style08SleepingFrames.some((key) => !key.startsWith('workstation-person-style-08-'))) {
  throw new Error('style-08 打瞌睡工位动画必须使用该角色自己的多帧状态图');
}

const assistantDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'assistant-1', type: 'executive_assistant', role: 'executive_assistant', appearance: 'style-04' },
};

if (characterImageKey(assistantDatum, 0, 'standing') !== 'character-assistant-01-standing') {
  throw new Error('董事长助理必须强制使用 assistant-01 standing 形象');
}

if (characterAnimationFrameKeys(assistantDatum, 0, 'walking-e')[0] !== 'character-assistant-01-walk-w-01' || !characterImageFlipX(assistantDatum, 0, 'walking-e')) {
  throw new Error('董事长助理移动时必须使用 assistant-01 的 Q 版镜像动画');
}

const assistantStandingVisual = characterSpriteVisual(assistantDatum, 0, 'standing');
const normalStandingVisual = characterSpriteVisual(loafingDatum, 0, 'standing');
if ((assistantStandingVisual.bottom - assistantStandingVisual.top) !== (normalStandingVisual.bottom - normalStandingVisual.top)) {
  throw new Error('Q 版场景人物应使用统一显示高度，避免职位身份额外放大');
}

const chairmanDatum = {
  ...loafingDatum,
  agent: { ...loafingDatum.agent, id: 'chairman-1', type: 'chairman', role: 'chairman', appearance: 'chairman-06' },
};
const chairmanStandingVisual = characterSpriteVisual(chairmanDatum, 0, 'standing');
const chairmanStandingHeight = chairmanStandingVisual.bottom - chairmanStandingVisual.top;
const normalStandingHeight = normalStandingVisual.bottom - normalStandingVisual.top;
if (chairmanStandingHeight <= normalStandingHeight || chairmanStandingHeight > normalStandingHeight * 1.08) {
  throw new Error('董事长在场景里的 Q 版形象应比普通员工更大一些');
}

if (characterNameLabelY(assistantDatum, 0) !== Math.floor(assistantStandingVisual.top - CHARACTER_NAME_LABEL_GAP)) {
  throw new Error('董事长助理姓名标签底边应固定在人物头顶上方');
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

const cardinalDirections = ['n', 'e', 's', 'w'] as const;
const allAppearances = [
  'style-01',
  'style-02',
  'style-03',
  'style-04',
  'style-05',
  'style-06',
  'style-07',
  'style-08',
  'assistant-01',
  'assistant-02',
  'assistant-03',
  'assistant-04',
  'assistant-05',
  'assistant-06',
  'assistant-07',
  'chairman-01',
  'chairman-02',
  'chairman-03',
  'chairman-04',
  'chairman-05',
  'chairman-06',
] as const;

for (const appearance of allAppearances) {
  const role = appearance.startsWith('assistant-')
    ? 'executive_assistant'
    : appearance.startsWith('chairman-')
      ? 'chairman'
      : '001';
  const datum = {
    ...loafingDatum,
    agent: { ...loafingDatum.agent, id: `${appearance}-datum`, type: role, role, appearance },
  };
  const resolvedAppearance = appearance === 'assistant-01' || appearance === 'chairman-01' || !appearance.startsWith('assistant-') && !appearance.startsWith('chairman-')
    ? appearance
    : appearance;
  for (const direction of cardinalDirections) {
    const sourceDirection = direction === 'e' ? 'w' : direction;
    const frames = characterAnimationFrameKeys(datum, 0, `walking-${direction}`);
    if (frames.length !== 6 || frames[0] !== `character-${resolvedAppearance}-walk-${sourceDirection}-01`) {
      throw new Error(`${appearance} 必须使用自己的 ${direction} 方向 Q 版多帧移动动画`);
    }
    if ((direction === 'e') !== characterImageFlipX(datum, 0, `walking-${direction}`)) {
      throw new Error(`${appearance} 只有向右移动应水平镜像`);
    }
  }
  const scoldedFrames = characterAnimationFrameKeys(datum, 0, 'scolded');
  if (scoldedFrames.length !== 4 || scoldedFrames[0] !== `character-${resolvedAppearance}-scolded-01`) {
    throw new Error(`${appearance} 必须使用自己的 Q 版被教育多帧动画`);
  }
}
