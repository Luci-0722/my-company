import { ambientBubbleMetrics, bubbleDisplayDuration, bubbleLifecycleTiming, buildAgentData, buildCompanyDirectoryGroups, companyDirectoryContactKey, createOfficeCursorKeys, describeDialogueTarget, educateReactionForPress, estimateBubbleTextLines, findCompanyDirectoryContact, findCompanyDirectoryContactByKey, fitBubbleText, isDialogueActorLocked, latestAgentThinking, latestAgentSpeech, latestAgentSpeechEvent, latestAgentThought, latestUserSpeech, latestUserSpeechEvent, markBubbleTextSpoken, markExistingOfficeBubblesShown, markOfficeBubbleShown, nextActionAtAfterBubble, nextActorBubbleText, officeAgentRunningRunId, officeBubbleCacheKey, officeDialogueEnterKeyAction, officeShouldShowTeamListEntry, officeSubmitConversationId, AUTO_STROLL_MAX_ACTIVE, OFFICE_APPEARANCE_IDS, OFFICE_USER_AGENT_ID, STROLL_MAX_DELAY, shouldBubbleTextSpeak, shouldClearBlockedIdleAction, shouldDelayIdleBubble, shouldShowOfficeBubble, canAgentStroll, actorUsesSeatedWorkstation, agentChatSpriteSrc, characterSpriteVisual, workstationAnimationFrameKeys, workstationPersonScale, workstationState } from './officeScene';
import type { AgentOfficeDatum } from './officeScene';
import type { TimelineItem } from '../../types/events';

const user = { id: 'user', x: 100, y: 100, isUser: true };
const nearbyEmployee = { id: 'agent-a', x: 150, y: 100, isUser: false };
const fartherEmployee = { id: 'agent-b', x: 210, y: 100, isUser: false };

const target = describeDialogueTarget(user, [nearbyEmployee, fartherEmployee], 118);

if (target?.id !== nearbyEmployee.id) {
  throw new Error('靠近员工时应选中最近的可对话对象');
}

if (!isDialogueActorLocked(nearbyEmployee.id, nearbyEmployee.id)) {
  throw new Error('准备对话的员工应被锁定，不能继续移动');
}

if (describeDialogueTarget(user, [fartherEmployee], 80) !== null) {
  throw new Error('距离过远时不应保留对话对象');
}

if (officeDialogueEnterKeyAction({ altKey: false, shiftKey: false, metaKey: false, ctrlKey: false }, true, false) !== 'quick-dialogue') {
  throw new Error('靠近员工时 Enter 应打开快速聊天输入框');
}

if (officeDialogueEnterKeyAction({ altKey: true, shiftKey: false, metaKey: false, ctrlKey: false }, true, false) !== 'open-chat') {
  throw new Error('靠近员工时 Alt+Enter 应打开发送消息界面');
}

if (officeDialogueEnterKeyAction({ altKey: false, shiftKey: false, metaKey: true, ctrlKey: false }, true, false) !== 'open-chat') {
  throw new Error('Mac 上靠近员工时 Command+Enter 应打开发送消息界面');
}

if (officeDialogueEnterKeyAction({ altKey: true, shiftKey: false, metaKey: false, ctrlKey: false }, true, true) !== 'none') {
  throw new Error('正在编辑文本时办公室 Enter 快捷键不应抢走输入焦点');
}

let cursorCaptureEnabled: boolean | undefined;
const fakeKeyboard = {
  addKeys(_keys: unknown, enableCapture?: boolean) {
    cursorCaptureEnabled = enableCapture;
    return {
      up: {},
      down: {},
      left: {},
      right: {},
      space: {},
      shift: {},
    };
  },
} as Phaser.Input.Keyboard.KeyboardPlugin;
createOfficeCursorKeys(fakeKeyboard);
if (cursorCaptureEnabled !== false) {
  throw new Error('办公室方向键不应阻止文本框里的左右箭头移动光标');
}

const thinkingItems: TimelineItem[] = [
  { id: 'older', kind: 'message', role: 'assistant', content: '', agentId: 'agent-a', thinkingContent: '先看输入', showingThinking: true },
  { id: 'other-agent', kind: 'message', role: 'assistant', content: '', agentId: 'agent-b', thinkingContent: '另一个人的思考', showingThinking: true },
  { id: 'latest', kind: 'message', role: 'assistant', content: '', agentId: 'agent-a', thinkingContent: '我正在比较几个方案，然后收敛到最小修改', showingThinking: true },
];

if (latestAgentThinking(thinkingItems, 'agent-a') !== '我正在比较几个方案，然后收敛到最小修改') {
  throw new Error('员工详情应保留该员工最新 assistant 思考过程');
}

const partialThought = latestAgentThought([
  { id: 'streaming', kind: 'message', role: 'assistant', content: '', agentId: 'agent-a', thinkingContent: '先分析', showingThinking: true },
], 'agent-a');
const completeThought = latestAgentThought([
  { id: 'streaming', kind: 'message', role: 'assistant', content: '', agentId: 'agent-a', thinkingContent: '先分析，再给出完整结论', showingThinking: true },
], 'agent-a');
if (!completeThought.text.includes('完整结论') || partialThought.key === completeThought.key) {
  throw new Error('流式 thinking 变完整时应产生新的气泡 key，确保最终内容会重新显示');
}

const speechItems: TimelineItem[] = [
  { id: 'assistant', kind: 'message', role: 'assistant', content: '员工自己的回复', agentId: 'agent-a' },
  { id: 'user', kind: 'message', role: 'user', content: '老板刚刚发的话', agentId: 'agent-a' },
];

if (latestAgentSpeech(speechItems, 'agent-a') !== '员工自己的回复') {
  throw new Error('员工气泡不应复读 user 消息');
}

const echoedUserSpeechItems: TimelineItem[] = [
  { id: 'user', kind: 'message', role: 'user', content: '看看最近有啥新闻', agentId: 'agent-a' },
  { id: 'echo', kind: 'message', role: 'assistant', content: '看看最近有啥新闻', agentId: 'agent-a' },
];

if (latestAgentSpeech(echoedUserSpeechItems, 'agent-a') !== '') {
  throw new Error('员工气泡不应显示与最近 user 输入相同的 assistant 内容');
}

const assistantContentItems: TimelineItem[] = [
  { id: 'older', kind: 'message', role: 'assistant', content: '旧回复', agentId: 'agent-a' },
  { id: 'user', kind: 'message', role: 'user', content: '新任务', agentId: 'agent-a' },
  { id: 'echo', kind: 'message', role: 'assistant', content: '新任务', agentId: 'agent-a' },
  { id: 'answer', kind: 'message', role: 'assistant', content: '新的员工回复', agentId: 'agent-a' },
];

if (latestAgentSpeech(assistantContentItems, 'agent-a') !== '新的员工回复') {
  throw new Error('员工气泡应跳过 user 回声并继续选择最新 assistant 内容');
}

const firstAgentSpeechEvent = latestAgentSpeechEvent([{ id: 'assistant-1', kind: 'message', role: 'assistant', content: '重复正文', agentId: 'agent-a' }], 'agent-a');
const secondAgentSpeechEvent = latestAgentSpeechEvent([{ id: 'assistant-2', kind: 'message', role: 'assistant', content: '重复正文', agentId: 'agent-a' }], 'agent-a');
if (firstAgentSpeechEvent.text !== '重复正文' || firstAgentSpeechEvent.key === secondAgentSpeechEvent.key) {
  throw new Error('员工气泡应使用 assistant message 正文和消息 key，而不是 thinking key');
}

const oldSpeechEvent = latestAgentSpeechEvent([
  { id: 'assistant-old', kind: 'message', role: 'assistant', content: '一分钟前的旧回复', agentId: 'agent-a', createdAt: '2026-06-16T10:00:00.000Z' },
], 'agent-a', '2026-06-16T10:01:00.000Z');
if (oldSpeechEvent.text !== '') {
  throw new Error('一分钟以前的旧 speech 不应显示办公室气泡');
}

const freshSpeechEvent = latestAgentSpeechEvent([
  { id: 'assistant-new', kind: 'message', role: 'assistant', content: '一分钟内的新回复', agentId: 'agent-a', createdAt: '2026-06-16T10:00:30.000Z' },
], 'agent-a', '2026-06-16T10:00:00.000Z');
if (freshSpeechEvent.text !== '一分钟内的新回复') {
  throw new Error('一分钟内的新 speech 仍应显示办公室气泡');
}

const userOnlyItems: TimelineItem[] = [
  { id: 'user-targeted', kind: 'message', role: 'user', content: '帮我看看日报，然后列出风险点', agentId: 'agent-a' },
];

if (latestAgentSpeech(userOnlyItems, 'agent-a') !== '') {
  throw new Error('员工气泡不能把发给自己的 user 消息当成自己的内容');
}

if (latestUserSpeech(userOnlyItems) !== '帮我看看日报，然后列出风险点') {
  throw new Error('用户头顶气泡应显示用户刚刚发出的内容');
}

const firstUserSpeechEvent = latestUserSpeechEvent([{ id: 'user-1', kind: 'message', role: 'user', content: '重复内容', agentId: 'agent-a' }]);
const secondUserSpeechEvent = latestUserSpeechEvent([{ id: 'user-2', kind: 'message', role: 'user', content: '重复内容', agentId: 'agent-a' }]);
if (firstUserSpeechEvent.text !== '重复内容' || firstUserSpeechEvent.key === secondUserSpeechEvent.key) {
  throw new Error('董事长连续快速发送相同内容时，也应通过不同消息 key 重新显示气泡');
}

const officeBubbleCache = new Set<string>();
const officeBubbleOrder: string[] = [];
if (!shouldShowOfficeBubble(officeBubbleCache, 'agent-a', 'message-1:12:已经说过')) {
  throw new Error('未展示过的办公室气泡应允许显示');
}

markOfficeBubbleShown(officeBubbleCache, officeBubbleOrder, 'agent-a', 'message-1:12:已经说过', 2);
if (shouldShowOfficeBubble(officeBubbleCache, 'agent-a', 'message-1:12:已经说过')) {
  throw new Error('同一个员工说过的气泡 key 不应在重新进入办公室时重复显示');
}

markOfficeBubbleShown(officeBubbleCache, officeBubbleOrder, 'agent-a', 'message-2:12:第二条', 2);
markOfficeBubbleShown(officeBubbleCache, officeBubbleOrder, 'agent-a', 'message-3:12:第三条', 2);
if (officeBubbleCache.has(officeBubbleCacheKey('agent-a', 'message-1:12:已经说过')) || !officeBubbleCache.has(officeBubbleCacheKey('agent-a', 'message-3:12:第三条'))) {
  throw new Error('办公室气泡缓存应按上限淘汰旧 key，避免无限增长');
}

const restartedOfficeBubbleCache = new Set<string>();
const restartedOfficeBubbleOrder: string[] = [];
markExistingOfficeBubblesShown(restartedOfficeBubbleCache, restartedOfficeBubbleOrder, [
  {
    agent: { id: 'agent-a', type: '001', name: '苏晚', joinedAt: '' },
    officeKind: 'team',
    isUser: false,
    status: 'idle',
    work: '整理回复',
    thinking: '',
    thinkingKey: '',
    speech: '重启前已经显示过',
    speechKey: 'assistant-old:8:重启前已经显示过',
    activityCount: 1,
    tokenText: '',
    mood: '整理桌面',
  },
]);
if (shouldShowOfficeBubble(restartedOfficeBubbleCache, 'agent-a', 'assistant-old:8:重启前已经显示过')) {
  throw new Error('前端进程重启后，历史消息初始化进场景时不应再次弹出气泡');
}
if (!shouldShowOfficeBubble(restartedOfficeBubbleCache, 'agent-a', 'assistant-new:5:新的回复')) {
  throw new Error('前端进程重启后，新消息仍应允许弹出气泡');
}

const sleepySeatedDatum: AgentOfficeDatum = {
  agent: { id: 'agent-a', type: '001', name: '苏晚', joinedAt: '', appearance: 'style-02' },
  officeKind: 'team',
  isUser: false,
  status: 'idle',
  work: '休息一下',
  thinking: '',
  thinkingKey: '',
  speech: '',
  speechKey: '',
  activityCount: 0,
  tokenText: '',
  mood: '打瞌睡',
};
if (workstationState(sleepySeatedDatum) !== 'sleeping') {
  throw new Error('打瞌睡员工应切换到 sleeping 工位状态');
}
const sleepyFrames = workstationAnimationFrameKeys(sleepySeatedDatum, 0);
if (sleepyFrames.join(',') !== 'workstation-person-style-02-sleeping-01,workstation-person-style-02-sleeping-02,workstation-person-style-02-sleeping-03,workstation-person-style-02-sleeping-04') {
  throw new Error(`打瞌睡员工应播放坐姿睡觉多帧，而不是回落 idle: ${sleepyFrames.join(',')}`);
}

if (!canAgentStroll(sleepySeatedDatum)) {
  throw new Error('空闲员工即使正在休息也应具备随机离开工位的资格');
}

if (AUTO_STROLL_MAX_ACTIVE < 3) {
  throw new Error('自动漫步不能限制成同时只有一个员工移动，否则办公室会显得全员坐着不动');
}

if (STROLL_MAX_DELAY > 18000) {
  throw new Error('空闲员工随机移动等待时间不能过长，否则短时间观察会看起来没人移动');
}

const loafingSeatedDatum: AgentOfficeDatum = {
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-02' },
  mood: '听音乐',
};
if (workstationState(loafingSeatedDatum) !== 'loafing') {
  throw new Error('听音乐员工应切换到 loafing 工位状态');
}
const loafingFrames = workstationAnimationFrameKeys(loafingSeatedDatum, 0);
if (loafingFrames.join(',') !== 'workstation-person-style-02-loafing-01,workstation-person-style-02-loafing-02,workstation-person-style-02-loafing-03,workstation-person-style-02-loafing-04') {
  throw new Error(`听音乐员工应播放坐姿摸鱼多帧，而不是静态 idle: ${loafingFrames.join(',')}`);
}

const runningSeatedDatum: AgentOfficeDatum = {
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-01' },
  status: 'running',
  mood: '',
};
if (workstationState(runningSeatedDatum) !== 'working') {
  throw new Error('运行中员工应切换到 working 工位状态');
}
const workingFrames = workstationAnimationFrameKeys(runningSeatedDatum, 0);
if (workingFrames.join(',') !== 'workstation-person-style-01-working-01,workstation-person-style-01-working-02,workstation-person-style-01-working-03,workstation-person-style-01-working-04') {
  throw new Error(`运行中员工应播放坐姿工作多帧，而不是混用 thinking 静态图: ${workingFrames.join(',')}`);
}

if (canAgentStroll(runningSeatedDatum)) {
  throw new Error('运行中的员工不能自由移动，应留在工位工作');
}

if (!actorUsesSeatedWorkstation(runningSeatedDatum)) {
  throw new Error('运行中的员工仍应使用坐姿工位层');
}

const assistantChatSprite = agentChatSpriteSrc({
  agent: { id: 'assistant-1', type: 'executive_assistant', role: 'executive_assistant', name: '苏晚', joinedAt: '', appearance: 'assistant-03' },
  officeKind: 'company',
  isUser: false,
  status: 'selected',
  work: '等待指令',
  thinking: '',
  thinkingKey: '',
  speech: '',
  speechKey: '',
  activityCount: 0,
  tokenText: '暂无 token',
  mood: '等待指令',
}, 1);
if (assistantChatSprite !== '/assets/office-sprites/characters/assistant-03/standing/character-assistant-03-standing.png?v=20260615-style02-clothes') {
  throw new Error('秘书聊天会话卡片应使用秘书自己的 standing 像素角色图，不能返回空 src 或工位合图路径');
}

const sleepyStyle03Frames = workstationAnimationFrameKeys({
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-03' },
}, 0);
if (sleepyStyle03Frames.join(',') !== 'workstation-person-style-03-sleeping-01,workstation-person-style-03-sleeping-02,workstation-person-style-03-sleeping-03,workstation-person-style-03-sleeping-04') {
  throw new Error(`style-03 打瞌睡员工应播放自己的坐姿睡觉多帧: ${sleepyStyle03Frames.join(',')}`);
}
const sleepyStyle01Frames = workstationAnimationFrameKeys({
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-01' },
}, 0);
if (sleepyStyle01Frames.join(',') !== 'workstation-person-style-01-sleeping-01,workstation-person-style-01-sleeping-02,workstation-person-style-01-sleeping-03,workstation-person-style-01-sleeping-04') {
  throw new Error(`style-01 打瞌睡员工应播放自己的坐姿睡觉多帧: ${sleepyStyle01Frames.join(',')}`);
}
const sleepyStyle04Frames = workstationAnimationFrameKeys({
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-04' },
}, 0);
if (sleepyStyle04Frames.join(',') !== 'workstation-person-style-04-sleeping-01,workstation-person-style-04-sleeping-02,workstation-person-style-04-sleeping-03,workstation-person-style-04-sleeping-04') {
  throw new Error(`style-04 打瞌睡员工应播放自己的坐姿睡觉多帧: ${sleepyStyle04Frames.join(',')}`);
}
const sleepyStyle05Frames = workstationAnimationFrameKeys({
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-05' },
}, 0);
if (sleepyStyle05Frames.join(',') !== 'workstation-person-style-05-sleeping-01,workstation-person-style-05-sleeping-02,workstation-person-style-05-sleeping-03,workstation-person-style-05-sleeping-04') {
  throw new Error(`style-05 打瞌睡员工应播放自己的坐姿睡觉多帧: ${sleepyStyle05Frames.join(',')}`);
}
const sleepyStyle06Frames = workstationAnimationFrameKeys({
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-06' },
}, 0);
if (sleepyStyle06Frames.join(',') !== 'workstation-person-style-06-sleeping-01,workstation-person-style-06-sleeping-02,workstation-person-style-06-sleeping-03,workstation-person-style-06-sleeping-04') {
  throw new Error(`style-06 打瞌睡员工应播放自己的坐姿睡觉多帧: ${sleepyStyle06Frames.join(',')}`);
}
const sleepyStyle07Frames = workstationAnimationFrameKeys({
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-07' },
}, 0);
if (sleepyStyle07Frames.join(',') !== 'workstation-person-style-07-sleeping-01,workstation-person-style-07-sleeping-02,workstation-person-style-07-sleeping-03,workstation-person-style-07-sleeping-04') {
  throw new Error(`style-07 打瞌睡员工应播放自己的坐姿睡觉多帧: ${sleepyStyle07Frames.join(',')}`);
}
const sleepyStyle08Frames = workstationAnimationFrameKeys({
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-08' },
}, 0);
if (sleepyStyle08Frames.join(',') !== 'workstation-person-style-08-sleeping-01,workstation-person-style-08-sleeping-02,workstation-person-style-08-sleeping-03,workstation-person-style-08-sleeping-04') {
  throw new Error(`style-08 打瞌睡员工应播放自己的坐姿睡觉多帧: ${sleepyStyle08Frames.join(',')}`);
}

const coffeeSeatedDatum: AgentOfficeDatum = {
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-01' },
  mood: '喝咖啡',
};
if (workstationState(coffeeSeatedDatum) !== 'coffee') {
  throw new Error('喝咖啡员工应切换到 coffee 工位状态');
}
const coffeeFrames = workstationAnimationFrameKeys(coffeeSeatedDatum, 0);
if (coffeeFrames.join(',') !== 'workstation-person-style-01-coffee-01,workstation-person-style-01-coffee-02,workstation-person-style-01-coffee-03,workstation-person-style-01-coffee-04') {
  throw new Error(`喝咖啡员工应播放坐姿喝咖啡多帧，而不是回落 idle: ${coffeeFrames.join(',')}`);
}
const style02CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeSeatedDatum,
  agent: { ...coffeeSeatedDatum.agent, appearance: 'style-02' },
}, 0);
if (style02CoffeeFrames.join(',') !== 'workstation-person-style-02-coffee-01,workstation-person-style-02-coffee-02,workstation-person-style-02-coffee-03,workstation-person-style-02-coffee-04') {
  throw new Error(`style-02 喝咖啡员工应播放自己的坐姿喝咖啡多帧: ${style02CoffeeFrames.join(',')}`);
}
const style03CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeSeatedDatum,
  agent: { ...coffeeSeatedDatum.agent, appearance: 'style-03' },
}, 0);
if (style03CoffeeFrames.join(',') !== 'workstation-person-style-03-coffee-01,workstation-person-style-03-coffee-02,workstation-person-style-03-coffee-03,workstation-person-style-03-coffee-04') {
  throw new Error(`style-03 喝咖啡员工应播放自己的坐姿喝咖啡多帧: ${style03CoffeeFrames.join(',')}`);
}
const style04CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeSeatedDatum,
  agent: { ...coffeeSeatedDatum.agent, appearance: 'style-04' },
}, 0);
if (style04CoffeeFrames.join(',') !== 'workstation-person-style-04-coffee-01,workstation-person-style-04-coffee-02,workstation-person-style-04-coffee-03,workstation-person-style-04-coffee-04') {
  throw new Error(`style-04 喝咖啡员工应播放自己的坐姿喝咖啡多帧: ${style04CoffeeFrames.join(',')}`);
}
const style05CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeSeatedDatum,
  agent: { ...coffeeSeatedDatum.agent, appearance: 'style-05' },
}, 0);
if (style05CoffeeFrames.join(',') !== 'workstation-person-style-05-coffee-01,workstation-person-style-05-coffee-02,workstation-person-style-05-coffee-03,workstation-person-style-05-coffee-04') {
  throw new Error(`style-05 喝咖啡员工应播放自己的坐姿喝咖啡多帧: ${style05CoffeeFrames.join(',')}`);
}
const style06CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeSeatedDatum,
  agent: { ...coffeeSeatedDatum.agent, appearance: 'style-06' },
}, 0);
if (style06CoffeeFrames.join(',') !== 'workstation-person-style-06-coffee-01,workstation-person-style-06-coffee-02,workstation-person-style-06-coffee-03,workstation-person-style-06-coffee-04') {
  throw new Error(`style-06 喝咖啡员工应播放自己的坐姿喝咖啡多帧: ${style06CoffeeFrames.join(',')}`);
}
const style07CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeSeatedDatum,
  agent: { ...coffeeSeatedDatum.agent, appearance: 'style-07' },
}, 0);
if (style07CoffeeFrames.join(',') !== 'workstation-person-style-07-coffee-01,workstation-person-style-07-coffee-02,workstation-person-style-07-coffee-03,workstation-person-style-07-coffee-04') {
  throw new Error(`style-07 喝咖啡员工应播放自己的坐姿喝咖啡多帧: ${style07CoffeeFrames.join(',')}`);
}
const style08CoffeeFrames = workstationAnimationFrameKeys({
  ...coffeeSeatedDatum,
  agent: { ...coffeeSeatedDatum.agent, appearance: 'style-08' },
}, 0);
if (style08CoffeeFrames.join(',') !== 'workstation-person-style-08-coffee-01,workstation-person-style-08-coffee-02,workstation-person-style-08-coffee-03,workstation-person-style-08-coffee-04') {
  throw new Error(`style-08 喝咖啡员工应播放自己的坐姿喝咖啡多帧: ${style08CoffeeFrames.join(',')}`);
}

const baseWorkstationPersonScale = workstationPersonScale(OFFICE_APPEARANCE_IDS[0]);
const mismatchedWorkstationScales = OFFICE_APPEARANCE_IDS
  .filter((appearance) => workstationPersonScale(appearance) !== baseWorkstationPersonScale);
if (mismatchedWorkstationScales.length > 0) {
  throw new Error(`所有桌上人物应使用统一缩放，避免同桌人物大小不一: ${mismatchedWorkstationScales.join(',')}`);
}

const style02WalkSouthVisual = characterSpriteVisual(sleepySeatedDatum, 0, 'walking-s');
const style02WalkWestVisual = characterSpriteVisual(sleepySeatedDatum, 0, 'walking-w');
if (style02WalkWestVisual.scale >= style02WalkSouthVisual.scale) {
  throw new Error(`style-02 侧面移动应比正面略微缩小，避免显得偏宽偏胖: west=${style02WalkWestVisual.scale.toFixed(3)}, south=${style02WalkSouthVisual.scale.toFixed(3)}`);
}

const dazeSeatedDatum: AgentOfficeDatum = {
  ...sleepySeatedDatum,
  agent: { ...sleepySeatedDatum.agent, appearance: 'style-01' },
  mood: '思考中',
};
if (workstationState(dazeSeatedDatum) !== 'daze') {
  throw new Error('思考中员工应切换到 daze 工位状态');
}
const dazeFrames = workstationAnimationFrameKeys(dazeSeatedDatum, 0);
if (dazeFrames.join(',') !== 'workstation-person-style-01-daze-01,workstation-person-style-01-daze-02,workstation-person-style-01-daze-03,workstation-person-style-01-daze-04') {
  throw new Error(`思考中员工应播放坐姿发呆多帧，而不是保持工作姿态: ${dazeFrames.join(',')}`);
}
const fallbackDazeFrames = workstationAnimationFrameKeys({
  ...dazeSeatedDatum,
  agent: { ...dazeSeatedDatum.agent, appearance: 'style-missing' },
}, 0);
if (fallbackDazeFrames.join(',') !== 'workstation-empty') {
  throw new Error(`未知形象缺少发呆和 idle 工位图时应回落 empty: ${fallbackDazeFrames.join(',')}`);
}
const style02DazeFrames = workstationAnimationFrameKeys({
  ...dazeSeatedDatum,
  agent: { ...dazeSeatedDatum.agent, appearance: 'style-02' },
}, 0);
if (style02DazeFrames.join(',') !== 'workstation-person-style-02-daze-01,workstation-person-style-02-daze-02,workstation-person-style-02-daze-03,workstation-person-style-02-daze-04') {
  throw new Error(`style-02 思考中员工应播放自己的坐姿发呆多帧: ${style02DazeFrames.join(',')}`);
}
const style03DazeFrames = workstationAnimationFrameKeys({
  ...dazeSeatedDatum,
  agent: { ...dazeSeatedDatum.agent, appearance: 'style-03' },
}, 0);
if (style03DazeFrames.join(',') !== 'workstation-person-style-03-daze-01,workstation-person-style-03-daze-02,workstation-person-style-03-daze-03,workstation-person-style-03-daze-04') {
  throw new Error(`style-03 思考中员工应播放自己的坐姿发呆多帧: ${style03DazeFrames.join(',')}`);
}
const style04DazeFrames = workstationAnimationFrameKeys({
  ...dazeSeatedDatum,
  agent: { ...dazeSeatedDatum.agent, appearance: 'style-04' },
}, 0);
if (style04DazeFrames.join(',') !== 'workstation-person-style-04-daze-01,workstation-person-style-04-daze-02,workstation-person-style-04-daze-03,workstation-person-style-04-daze-04') {
  throw new Error(`style-04 思考中员工应播放自己的坐姿发呆多帧: ${style04DazeFrames.join(',')}`);
}
const style05DazeFrames = workstationAnimationFrameKeys({
  ...dazeSeatedDatum,
  agent: { ...dazeSeatedDatum.agent, appearance: 'style-05' },
}, 0);
if (style05DazeFrames.join(',') !== 'workstation-person-style-05-daze-01,workstation-person-style-05-daze-02,workstation-person-style-05-daze-03,workstation-person-style-05-daze-04') {
  throw new Error(`style-05 思考中员工应播放自己的坐姿发呆多帧: ${style05DazeFrames.join(',')}`);
}
const style06DazeFrames = workstationAnimationFrameKeys({
  ...dazeSeatedDatum,
  agent: { ...dazeSeatedDatum.agent, appearance: 'style-06' },
}, 0);
if (style06DazeFrames.join(',') !== 'workstation-person-style-06-daze-01,workstation-person-style-06-daze-02,workstation-person-style-06-daze-03,workstation-person-style-06-daze-04') {
  throw new Error(`style-06 思考中员工应播放自己的坐姿发呆多帧: ${style06DazeFrames.join(',')}`);
}
const style07DazeFrames = workstationAnimationFrameKeys({
  ...dazeSeatedDatum,
  agent: { ...dazeSeatedDatum.agent, appearance: 'style-07' },
}, 0);
if (style07DazeFrames.join(',') !== 'workstation-person-style-07-daze-01,workstation-person-style-07-daze-02,workstation-person-style-07-daze-03,workstation-person-style-07-daze-04') {
  throw new Error(`style-07 思考中员工应播放自己的坐姿发呆多帧: ${style07DazeFrames.join(',')}`);
}
const style08DazeFrames = workstationAnimationFrameKeys({
  ...dazeSeatedDatum,
  agent: { ...dazeSeatedDatum.agent, appearance: 'style-08' },
}, 0);
if (style08DazeFrames.join(',') !== 'workstation-person-style-08-daze-01,workstation-person-style-08-daze-02,workstation-person-style-08-daze-03,workstation-person-style-08-daze-04') {
  throw new Error(`style-08 思考中员工应播放自己的坐姿发呆多帧: ${style08DazeFrames.join(',')}`);
}

const dataWithUserBubble = buildAgentData(
  [
    { id: OFFICE_USER_AGENT_ID, type: 'user', name: '路总', joinedAt: '' },
    { id: 'agent-a', type: '001', name: '苏晚', joinedAt: '' },
  ],
  'team',
  userOnlyItems,
  {},
  {},
  {},
  '',
  null,
  {},
);

if (dataWithUserBubble[0]?.speech !== '帮我看看日报，然后列出风险点') {
  throw new Error('用户 actor 应拿到自己的最新消息作为气泡内容');
}

if (!dataWithUserBubble[0]?.speechKey.includes('user-targeted')) {
  throw new Error('用户 actor 应携带最新 user 消息 key，供董事长头顶气泡去重');
}

if (dataWithUserBubble[1]?.speech !== '') {
  throw new Error('员工 actor 不应继承发给自己的 user 消息作为气泡内容');
}

const dataWithThinkingBubble = buildAgentData(
  [{ id: 'agent-a', type: '001', name: '苏晚', joinedAt: '' }],
  'team',
  [{ id: 'thought-message', kind: 'message', role: 'assistant', content: '最终回复', agentId: 'agent-a', thinkingContent: '这是完整思考内容' }],
  {},
  {},
  {},
  '',
  null,
  {},
);
if (dataWithThinkingBubble[0]?.thinking !== '这是完整思考内容' || !dataWithThinkingBubble[0]?.thinkingKey.includes('thought-message')) {
  throw new Error('员工 actor 应携带最新 thinking 文本和 message key');
}

if (dataWithThinkingBubble[0]?.speech !== '最终回复' || !dataWithThinkingBubble[0]?.speechKey.includes('thought-message')) {
  throw new Error('员工头顶气泡应携带 assistant message 正文，而不是 thinking 内容');
}

const bubbleStateSpoken = new Map<string, Set<string>>();
const runningDatum = {
  agent: { id: 'agent-a', type: '001', name: '苏晚', joinedAt: '' },
  officeKind: 'team',
  isUser: false,
  status: 'running',
  work: '正在执行任务',
  thinking: '我在检查最新执行结果',
  thinkingKey: 'thought-running',
  speech: '任务已经完成',
  speechKey: '',
  activityCount: 8,
  tokenText: '',
  mood: '专注冲刺',
} as const;

if (nextActorBubbleText(runningDatum, bubbleStateSpoken, '摸鱼一下') !== '任务已经完成') {
  throw new Error('有最新 agent 消息时员工气泡应优先显示消息内容');
}

const runningSpeechOnlyDatum = { ...runningDatum, thinking: '', speech: '这是最新的 agent 回复' } as const;
if (nextActorBubbleText(runningSpeechOnlyDatum, new Map(), '摸鱼一下') !== '这是最新的 agent 回复') {
  throw new Error('运行中没有 thinking 时应显示最新 agent 消息');
}

markBubbleTextSpoken(bubbleStateSpoken, 'agent-a', '我在检查最新执行结果');
if (nextActorBubbleText(runningDatum, bubbleStateSpoken, '摸鱼一下') !== '任务已经完成') {
  throw new Error('thinking 展示过后如果有最新 agent 消息，应继续显示 agent 消息');
}

const runningThinkingOnlyDatum = { ...runningDatum, speech: '' } as const;
if (nextActorBubbleText(runningThinkingOnlyDatum, new Map(), '摸鱼一下') !== '我在检查最新执行结果') {
  throw new Error('没有 agent 消息内容时才显示 thinking');
}

const idleDatum = { ...runningDatum, status: 'idle', thinking: '旧思考', speech: '旧回复', mood: '整理桌面' } as const;
if (nextActorBubbleText(idleDatum, bubbleStateSpoken, '摸鱼一下') !== '旧回复') {
  throw new Error('空闲员工有最新 agent 消息时应优先显示消息');
}

if (shouldDelayIdleBubble(idleDatum, '', 1000, 5000)) {
  throw new Error('空闲员工有最新 agent 消息时不应被自言自语延迟门控拦住');
}

if (nextActorBubbleText(idleDatum, bubbleStateSpoken, '摸鱼一下', '刚结束的最新思考') !== '旧回复') {
  throw new Error('空闲员工有 agent 消息时 pending thinking 不应抢掉消息');
}

const idleThinkingOnlyDatum = { ...idleDatum, speech: '' } as const;
if (!shouldDelayIdleBubble(idleThinkingOnlyDatum, '', 1000, 5000)) {
  throw new Error('空闲员工没有最新 agent 消息时，自言自语应继续遵守延迟门控');
}

if (nextActorBubbleText(idleThinkingOnlyDatum, bubbleStateSpoken, '摸鱼一下', '刚结束的最新思考') !== '刚结束的最新思考') {
  throw new Error('空闲员工没有 agent 消息时才使用待展示 thinking 兜底');
}

markBubbleTextSpoken(bubbleStateSpoken, 'agent-a', '摸鱼一下');
if (nextActorBubbleText(idleThinkingOnlyDatum, bubbleStateSpoken, '摸鱼一下') !== '') {
  throw new Error('没有 agent 消息时，自言自语已经展示过后不应重复显示');
}

const userDatum = { ...runningDatum, agent: { id: OFFICE_USER_AGENT_ID, type: 'user', name: '路总', joinedAt: '' }, isUser: true, status: 'idle', speech: '请看下日报' } as const;
if (nextActorBubbleText(userDatum, new Map(), '') !== '请看下日报') {
  throw new Error('用户 actor 气泡应显示用户刚发出的内容');
}

const spoken = new Map<string, Set<string>>();
markBubbleTextSpoken(spoken, 'agent-a', '员工自己的回复');
if (shouldBubbleTextSpeak(spoken, 'agent-a', '员工自己的回复')) {
  throw new Error('员工说过的气泡内容不应重复显示');
}

if (shouldClearBlockedIdleAction(undefined, false)) {
  throw new Error('非 idle 员工没有 idle 动作时不应每帧清掉气泡');
}

if (!shouldClearBlockedIdleAction('self-talk', false)) {
  throw new Error('非 idle 员工仍应清理正在播放的 idle 动作');
}

if (fitBubbleText('这是一段需要在气泡里显示更多内容的长句子', 30).length <= 16) {
  throw new Error('气泡应支持显示更多内容');
}

if (bubbleDisplayDuration('短句') >= bubbleDisplayDuration('这是一段明显更长的气泡内容，需要停留更久方便阅读')) {
  throw new Error('长气泡应根据内容长度停留更久');
}

const shortLifecycle = bubbleLifecycleTiming('短句');
if (shortLifecycle.fadeDelay < bubbleDisplayDuration('短句')) {
  throw new Error('气泡应完整停留 displayDuration 后才开始淡出，不能提前变透明');
}

if (shortLifecycle.totalDuration <= shortLifecycle.fadeDelay) {
  throw new Error('气泡总生命周期应包含淡出时间，避免逻辑停留和视觉停留不一致');
}

if (nextActionAtAfterBubble(500, 1000, shortLifecycle.totalDuration, 9000) <= 500) {
  throw new Error('气泡出现后应推迟已过期的 idle 动作时间，避免下一帧被自言自语抢掉');
}

if (nextActionAtAfterBubble(20000, 1000, shortLifecycle.totalDuration, 9000) !== 20000) {
  throw new Error('气泡不应缩短已经排在更晚的 idle 动作时间');
}

if (officeAgentRunningRunId({ 'assistant-1': 'stale-run' }, { 'assistant-1': '' }, 'assistant-1') !== '') {
  throw new Error('秘书外部会话完成后应覆盖当前团队里残留的运行状态');
}

const shortBubble = ambientBubbleMetrics('短句');
const longBubble = ambientBubbleMetrics('这是一段更长的员工回复内容，需要气泡根据文本长度扩大，并且允许展示更多内容给老板看，最好能覆盖五十个字符以上的真实消息');
if (shortBubble.width >= longBubble.width || shortBubble.height >= longBubble.height) {
  throw new Error('气泡应根据内容自适应扩大，而不是固定尺寸');
}

if (longBubble.text.length <= 48) {
  throw new Error('气泡应允许显示比旧版更多的员工内容');
}

const multilineBubble = ambientBubbleMetrics('哈哈，谢谢路总关心！不过您忘啦——我不用睡觉的，您休息了我就在这儿守着，明天您醒了随时找我！您才是早点休息，都晚上9点了，忙完就回家吧～');
const multilineCount = estimateBubbleTextLines(multilineBubble.text, multilineBubble.wrapWidth);
if (multilineBubble.height < multilineCount * multilineBubble.lineHeight + 36) {
  throw new Error('多行中文气泡应留足底部空间，不能裁掉最后一行');
}

if (educateReactionForPress([0, 400, 800], 1000) !== 'cooldown') {
  throw new Error('短时间教育太多次应进入冷却提示');
}

if (educateReactionForPress([0, 1800], 2400) !== 'posture') {
  throw new Error('正常间隔教育应只进入被教育姿态，不应触发人物抖动');
}

if (officeSubmitConversationId('team-1', 'company-1', 'assistant-1', 'assistant-1') !== 'company-1') {
  throw new Error('团队办公室里的秘书消息应投递到公司会话');
}

if (officeSubmitConversationId('team-1', 'company-1', 'member-1', 'assistant-1') !== 'team-1') {
  throw new Error('团队成员消息应投递到当前团队会话');
}

if (officeShouldShowTeamListEntry('company')) {
  throw new Error('公司办公室只应显示公司通讯和公司管理，不应显示团队列表入口');
}

if (!officeShouldShowTeamListEntry('team')) {
  throw new Error('团队办公室仍应显示团队列表入口');
}

const directoryGroups = [
  {
    key: '__assistant__',
    label: '董事长办公室',
    detail: '董事长助理',
    teams: [{
      key: '__assistant__:office',
      label: '董事长办公室',
      contacts: [{
        key: companyDirectoryContactKey('company-1', 'assistant-1'),
        conversationId: 'company-1',
        agent: { id: 'assistant-1', type: '005', name: '苏晚', title: '董事长助理', joinedAt: '' },
        appearance: 'style-01',
        projectName: '董事长办公室',
        teamName: '董事长办公室',
        isAssistant: true,
        isLeader: false,
        isGroup: false,
      }],
    }],
  },
  {
    key: 'project-1',
    label: '项目',
    detail: '项目',
    teams: [{
      key: 'project-1:team-1',
      label: '开发团队',
      contacts: [{
        key: companyDirectoryContactKey('team-1', 'leader-1'),
        conversationId: 'team-1',
        agent: { id: 'leader-1', type: '001', name: '乔一', title: '负责人', joinedAt: '' },
        appearance: 'style-02',
        projectName: '项目',
        teamName: '开发团队',
        isAssistant: false,
        isLeader: true,
        isGroup: false,
      }],
    }],
  },
];

if (findCompanyDirectoryContactByKey(directoryGroups, companyDirectoryContactKey('company-1', 'assistant-1'))?.agent.name !== '苏晚') {
  throw new Error('公司通讯应能按联系人 key 精确选中董事长助理');
}

if (findCompanyDirectoryContact(directoryGroups, 'team-1', 'leader-1')?.agent.name !== '乔一') {
  throw new Error('公司通讯应能按当前会话和员工选中团队成员');
}

const sameNameDirectoryGroups = buildCompanyDirectoryGroups([
  {
    id: 'conv-alpha-a',
    teamId: 'T0001',
    title: '开发团队',
    threadId: 'thread-alpha-a',
    team: { templateId: 'template-dev', name: '开发团队', leaderAgentType: '001', agentTypes: [] },
    participants: [{ id: 'leader-alpha-a', type: '001', name: '夏予', joinedAt: '', isLeader: true }],
    workspacePath: '/Users/lucheng/Projects/alpha',
    reasoningEffort: '',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'conv-alpha-b',
    teamId: 'T0002',
    title: '开发团队',
    threadId: 'thread-alpha-b',
    team: { templateId: 'template-dev', name: '开发团队', leaderAgentType: '001', agentTypes: [] },
    participants: [{ id: 'leader-alpha-b', type: '001', name: '姜澈', joinedAt: '', isLeader: true }],
    workspacePath: '/Users/lucheng/Projects/alpha',
    reasoningEffort: '',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'conv-beta-a',
    teamId: 'T0001',
    title: '开发团队',
    threadId: 'thread-beta-a',
    team: { templateId: 'template-dev', name: '开发团队', leaderAgentType: '001', agentTypes: [] },
    participants: [{ id: 'leader-beta-a', type: '001', name: '秦禾', joinedAt: '', isLeader: true }],
    workspacePath: '/Users/lucheng/Projects/beta',
    reasoningEffort: '',
    createdAt: '',
    updatedAt: '',
  },
]);

if (sameNameDirectoryGroups.length !== 2) {
  throw new Error('公司通讯应先按项目路径分组，不同项目不能合在一个项目组里');
}

const alphaTeams = sameNameDirectoryGroups.find((group) => group.detail === '/Users/lucheng/Projects/alpha')?.teams || [];
if (alphaTeams.length !== 2) {
  throw new Error('公司通讯应在同一项目内按团队名称和团队编号拆分同名团队');
}

if (!alphaTeams.every((team) => team.key.includes('开发团队') && (team.key.includes('T0001') || team.key.includes('T0002')))) {
  throw new Error('公司通讯团队 key 应包含团队名称和团队编号，不能只依赖会话 ID');
}
