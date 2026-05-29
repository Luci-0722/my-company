import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import Phaser from 'phaser';
import type { Conversation, ConversationAgent, OwnerProfile, TimelineItem } from '../types/events';
import { agentOfficeAppearance as agentAppearance } from '../utils/officeAppearance';
import type { ContextUsage } from './Composer';
import type { TeamHomeTab } from './TeamHome';

type AgentOfficeStatus = 'running' | 'selected' | 'working' | 'idle';
type WorkstationState = 'idle' | 'selected' | 'working' | 'thinking' | 'sleeping';
type CharacterPose = 'standing' | 'walking';

type AgentOfficeDatum = {
  agent: ConversationAgent;
  officeKind: 'team' | 'company';
  isUser: boolean;
  status: AgentOfficeStatus;
  work: string;
  activityCount: number;
  tokenText: string;
  mood: string;
};

type IdleAction = 'self-talk' | 'sip-coffee' | 'stretch' | 'look-around' | 'check-notes' | 'keyboard-tap' | 'use-amenity';

type OfficeAmenityKind = 'water-cooler' | 'coffee-machine' | 'printer';
type OfficeAmenityCategory = 'break' | 'utility';

type OfficeAmenityCatalogItem = {
  id: string;
  kind: OfficeAmenityKind;
  asset: string;
  label: string;
  category: OfficeAmenityCategory;
  displayWidth: number;
  preferredMoods: string[];
  lines: readonly string[];
};

type PlacedAmenity = {
  instanceId: string;
  catalogId: string;
  position: OfficePosition;
};

type OfficeAmenityVisitTarget = {
  catalog: OfficeAmenityCatalogItem;
  amenity: PlacedAmenity;
  position: OfficePosition;
};

type AgentActor = {
  datum: AgentOfficeDatum;
  deskRoot: Phaser.GameObjects.Container;
  deskSprite: Phaser.GameObjects.Image;
  root: Phaser.GameObjects.Container;
  sprite: Phaser.GameObjects.Image;
  effectMarks: Phaser.GameObjects.Text[];
  effectPixels: Phaser.GameObjects.Rectangle[];
  statusMark?: Phaser.GameObjects.Text;
  baseY: number;
  homePosition: OfficePosition;
  phase: number;
  dragging: boolean;
  motionMode: 'at-desk' | 'strolling' | 'returning';
  motionTween?: Phaser.Tweens.Tween;
  nextStrollAt: number;
  actionMode?: IdleAction;
  actionRoot?: Phaser.GameObjects.Container;
  actionBubble?: Phaser.GameObjects.Container;
  actionTweens: Phaser.Tweens.Tween[];
  actionUntil: number;
  nextActionAt: number;
  targetAmenity?: OfficeAmenityVisitTarget;
  visualKey: string;
};

type OfficePosition = {
  x: number;
  y: number;
};

type OfficeLayout = Record<string, OfficePosition>;
type OfficeAmenityLayout = PlacedAmenity[];

type MailEvent = {
  id: string;
  fromAgentId: string;
  targetAgentName: string;
};

type CompanyDirectoryContact = {
  key: string;
  conversationId: string;
  agent: ConversationAgent;
  appearance: string;
  projectName: string;
  teamName: string;
  isAssistant: boolean;
  isLeader: boolean;
};

type CompanyDirectoryTeam = {
  key: string;
  label: string;
  contacts: CompanyDirectoryContact[];
};

type CompanyDirectoryGroup = {
  key: string;
  label: string;
  detail: string;
  teams: CompanyDirectoryTeam[];
};

type Props = {
  conversation: Conversation | null;
  conversations: Conversation[];
  activeConversationId: string | null;
  items: TimelineItem[];
  runningRunByAgent: Record<string, string>;
  selectedAgentId: string;
  contextUsage: ContextUsage | null;
  agentContextUsage: Record<string, ContextUsage>;
  ownerProfile?: OwnerProfile;
  chatPanel: ReactNode;
  onSelectAgent: (agentId: string) => void;
  onCreateConversation: () => void;
  onSelectConversation: (conversationId: string) => void;
  onSelectCompanyContact: (conversationId: string, agentId: string) => void;
  companyChatOpen: boolean;
  onCompanyChatOpenChange: (open: boolean) => void;
  onDeleteConversation: (conversationId: string) => void;
  onOpenConsoleTab: (tab: TeamHomeTab) => void;
  onOpenEmployeeManagement: () => void;
  onOpenCompanyManagement: () => void;
};

type OfficeScenePayload = {
  data: AgentOfficeDatum[];
  officeKind: 'team' | 'company';
  selectedAgentId: string;
  layout: OfficeLayout;
  amenityLayout: OfficeAmenityLayout;
  mailEvents: MailEvent[];
  onReady: () => void;
  onSelectAgent: (agentId: string) => void;
  onInspectAgent: (agentId: string | null) => void;
  onHoverAgent: (agentId: string | null) => void;
  onOpenTaskBoard: () => void;
  onAgentMove: (agentId: string, position: OfficePosition) => void;
};

const SCENE_WIDTH = 1536;
const SCENE_HEIGHT = 960;
const OFFICE_BACKGROUND_SRC = '/assets/pixel-office-bg-v2.png';
const CHAIRMAN_OFFICE_BACKGROUND_SRC = '/assets/pixel-chairman-office-bg.png';
const CHAIRMAN_BOSS_DESK_SRC = '/assets/office-sprites/boss-desk-front.png';
const OFFICE_USER_AGENT_ID = '__office_user__';
const CHAIRMAN_BOSS_DESK_ID = '__chairman_boss_desk__';
const CHAIRMAN_BOSS_DESK_WIDTH = 440;
const CHAIRMAN_BOSS_DESK_HEIGHT = 440;
const CHAIRMAN_BOSS_DESK_HIT_WIDTH = 404;
const CHAIRMAN_BOSS_DESK_HIT_HEIGHT = 175;
const OFFICE_APPEARANCE_IDS = ['style-01', 'style-02', 'style-03', 'style-04', 'style-05', 'style-06', 'style-07', 'style-08'] as const;
const WORKSTATION_STATES: WorkstationState[] = ['idle', 'selected', 'working', 'thinking', 'sleeping'];
const CHARACTER_POSES: CharacterPose[] = ['standing', 'walking'];
const WORKSTATION_ASSETS = {
  empty: '/assets/office-sprites/workstation-empty.png',
  ...Object.fromEntries(OFFICE_APPEARANCE_IDS.flatMap((appearance) => (
    WORKSTATION_STATES.map((state) => [
      `${appearance}-${state}`,
      `/assets/office-sprites/workstation-${appearance}-${state}.png`,
    ])
  ))),
} as Record<string, string>;
const CHARACTER_ASSETS = Object.fromEntries(OFFICE_APPEARANCE_IDS.flatMap((appearance) => (
  CHARACTER_POSES.map((pose) => [
    `${appearance}-${pose}`,
    `/assets/office-sprites/character-${appearance}-${pose}.png`,
  ])
))) as Record<string, string>;
const AMENITY_ASSETS = {
  'water-cooler': '/assets/office-amenities-v2/water-cooler.png',
  'coffee-machine': '/assets/office-amenities-v2/coffee-machine.png',
  'printer-corner': '/assets/office-amenities-v2/printer-corner.png',
};
const TEXT_FONT = 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace';
const OFFICE_LAYOUT_STORAGE_PREFIX = 'nocode-office-layout';
const DESK_SPRITE_SCALE = 0.5;
const CHARACTER_SPRITE_SCALE = 0.44;
const DESK_SLOT_WIDTH = 186;
const DESK_SLOT_HEIGHT = 132;
const STROLL_MIN_DISTANCE = 58;
const STROLL_MIN_DELAY = 22000;
const STROLL_MAX_DELAY = 42000;
const STROLL_SPEED = 92;
const RETURN_SPEED = 420;
const USER_CONTROL_SPEED = 150;
const STROLL_RETURN_PAUSE_MIN = 1600;
const STROLL_RETURN_PAUSE_MAX = 4200;
const AUTO_STROLL_MAX_ACTIVE = 1;
const AUTO_AMENITY_VISIT_CHANCE = 18;
const IDLE_ACTION_MIN_DELAY = 9000;
const IDLE_ACTION_MAX_DELAY = 18000;
const IDLE_ACTION_DURATION = 3200;
const IDLE_ACTION_TEXT_CHANCE = 18;
const ACTOR_DEPTH_BASE = 100;
const ACTOR_LABEL_DEPTH_OFFSET = 1;
const CHARACTER_FOOT_DEPTH_OFFSET = 70;
const ACTOR_DRAG_DEPTH = 2400;
const DESK_SLOT_GUIDE_DEPTH = 2300;
const MAIL_DEPTH = 2500;
const TASK_BOARD_HIT_PADDING_X = 28;
const TASK_BOARD_HIT_PADDING_Y = 22;
const AMENITY_HIT_PADDING_X = 32;
const AMENITY_HIT_PADDING_Y = 28;
const AMENITY_POSITION_PADDING = 20;
const IDLE_ACTIONS = ['self-talk', 'sip-coffee', 'stretch', 'look-around', 'check-notes', 'keyboard-tap'] as const;
const WALKING_ACTIONS = ['self-talk', 'look-around'] as const;
const SELF_TALK_LINES = [
  '这个命名还能再短点',
  '先把边界想清楚',
  '跑完检查再说',
  '这块可以拆小一点',
  '等下记得补个用例',
  '这个方案挺稳',
  '别急，先看日志',
  '这里应该还有捷径',
  '咖啡还热着',
  '白板上那条有用',
  '这 bug 有点社恐',
  '我刚刚想啥来着',
  '先假装很有把握',
  '这锅先放桌上',
  '日志说它也不懂',
  '这行代码在演我',
  '我和缓存谁先疯',
  '别动，我在玄学',
  '变量名开始摆烂',
  '今天 CPU 也累了',
  '先喝口水压压惊',
  '这个需求会转弯',
  '键盘刚才点头了',
  '测试先别看我',
  '我怀疑少个分号',
  '这段逻辑在装睡',
  '老板别突然刷新',
  '复制之前先祈祷',
  '它昨天还好好的',
  '先把锅藏进注释',
  '脑子加载中...',
  '我需要一只橡皮鸭',
  '这不是 bug 是性格',
  '需求又长腿了',
  '代码在跟我谈判',
  '让我先眯三秒',
  '这波先稳住表情',
  '别问，问就是异步',
  '我在和缩进和解',
  '今天先不惹类型',
] as const;
const STROLLING_MOODS = ['喝咖啡', '听音乐', '思考中', '整理桌面'] as const;
const DESK_SLOTS: OfficePosition[] = [
  { x: 300, y: 423 }, { x: 560, y: 423 }, { x: 820, y: 423 }, { x: 1080, y: 423 }, { x: 1340, y: 423 },
  { x: 300, y: 618 }, { x: 560, y: 618 }, { x: 820, y: 618 }, { x: 1080, y: 618 }, { x: 1340, y: 618 },
  { x: 420, y: 800 }, { x: 730, y: 800 }, { x: 1060, y: 800 },
];

const WALK_SPOTS: OfficePosition[] = [
  { x: 1092, y: 366 }, { x: 1206, y: 360 }, { x: 1284, y: 708 },
  { x: 390, y: 332 }, { x: 650, y: 334 }, { x: 925, y: 334 }, { x: 1188, y: 334 },
  { x: 420, y: 524 }, { x: 690, y: 526 }, { x: 945, y: 526 }, { x: 1215, y: 526 },
  { x: 310, y: 724 }, { x: 585, y: 704 }, { x: 875, y: 706 }, { x: 1188, y: 704 },
  { x: 522, y: 890 }, { x: 875, y: 884 }, { x: 1260, y: 872 },
];
const OFFICE_USER_PATROL_POSITION: OfficePosition = { x: 430, y: 535 };
const COMPANY_OWNER_POSITION: OfficePosition = { x: 690, y: 500 };
const COMPANY_ASSISTANT_POSITION: OfficePosition = { x: 430, y: 540 };
const COMPANY_BOSS_DESK_POSITION: OfficePosition = { x: 640, y: 690 };
const OFFICE_AMENITY_CATALOG: OfficeAmenityCatalogItem[] = [
  {
    id: 'water-cooler',
    kind: 'water-cooler',
    asset: 'amenity-water-cooler',
    label: '饮水机',
    category: 'break',
    displayWidth: 112,
    preferredMoods: ['思考中', '听音乐', '整理桌面'],
    lines: ['先喝口水', '补水回来继续', '水冷静一点'],
  },
  {
    id: 'coffee-machine',
    kind: 'coffee-machine',
    asset: 'amenity-coffee-machine',
    label: '咖啡机',
    category: 'break',
    displayWidth: 150,
    preferredMoods: ['喝咖啡', '思考中'],
    lines: ['咖啡续上', '萃取一点灵感', '这杯给线程池'],
  },
  {
    id: 'printer',
    kind: 'printer',
    asset: 'amenity-printer-corner',
    label: '打印机',
    category: 'utility',
    displayWidth: 180,
    preferredMoods: ['整理桌面', '思考中'],
    lines: ['打印一份清单', '纸又快没了', '把资料带上'],
  },
];
const FIXED_OFFICE_AMENITY_LAYOUT: OfficeAmenityLayout = [
  {
    instanceId: 'fixed-water-cooler',
    catalogId: 'water-cooler',
    position: { x: 1018, y: 86 },
  },
  {
    instanceId: 'fixed-coffee-machine',
    catalogId: 'coffee-machine',
    position: { x: 1168, y: 120 },
  },
  {
    instanceId: 'fixed-printer',
    catalogId: 'printer',
    position: { x: 1268, y: 690 },
  },
];
const COMPANY_OFFICE_AMENITY_LAYOUT: OfficeAmenityLayout = [];

function itemAgentId(item: TimelineItem) {
  return 'agentId' in item ? item.agentId || '' : '';
}

function summarizeItem(item: TimelineItem) {
  if (item.kind === 'message') {
    return item.content.trim() || (item.role === 'assistant' ? '整理回复' : '收到输入');
  }
  if (item.kind === 'tool') {
    return item.status === 'running' ? `调用 ${item.name}` : `${item.name} 完成`;
  }
  if (item.kind === 'file') {
    return `编辑 ${item.path.split('/').pop() || item.path}`;
  }
  if (item.kind === 'self-review') {
    return item.status === 'running' ? '自审运行' : '完成自审';
  }
  return item.text;
}

function compactText(value: string, maxLength = 36) {
  const singleLine = value.replace(/\s+/g, ' ').trim();
  return singleLine.length > maxLength ? `${singleLine.slice(0, maxLength)}...` : singleLine;
}

function fitBubbleText(value: string, maxLength: number) {
  const singleLine = value.replace(/\s+/g, ' ').trim();
  if (singleLine.length <= maxLength) return singleLine;
  return `${singleLine.slice(0, Math.max(1, maxLength - 3))}...`;
}

function currentTask(conversation: Conversation | null, items: TimelineItem[]) {
  const latestUser = [...items].reverse().find((item) => item.kind === 'message' && item.role === 'user');
  if (latestUser?.kind === 'message') {
    return compactText(latestUser.content, 42);
  }
  return compactText(conversation?.title?.trim() || '等待新的任务', 42);
}

function officeLayoutStorageKey(conversationId: string) {
  return `${OFFICE_LAYOUT_STORAGE_PREFIX}:${conversationId}`;
}

function readOfficeLayout(conversationId: string | undefined): OfficeLayout {
  if (!conversationId) return {};
  try {
    const raw = localStorage.getItem(officeLayoutStorageKey(conversationId));
    if (!raw) return {};
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object') return {};
    return Object.fromEntries(
      Object.entries(parsed as Record<string, unknown>).flatMap(([agentId, value]) => {
        if (!value || typeof value !== 'object') return [];
        const position = value as Record<string, unknown>;
        const x = typeof position.x === 'number' ? position.x : Number.NaN;
        const y = typeof position.y === 'number' ? position.y : Number.NaN;
        if (!Number.isFinite(x) || !Number.isFinite(y)) return [];
        return [[agentId, { x: Math.round(x), y: Math.round(y) }]];
      }),
    );
  } catch {
    return {};
  }
}

function writeOfficeLayout(conversationId: string | undefined, layout: OfficeLayout) {
  if (!conversationId) return;
  localStorage.setItem(officeLayoutStorageKey(conversationId), JSON.stringify(layout));
}

function clampOfficePosition(position: OfficePosition, isBoss = false): OfficePosition {
  return {
    x: Phaser.Math.Clamp(Math.round(position.x), isBoss ? 230 : 285, isBoss ? SCENE_WIDTH - 230 : SCENE_WIDTH - 285),
    y: Phaser.Math.Clamp(Math.round(position.y), isBoss ? 300 : 335, isBoss ? SCENE_HEIGHT - 110 : SCENE_HEIGHT - 90),
  };
}

function clampOfficeObjectPosition(position: OfficePosition, width: number, height: number): OfficePosition {
  return {
    x: Phaser.Math.Clamp(Math.round(position.x), AMENITY_POSITION_PADDING, SCENE_WIDTH - width - AMENITY_POSITION_PADDING),
    y: Phaser.Math.Clamp(Math.round(position.y), AMENITY_POSITION_PADDING, SCENE_HEIGHT - height - AMENITY_POSITION_PADDING),
  };
}

function officeAmenityCatalog(catalogId: string) {
  return OFFICE_AMENITY_CATALOG.find((item) => item.id === catalogId) ?? null;
}

function amenityDisplayHeight(catalog: OfficeAmenityCatalogItem) {
  if (catalog.kind === 'water-cooler') return Math.round(catalog.displayWidth * (488 / 215));
  if (catalog.kind === 'coffee-machine') return Math.round(catalog.displayWidth * (486 / 352));
  return Math.round(catalog.displayWidth * (439 / 486));
}

function amenityVisitPosition(amenity: PlacedAmenity, catalog: OfficeAmenityCatalogItem): OfficePosition {
  return clampOfficePosition({
    x: amenity.position.x + catalog.displayWidth / 2,
    y: amenity.position.y + amenityDisplayHeight(catalog) + 42,
  });
}

function officeDistance(from: OfficePosition, to: OfficePosition) {
  return Phaser.Math.Distance.Between(from.x, from.y, to.x, to.y);
}

function isSameOfficePosition(from: OfficePosition, to: OfficePosition, tolerance = 3) {
  return Math.abs(from.x - to.x) <= tolerance && Math.abs(from.y - to.y) <= tolerance;
}

function canAgentStroll(datum: AgentOfficeDatum) {
  return !datum.isUser && datum.status === 'idle' && (STROLLING_MOODS as readonly string[]).includes(datum.mood);
}

function shouldReturnForStatus(datum: AgentOfficeDatum) {
  return datum.status === 'running' || datum.status === 'working';
}

function canAgentIdleAct(datum: AgentOfficeDatum) {
  return !datum.isUser && datum.status === 'idle' && datum.mood !== '打瞌睡';
}

function actorUsesSeatedWorkstation(datum: AgentOfficeDatum) {
  return datum.officeKind !== 'company' && !datum.isUser && !canAgentStroll(datum);
}

function isOfficeUserAgent(agent: ConversationAgent) {
  return agent.id === OFFICE_USER_AGENT_ID || agent.type === 'user';
}

function isTextEditingElement(element: Element | null) {
  return element instanceof HTMLInputElement
    || element instanceof HTMLTextAreaElement
    || element instanceof HTMLSelectElement
    || (element instanceof HTMLElement && element.isContentEditable);
}

function createOfficeUserAgent(conversation: Conversation | null, ownerProfile?: OwnerProfile): ConversationAgent | null {
  if (!conversation) return null;
  const identity = conversation.team?.userIdentity;
  return {
    id: OFFICE_USER_AGENT_ID,
    type: 'user',
    name: ownerProfile?.name?.trim() || identity?.name?.trim() || '我',
    description: identity?.role?.trim() || ownerProfile?.title?.trim() || '老板',
    joinedAt: conversation.createdAt || new Date(0).toISOString(),
    appearance: ownerProfile?.appearance?.trim() || identity?.appearance?.trim() || 'style-01',
  };
}

function officeAgents(conversation: Conversation | null, ownerProfile?: OwnerProfile) {
  const userAgent = createOfficeUserAgent(conversation, ownerProfile);
  return userAgent ? [userAgent, ...(conversation?.participants || [])] : conversation?.participants || [];
}

function buildAgentData(
  agents: ConversationAgent[],
  officeKind: 'team' | 'company',
  items: TimelineItem[],
  runningRunByAgent: Record<string, string>,
  officeSelectedAgentId: string,
  contextUsage: ContextUsage | null,
  agentContextUsage: Record<string, ContextUsage>,
): AgentOfficeDatum[] {
  const fallbackConversationTokenText = contextUsage
    ? `${contextUsage.input + contextUsage.output} tokens，剩余 ${Math.round(contextUsage.tokensLeftPercent)}%`
    : '';
  return agents.map((agent, index) => {
    const usage = agentContextUsage[agent.id];
    const tokenText = usage
      ? `${usage.input + usage.output} tokens，剩余 ${Math.round(usage.tokensLeftPercent)}%`
      : fallbackConversationTokenText
        ? `暂无个人统计，会话 ${fallbackConversationTokenText}`
        : '暂无个人 token 统计';
    const agentItems = items.filter((item) => itemAgentId(item) === agent.id);
    const latest = [...agentItems].reverse().find((item) => item.kind !== 'status' || item.text.trim());
    const hasRunningTool = agentItems.some((item) => item.kind === 'tool' && item.status === 'running');
    const status: AgentOfficeStatus = runningRunByAgent[agent.id]
      ? 'running'
      : agent.id === officeSelectedAgentId && !isOfficeUserAgent(agent)
        ? 'selected'
        : hasRunningTool
          ? 'working'
          : 'idle';
    const idleMood = ['喝咖啡', '听音乐', '思考中', '整理桌面', '打瞌睡'][index % 5];
    const mood = status === 'running'
      ? '专注冲刺'
      : status === 'selected'
        ? '等待指令'
        : status === 'working'
          ? ['设计中', '分析中', '讨论中', '查资料'][index % 4]
          : idleMood;
    return {
      agent,
      officeKind,
      isUser: isOfficeUserAgent(agent),
      status,
      work: compactText(latest ? summarizeItem(latest) : agent.description || mood, 34),
      activityCount: agentItems.length,
      tokenText,
      mood,
    };
  });
}

function buildMailEvents(items: TimelineItem[]): MailEvent[] {
  return items.flatMap((item) => {
    if (item.kind !== 'tool' || item.name !== 'send_message') return [];
    const targetAgentName = targetAgentNameFromTool(item);
    if (!targetAgentName) return [];
    return [{
      id: item.toolCallId,
      fromAgentId: itemAgentId(item),
      targetAgentName,
    }];
  }).slice(-4);
}

function teamWorkstationIndex(data: AgentOfficeDatum[], datumIndex: number) {
  let workstationIndex = 0;
  for (let index = 0; index < datumIndex; index += 1) {
    const datum = data[index];
    if (datum.officeKind !== 'company' && !datum.isUser) {
      workstationIndex += 1;
    }
  }
  return workstationIndex;
}

function actorHasTeamWorkstation(datum: AgentOfficeDatum) {
  return datum.officeKind !== 'company' && !datum.isUser;
}

function targetAgentNameFromTool(item: TimelineItem) {
  if (item.kind !== 'tool') return '';
  const fromArguments = String(item.arguments.target_agent_name || item.arguments.targetAgentName || '').trim();
  if (fromArguments) return fromArguments;
  const summary = item.resultSummary || '';
  const match = summary.match(/已发送给\s*([^，,\s]+)/) || summary.match(/已向\s*([^，,\s]+)\s*发送消息/);
  return match?.[1]?.trim() || '';
}

function statusLabel(status: AgentOfficeStatus) {
  if (status === 'running') return '努力工作';
  if (status === 'selected') return '已选中';
  if (status === 'working') return '处理中';
  return '待命';
}

function statusColor(status: AgentOfficeStatus) {
  if (status === 'running') return 0xd9543c;
  if (status === 'selected') return 0x5fa95b;
  if (status === 'working') return 0xd09b42;
  return 0x4f82bd;
}

function workstationState(datum: AgentOfficeDatum): WorkstationState {
  if (datum.status === 'running') return 'working';
  if (datum.status === 'selected') return 'selected';
  if (datum.status === 'working') return 'thinking';
  if (datum.status === 'idle' && datum.mood === '打瞌睡') return 'sleeping';
  return 'idle';
}

function workstationImageKey(datum: AgentOfficeDatum, index: number) {
  return `workstation-${agentAppearance(datum.agent, index)}-${workstationState(datum)}`;
}

function characterImageKey(datum: AgentOfficeDatum, index: number, pose: CharacterPose = 'standing') {
  return `character-${agentAppearance(datum.agent, index)}-${pose}`;
}

function actorVisualKey(datum: AgentOfficeDatum, index: number) {
  return [
    datum.officeKind,
    datum.isUser ? 'user' : 'agent',
    characterImageKey(datum, index, 'standing'),
    workstationImageKey(datum, index),
    datum.status,
    datum.mood,
    agentName(datum.agent),
    agentRole(datum.agent),
  ].join('|');
}

function agentRole(agent: ConversationAgent) {
  const title = agent.title?.trim();
  if (title) return title;
  return agent.type?.trim() || '成员';
}

function officeDisplayRole(datum: AgentOfficeDatum) {
  if (datum.isUser) return datum.agent.description?.trim() || '老板';
  return agentRole(datum.agent);
}

function officeProjectName(workspacePath: string) {
  const cleaned = workspacePath.trim().replace(/[\\/]+$/, '');
  if (!cleaned) return '未命名项目';
  const parts = cleaned.split(/[\\/]+/);
  return parts.at(-1) || cleaned;
}

function officeTeamName(conversation: Conversation) {
  return conversation.team?.name?.trim() || conversation.team?.id || '未指定团队';
}

function officeTeamMeta(conversation: Conversation) {
  const agents = (conversation.participants || [])
    .map((agent) => agent.name?.trim() || agent.id)
    .filter(Boolean);
  return agents.length > 0 ? agents.join('、') : conversation.team?.description?.trim() || '暂无员工';
}

function groupConversationsByProject(conversations: Conversation[]) {
  const groups = new Map<string, { workspacePath: string; projectName: string; conversations: Conversation[] }>();
  conversations.forEach((conversation) => {
    const workspacePath = conversation.workspacePath || '';
    const projectName = officeProjectName(workspacePath);
    const groupKey = workspacePath.trim() || projectName;
    const group = groups.get(groupKey);
    if (group) {
      group.conversations.push(conversation);
      return;
    }
    groups.set(groupKey, {
      workspacePath,
      projectName,
      conversations: [conversation],
    });
  });
  return Array.from(groups.values()).map((group) => ({
    ...group,
    conversations: group.conversations.sort((a, b) => new Date(b.updatedAt).getTime() - new Date(a.updatedAt).getTime()),
  }));
}

function companyDirectoryContactKey(conversationId: string, agentId: string) {
  return `${conversationId}:${agentId}`;
}

function buildCompanyDirectoryGroups(conversations: Conversation[]) {
  const assistantContacts: CompanyDirectoryContact[] = [];
  const projectGroups = new Map<string, CompanyDirectoryGroup & { teamMap: Map<string, CompanyDirectoryTeam> }>();
  conversations.forEach((conversation) => {
    if (conversation.kind === 'company') {
      (conversation.participants || []).forEach((agent, index) => {
        assistantContacts.push({
          key: companyDirectoryContactKey(conversation.id, agent.id),
          conversationId: conversation.id,
          agent,
          appearance: agentAppearance(agent, index + 1),
          projectName: '董事长办公室',
          teamName: '董事长办公室',
          isAssistant: true,
          isLeader: false,
        });
      });
      return;
    }
    const projectName = officeProjectName(conversation.workspacePath);
    const groupKey = conversation.workspacePath?.trim() || projectName;
    const teamName = officeTeamName(conversation);
    const group = projectGroups.get(groupKey) || {
      key: groupKey,
      label: projectName,
      detail: conversation.workspacePath || projectName,
      teams: [],
      teamMap: new Map<string, CompanyDirectoryTeam>(),
    };
    const teamKey = `${groupKey}:${conversation.id}`;
    const team = group.teamMap.get(teamKey) || {
      key: teamKey,
      label: teamName,
      contacts: [],
    };
    (conversation.participants || []).forEach((agent, index) => {
      team.contacts.push({
        key: companyDirectoryContactKey(conversation.id, agent.id),
        conversationId: conversation.id,
        agent,
        appearance: agentAppearance(agent, index + 1),
        projectName,
        teamName,
        isAssistant: false,
        isLeader: Boolean(agent.isLeader),
      });
    });
    if (!group.teamMap.has(teamKey)) {
      group.teamMap.set(teamKey, team);
      group.teams.push(team);
    }
    projectGroups.set(groupKey, group);
  });
  const groups: CompanyDirectoryGroup[] = [];
  if (assistantContacts.length > 0) {
    groups.push({
      key: '__assistant__',
      label: '董事长办公室',
      detail: '董事长助理',
      teams: [{
        key: '__assistant__:office',
        label: '董事长办公室',
        contacts: assistantContacts,
      }],
    });
  }
  return [
    ...groups,
    ...Array.from(projectGroups.values()).map(({ teamMap: _teamMap, ...group }) => ({
      ...group,
      teams: group.teams
        .map((team) => ({
          ...team,
          contacts: team.contacts.sort((a, b) => Number(b.isLeader) - Number(a.isLeader) || agentName(a.agent).localeCompare(agentName(b.agent), 'zh-Hans-CN')),
        }))
        .sort((a, b) => a.label.localeCompare(b.label, 'zh-Hans-CN')),
    })),
  ];
}

function firstCompanyDirectoryContact(groups: CompanyDirectoryGroup[]) {
  for (const group of groups) {
    for (const team of group.teams) {
      if (team.contacts.length > 0) return team.contacts[0];
    }
  }
  return null;
}

function companyDirectoryGroupCount(group: CompanyDirectoryGroup) {
  return group.teams.reduce((total, team) => total + team.contacts.length, 0);
}

function companyDirectoryTotal(groups: CompanyDirectoryGroup[]) {
  return groups.reduce((total, group) => total + companyDirectoryGroupCount(group), 0);
}

function companyContactSpriteSrc(contact: CompanyDirectoryContact | null) {
  if (!contact) return WORKSTATION_ASSETS.empty;
  const appearance = contact.appearance;
  if (contact.isAssistant) {
    return CHARACTER_ASSETS[`${appearance}-standing`] || CHARACTER_ASSETS['style-01-standing'];
  }
  return WORKSTATION_ASSETS[`${appearance}-idle`] || WORKSTATION_ASSETS.empty;
}

function contactTokenText(agent: ConversationAgent, contextUsage: ContextUsage | null, agentContextUsage: Record<string, ContextUsage>) {
  const usage = agentContextUsage[agent.id];
  if (usage) {
    return `${usage.input + usage.output} tokens，剩余 ${Math.round(usage.tokensLeftPercent)}%`;
  }
  if (contextUsage) {
    return `暂无个人统计，会话 ${contextUsage.input + contextUsage.output} tokens，剩余 ${Math.round(contextUsage.tokensLeftPercent)}%`;
  }
  return '暂无个人 token 统计';
}

function contactActivityCount(agent: ConversationAgent, items: TimelineItem[]) {
  return items.filter((item) => itemAgentId(item) === agent.id).length;
}

function officeRelativeTime(value: string) {
  const timestamp = new Date(value).getTime();
  if (!Number.isFinite(timestamp)) return '';
  const diffMs = Math.max(0, Date.now() - timestamp);
  const minute = 60 * 1000;
  const hour = 60 * minute;
  const day = 24 * hour;
  if (diffMs < minute) return '刚刚';
  if (diffMs < hour) return `${Math.floor(diffMs / minute)} 分`;
  if (diffMs < day) return `${Math.floor(diffMs / hour)} 小时`;
  return `${Math.floor(diffMs / day)} 天`;
}

function agentName(agent: ConversationAgent) {
  return agent.name?.trim() || agent.id;
}

function slotFor(index: number) {
  const slot = DESK_SLOTS[index];
  if (slot) return slot;
  return DESK_SLOTS[index % DESK_SLOTS.length];
}

function addRect(scene: Phaser.Scene, parent: Phaser.GameObjects.Container, x: number, y: number, width: number, height: number, color: number, stroke = 0x271d18) {
  const rect = scene.add.rectangle(x, y, width, height, color).setOrigin(0, 0);
  rect.setStrokeStyle(2, stroke, 0.42);
  parent.add(rect);
  return rect;
}

function addPixel(scene: Phaser.Scene, parent: Phaser.GameObjects.Container, x: number, y: number, width: number, height: number, color: number) {
  const rect = scene.add.rectangle(Math.round(x), Math.round(y), width, height, color).setOrigin(0, 0);
  parent.add(rect);
  return rect;
}

function addLabel(scene: Phaser.Scene, parent: Phaser.GameObjects.Container, value: string, x: number, y: number, size: number, color = '#1f252d') {
  const label = scene.add.text(x, y, value, {
    color,
    fontFamily: TEXT_FONT,
    fontSize: `${size}px`,
    fontStyle: '700',
    resolution: 2,
  });
  label.setOrigin(0, 0);
  parent.add(label);
  return label;
}

function setExpandedHitArea(
  target: Phaser.GameObjects.Container,
  width: number,
  height: number,
  paddingX: number,
  paddingY: number,
) {
  const hitWidth = width + paddingX * 2;
  const hitHeight = height + paddingY * 2;
  target.setSize(hitWidth, hitHeight);
  target.setInteractive(
    new Phaser.Geom.Rectangle(-paddingX, -paddingY, hitWidth, hitHeight),
    Phaser.Geom.Rectangle.Contains,
  );
  return { hitWidth, hitHeight };
}

class OfficeScene extends Phaser.Scene {
  private actors: AgentActor[] = [];
  private agentData: AgentOfficeDatum[] = [];
  private officeKind: 'team' | 'company' = 'team';
  private background?: Phaser.GameObjects.Image;
  private chairmanDesk?: Phaser.GameObjects.Container;
  private taskBoard?: {
    root: Phaser.GameObjects.Container;
    notes: Phaser.GameObjects.Rectangle[];
  };
  private emptyHint?: Phaser.GameObjects.Container;
  private layout: OfficeLayout = {};
  private amenityLayout: OfficeAmenityLayout = [];
  private amenityObjects = new Map<string, Phaser.GameObjects.Container>();
  private mailEvents: MailEvent[] = [];
  private playedMailEventIds = new Set<string>();
  private selectedAgentId = '';
  private onSelectAgent: (agentId: string) => void = () => undefined;
  private onInspectAgent: (agentId: string | null) => void = () => undefined;
  private onHoverAgent: (agentId: string | null) => void = () => undefined;
  private onReady: () => void = () => undefined;
  private onOpenTaskBoard: () => void = () => undefined;
  private onAgentMove: (agentId: string, position: OfficePosition) => void = () => undefined;
  private worldRoot?: Phaser.GameObjects.Container;
  private draggedActor: AgentActor | null = null;
  private deskSlotGuides?: Phaser.GameObjects.Container;
  private reservedDeskSlots = new Set<string>();
  private cursorKeys?: Phaser.Types.Input.Keyboard.CursorKeys;
  private userKeyboardMoving = false;

  constructor(payload?: Partial<OfficeScenePayload>) {
    super('OfficeScene');
    this.applyPayload(payload);
  }

  init(payload?: Partial<OfficeScenePayload>) {
    this.applyPayload(payload);
  }

  private applyPayload(payload?: Partial<OfficeScenePayload>) {
    if (!payload) return;
    this.agentData = payload.data ?? this.agentData;
    this.officeKind = payload.officeKind ?? this.officeKind;
    this.selectedAgentId = payload.selectedAgentId ?? this.selectedAgentId;
    this.layout = payload.layout ?? this.layout;
    this.amenityLayout = payload.amenityLayout ?? this.amenityLayout;
    this.mailEvents = payload.mailEvents ?? this.mailEvents;
    this.onReady = payload.onReady ?? this.onReady;
    this.onSelectAgent = payload.onSelectAgent ?? this.onSelectAgent;
    this.onInspectAgent = payload.onInspectAgent ?? this.onInspectAgent;
    this.onHoverAgent = payload.onHoverAgent ?? this.onHoverAgent;
    this.onOpenTaskBoard = payload.onOpenTaskBoard ?? this.onOpenTaskBoard;
    this.onAgentMove = payload.onAgentMove ?? this.onAgentMove;
  }

  preload() {
    this.load.image('office-background', OFFICE_BACKGROUND_SRC);
    this.load.image('chairman-office-background', CHAIRMAN_OFFICE_BACKGROUND_SRC);
    this.load.image('chairman-boss-desk', CHAIRMAN_BOSS_DESK_SRC);
    Object.entries(WORKSTATION_ASSETS).forEach(([key, path]) => {
      this.load.image(`workstation-${key}`, path);
    });
    Object.entries(CHARACTER_ASSETS).forEach(([key, path]) => {
      this.load.image(`character-${key}`, path);
    });
    Object.entries(AMENITY_ASSETS).forEach(([key, path]) => {
      this.load.image(`amenity-${key}`, path);
    });
  }

  create() {
    this.cameras.main.setBackgroundColor('#12161d');
    this.scale.off('resize', this.scaleWorld, this);
    this.worldRoot = this.add.container(0, 0);
    const background = this.add.image(0, 0, this.backgroundKey()).setOrigin(0, 0);
    this.background = background;
    background.setDisplaySize(SCENE_WIDTH, SCENE_HEIGHT);
    background.setInteractive(new Phaser.Geom.Rectangle(0, 0, SCENE_WIDTH, SCENE_HEIGHT), Phaser.Geom.Rectangle.Contains);
    background.on('pointerdown', () => {
      this.onInspectAgent(null);
      this.onHoverAgent(null);
    });
    this.worldRoot.add(background);
    this.cursorKeys = this.input.keyboard?.createCursorKeys();
    this.syncChairmanFurniture();
    this.syncTaskBoard();
    this.syncAmenities();
    this.reservedDeskSlots.clear();
    this.actors = this.agentData.map((datum, index) => this.createAgent(datum, index));
    this.reservedDeskSlots.clear();
    this.rememberExistingMailEvents();
    this.scaleWorld();
    this.scale.on('resize', this.scaleWorld, this);
    window.requestAnimationFrame(() => this.onReady());
  }

  shutdown() {
    this.cursorKeys = undefined;
  }

  update(time: number, delta: number) {
    if (this.taskBoard) {
      this.taskBoard.notes.forEach((note, index) => {
        note.y = [34, 56, 78][index] + Math.round(Math.sin(time / 360 + index) * 1.5);
        note.alpha = 0.82 + Math.sin(time / 420 + index) * 0.12;
      });
    }
    this.updateOfficeUserKeyboard(delta);
    this.actors.forEach((actor, index) => {
      if (actor.dragging) return;
      this.updateActorMotion(actor, time);
      this.updateActorIdleAction(actor, time);
      const characterPose = this.actorCharacterPose(actor);
      this.applyActorCharacterPose(actor, characterPose);
      actor.effectPixels.forEach((pixel, pixelIndex) => {
        pixel.y = -18 - ((Math.floor(time / 140) + pixelIndex * 7) % 30);
        pixel.alpha = 0.25 + Math.sin(time / 120 + pixelIndex) * 0.35;
      });
      actor.effectMarks.forEach((mark, markIndex) => {
        mark.y = -112 + Math.round(Math.sin(time / 220 + markIndex) * 5);
        mark.alpha = 0.72 + Math.sin(time / 260 + markIndex) * 0.22;
      });
      if (actor.statusMark) {
        actor.statusMark.y = -106 + Math.round(Math.sin(time / 180 + index) * 4);
      }
      actor.sprite.y = actor.motionMode === 'at-desk'
        ? 6
        : 6 + (characterPose === 'walking' ? Math.round(Math.sin(time / 110 + actor.phase) * 2) : 0);
      this.applyActorDepth(actor);
    });
    this.sortWorldByDepth();
  }

  refresh(payload: Partial<OfficeScenePayload>) {
    this.applyPayload(payload);
    if (!this.worldRoot) return;
    this.background?.setTexture(this.backgroundKey());
    this.background?.setDisplaySize(SCENE_WIDTH, SCENE_HEIGHT);
    this.syncChairmanFurniture();
    this.syncTaskBoard();
    this.syncAmenities();
    this.syncActors();
    this.playNewMailEvents();
  }

  private backgroundKey() {
    return this.officeKind === 'company' ? 'chairman-office-background' : 'office-background';
  }

  private syncChairmanFurniture() {
    if (!this.worldRoot) return;
    this.chairmanDesk?.destroy();
    this.chairmanDesk = undefined;
    if (this.officeKind !== 'company') {
      return;
    }
    const position = clampOfficePosition(this.layout[CHAIRMAN_BOSS_DESK_ID] ?? COMPANY_BOSS_DESK_POSITION, true);
    const desk = this.add.container(position.x, position.y);
    const sprite = this.add.image(0, 0, 'chairman-boss-desk');
    sprite.setOrigin(0.5, 0.72);
    sprite.setDisplaySize(CHAIRMAN_BOSS_DESK_WIDTH, CHAIRMAN_BOSS_DESK_HEIGHT);
    desk.add(sprite);
    desk.setSize(CHAIRMAN_BOSS_DESK_HIT_WIDTH, CHAIRMAN_BOSS_DESK_HIT_HEIGHT);
    desk.setInteractive(
      new Phaser.Geom.Rectangle(
        -CHAIRMAN_BOSS_DESK_HIT_WIDTH / 2,
        -64,
        CHAIRMAN_BOSS_DESK_HIT_WIDTH,
        CHAIRMAN_BOSS_DESK_HIT_HEIGHT,
      ),
      Phaser.Geom.Rectangle.Contains,
    );
    desk.setDepth(ACTOR_DEPTH_BASE + position.y + 20);
    this.input.setDraggable(desk);
    let moved = false;
    let downX = position.x;
    let downY = position.y;
    desk.on('pointerdown', (_pointer: Phaser.Input.Pointer, _localX: number, _localY: number, event: Phaser.Types.Input.EventData) => {
      event.stopPropagation();
      moved = false;
      downX = desk.x;
      downY = desk.y;
      this.onInspectAgent(null);
    });
    desk.on('pointerover', () => {
      this.tweens.add({ targets: desk, scaleX: 1.018, scaleY: 1.018, duration: 110, ease: 'Quad.easeOut' });
    });
    desk.on('pointerout', () => {
      if (moved) return;
      this.tweens.add({ targets: desk, scaleX: 1, scaleY: 1, duration: 110, ease: 'Quad.easeOut' });
    });
    desk.on('dragstart', () => {
      moved = false;
      desk.setDepth(ACTOR_DRAG_DEPTH);
      this.tweens.killTweensOf(desk);
      desk.setScale(1.025);
    });
    desk.on('drag', (pointer: Phaser.Input.Pointer) => {
      const world = this.toWorldPosition(pointer.x, pointer.y);
      const next = clampOfficePosition(world, true);
      desk.x = next.x;
      desk.y = next.y;
      desk.setDepth(ACTOR_DEPTH_BASE + next.y + 20);
      moved = moved || Math.abs(desk.x - downX) > 4 || Math.abs(desk.y - downY) > 4;
    });
    desk.on('dragend', () => {
      const next = clampOfficePosition({ x: desk.x, y: desk.y }, true);
      desk.x = next.x;
      desk.y = next.y;
      desk.setDepth(ACTOR_DEPTH_BASE + next.y + 20);
      this.tweens.add({ targets: desk, scaleX: 1, scaleY: 1, duration: 110, ease: 'Quad.easeOut' });
      if (moved) {
        this.onAgentMove(CHAIRMAN_BOSS_DESK_ID, next);
      }
    });
    this.worldRoot.add(desk);
    this.chairmanDesk = desk;
  }

  private syncTaskBoard() {
    if (this.officeKind === 'company') {
      this.clearTaskBoard();
      return;
    }
    if (!this.taskBoard) {
      this.createTaskBoard();
    }
  }

  commandActorReturnToDesk(agentId: string) {
    const actor = this.actors.find((item) => item.datum.agent.id === agentId);
    if (!actor) return;
    this.clearActorIdleAction(actor);
    this.returnActorToDesk(actor, true);
  }

  commandActorTakeBreak(agentId: string) {
    const actor = this.actors.find((item) => item.datum.agent.id === agentId);
    if (!actor || actor.dragging) return;
    const target = this.pickAmenityTarget(actor, 'break', true);
    if (!target) {
      this.showActorSelfTalk(actor, '还没有休息设备');
      return;
    }
    this.sendActorToAmenity(actor, target);
  }

  private scaleWorld = () => {
    if (!this.worldRoot) return;
    const scale = Math.min(this.scale.width / SCENE_WIDTH, this.scale.height / SCENE_HEIGHT);
    this.worldRoot.setScale(scale);
    this.worldRoot.x = Math.floor((this.scale.width - SCENE_WIDTH * scale) / 2);
    this.worldRoot.y = Math.floor((this.scale.height - SCENE_HEIGHT * scale) / 2);
  };

  private drawEmptyTeamHint() {
    this.clearEmptyTeamHint();
  }

  private clearEmptyTeamHint() {
    this.emptyHint?.destroy();
    this.emptyHint = undefined;
  }

  private syncActors() {
    if (!this.worldRoot) return;
    if (this.agentData.length === 0) {
      this.actors.forEach((actor) => {
        this.destroyActor(actor);
      });
      this.actors = [];
      this.drawEmptyTeamHint();
      return;
    }
    this.clearEmptyTeamHint();
    this.reservedDeskSlots.clear();
    const existingById = new Map(this.actors.map((actor) => [actor.datum.agent.id, actor]));
    const nextActors: AgentActor[] = [];
    this.agentData.forEach((datum, index) => {
      const existing = existingById.get(datum.agent.id);
      const nextVisualKey = actorVisualKey(datum, index);
      if (existing && existing.visualKey === nextVisualKey) {
        existing.datum = datum;
        existing.homePosition = this.homePositionForDatum(datum, index, this.layout[datum.agent.id] ?? existing.homePosition);
        existing.deskRoot.x = existing.homePosition.x;
        existing.deskRoot.y = existing.homePosition.y;
        if (actorHasTeamWorkstation(datum)) {
          this.reservedDeskSlots.add(`${existing.homePosition.x}:${existing.homePosition.y}`);
        }
        const nextPosition = clampOfficePosition({ x: existing.root.x, y: existing.root.y }, datum.isUser);
        existing.root.x = nextPosition.x;
        existing.root.y = nextPosition.y;
        existing.baseY = nextPosition.y;
        this.applyDeskPosture(existing, index);
        this.applyActorDepth(existing);
        this.alignActorMotionToStatus(existing, true);
        nextActors.push(existing);
        existingById.delete(datum.agent.id);
        return;
      }
      const changingOfficeKind = Boolean(existing && existing.datum.officeKind !== datum.officeKind);
      const preservedHome = changingOfficeKind ? this.layout[datum.agent.id] : existing?.homePosition ?? this.layout[datum.agent.id];
      const preservedCurrent = existing && !changingOfficeKind && datum.officeKind !== 'company'
        ? { x: existing.root.x, y: existing.root.y }
        : undefined;
      if (existing) {
        this.destroyActor(existing);
      }
      const nextActor = this.createAgent(datum, index, {
        currentPosition: preservedCurrent,
        homePosition: preservedHome,
      }, !existing);
      this.alignActorMotionToStatus(nextActor, true);
      nextActors.push(nextActor);
      existingById.delete(datum.agent.id);
    });
    existingById.forEach((actor) => {
      this.destroyActor(actor);
    });
    this.actors = nextActors;
    this.reservedDeskSlots.clear();
  }

  private destroyActor(actor: AgentActor) {
    this.stopActorMotion(actor);
    this.clearActorIdleAction(actor);
    actor.root.destroy();
    actor.deskRoot.destroy();
  }

  private drawDashedRect(parent: Phaser.GameObjects.Container, x: number, y: number, width: number, height: number, color: number, alpha: number) {
    const dash = 14;
    const gap = 8;
    const graphics = this.add.graphics();
    graphics.lineStyle(3, color, alpha);
    for (let offset = 0; offset < width; offset += dash + gap) {
      graphics.lineBetween(x + offset, y, Math.min(x + offset + dash, x + width), y);
      graphics.lineBetween(x + offset, y + height, Math.min(x + offset + dash, x + width), y + height);
    }
    for (let offset = 0; offset < height; offset += dash + gap) {
      graphics.lineBetween(x, y + offset, x, Math.min(y + offset + dash, y + height));
      graphics.lineBetween(x + width, y + offset, x + width, Math.min(y + offset + dash, y + height));
    }
    parent.add(graphics);
    return graphics;
  }

  private showDeskSlotGuides(agentId: string) {
    if (!this.worldRoot) return;
    this.clearDeskSlotGuides();
    const root = this.add.container(0, 0);
    root.setDepth(DESK_SLOT_GUIDE_DEPTH);
    const occupiedSlots = new Set(
      this.actors
        .filter((actor) => actor.datum.agent.id !== agentId)
        .map((actor) => `${actor.homePosition.x}:${actor.homePosition.y}`),
    );
    DESK_SLOTS.forEach((slot) => {
      const occupied = occupiedSlots.has(`${slot.x}:${slot.y}`);
      const color = occupied ? 0xc05a4a : 0x6aa56a;
      const alpha = occupied ? 0.22 : 0.68;
      this.drawDashedRect(root, slot.x - DESK_SLOT_WIDTH / 2, slot.y - DESK_SLOT_HEIGHT / 2, DESK_SLOT_WIDTH, DESK_SLOT_HEIGHT, color, alpha);
    });
    this.worldRoot.add(root);
    this.deskSlotGuides = root;
  }

  private clearDeskSlotGuides() {
    this.deskSlotGuides?.destroy();
    this.deskSlotGuides = undefined;
  }

  private nextStrollTime(extraDelay = 0) {
    return this.time.now + Phaser.Math.Between(STROLL_MIN_DELAY, STROLL_MAX_DELAY) + extraDelay;
  }

  private nextIdleActionTime(extraDelay = 0) {
    return this.time.now + Phaser.Math.Between(IDLE_ACTION_MIN_DELAY, IDLE_ACTION_MAX_DELAY) + extraDelay;
  }

  private stopActorMotion(actor: AgentActor) {
    actor.motionTween?.stop();
    actor.motionTween = undefined;
    actor.targetAmenity = undefined;
  }

  private actorIndex(actor: AgentActor) {
    const index = this.agentData.findIndex((datum) => datum.agent.id === actor.datum.agent.id);
    return index >= 0 ? index : 0;
  }

  private homePositionForDatum(datum: AgentOfficeDatum, index: number, savedPosition?: OfficePosition) {
    if (datum.officeKind === 'company' && datum.isUser) {
      return clampOfficePosition(COMPANY_OWNER_POSITION, true);
    }
    if (datum.officeKind === 'company') {
      return clampOfficePosition(COMPANY_ASSISTANT_POSITION);
    }
    if (datum.isUser) {
      return clampOfficePosition(savedPosition ?? OFFICE_USER_PATROL_POSITION, true);
    }
    return this.nearestDeskSlot(savedPosition ?? slotFor(teamWorkstationIndex(this.agentData, index)), datum.agent.id, index);
  }

  private nearestDeskSlot(position: OfficePosition, agentId: string, fallbackIndex: number) {
    const occupiedSlots = new Set(
      this.actors
        .filter((actor) => actor.datum.agent.id !== agentId)
        .map((actor) => `${actor.homePosition.x}:${actor.homePosition.y}`),
    );
    this.reservedDeskSlots.forEach((slot) => occupiedSlots.add(slot));
    const sortedSlots = [...DESK_SLOTS].sort((left, right) => officeDistance(position, left) - officeDistance(position, right));
    return sortedSlots.find((slot) => !occupiedSlots.has(`${slot.x}:${slot.y}`)) ?? slotFor(fallbackIndex);
  }

  private deskSlotAtPosition(position: OfficePosition, agentId: string) {
    const occupiedSlots = new Set(
      this.actors
        .filter((actor) => actor.datum.agent.id !== agentId)
        .map((actor) => `${actor.homePosition.x}:${actor.homePosition.y}`),
    );
    return DESK_SLOTS.find((slot) => (
      !occupiedSlots.has(`${slot.x}:${slot.y}`)
      && Math.abs(position.x - slot.x) <= DESK_SLOT_WIDTH / 2
      && Math.abs(position.y - slot.y) <= DESK_SLOT_HEIGHT / 2
    )) ?? null;
  }

  private alignActorMotionToStatus(actor: AgentActor, urgentReturn: boolean) {
    if (actor.datum.isUser && actor.datum.officeKind !== 'company' && actor.datum.status === 'idle') {
      actor.motionMode = 'strolling';
      this.applyDeskPosture(actor, this.actorIndex(actor));
      return;
    }
    if (!canAgentStroll(actor.datum)) {
      if (actor.targetAmenity && (actor.motionMode === 'strolling' || actor.motionTween)) return;
      this.clearActorIdleAction(actor);
      this.returnActorToDesk(actor, urgentReturn || shouldReturnForStatus(actor.datum));
      return;
    }
    if (actor.motionMode === 'returning' || actor.motionTween) return;
    if (isSameOfficePosition({ x: actor.root.x, y: actor.root.y }, actor.homePosition)) {
      actor.motionMode = 'at-desk';
      actor.nextStrollAt = this.nextStrollTime(this.actorIndex(actor) * 4200);
    }
  }

  private updateActorMotion(actor: AgentActor, time: number) {
    if (actor.datum.isUser && actor.datum.status === 'idle') {
      if (actor.motionMode === 'strolling' || actor.motionMode === 'returning' || actor.motionTween) return;
      actor.motionMode = 'strolling';
      this.applyDeskPosture(actor, this.actorIndex(actor));
      return;
    }
    if (!canAgentStroll(actor.datum)) {
      if (shouldReturnForStatus(actor.datum)) {
        this.returnActorToDesk(actor, true);
      }
      return;
    }
    if (actor.motionMode === 'returning' || actor.motionTween || time < actor.nextStrollAt) return;
    if (this.autoStrollActiveCount() >= AUTO_STROLL_MAX_ACTIVE) {
      actor.nextStrollAt = this.nextStrollTime(Phaser.Math.Between(3000, 9000));
      return;
    }
    this.startActorStroll(actor);
  }

  private startActorStroll(actor: AgentActor) {
    if (!canAgentStroll(actor.datum) || actor.dragging) return;
    const target = this.pickStrollTarget(actor);
    this.sendActorToTarget(actor, target);
  }

  private autoStrollActiveCount() {
    return this.actors.filter((actor) => (
      !actor.datum.isUser
      && (actor.motionMode === 'strolling' || actor.motionMode === 'returning' || Boolean(actor.motionTween))
    )).length;
  }

  private sendActorToAmenity(actor: AgentActor, target: OfficeAmenityVisitTarget) {
    this.sendActorToTarget(actor, { position: target.position, amenity: target });
  }

  private faceActorTowardX(actor: AgentActor, targetX: number, currentX = actor.root.x) {
    actor.sprite.setFlipX(targetX > currentX);
  }

  private sendActorToTarget(actor: AgentActor, target: { position: OfficePosition; amenity?: OfficeAmenityVisitTarget }) {
    if (actor.dragging) return;
    const current = { x: actor.root.x, y: actor.root.y };
    const distance = officeDistance(current, target.position);
    if (distance < STROLL_MIN_DISTANCE) {
      if (target.amenity) {
        this.startAmenityVisit(actor, target.amenity);
      } else {
        actor.nextStrollAt = this.nextStrollTime();
      }
      return;
    }
    this.stopActorMotion(actor);
    actor.motionMode = 'strolling';
    actor.targetAmenity = target.amenity;
    this.applyDeskPosture(actor, this.actorIndex(actor));
    this.faceActorTowardX(actor, target.position.x, current.x);
    actor.motionTween = this.tweens.add({
      targets: actor.root,
      x: target.position.x,
      y: target.position.y,
      duration: Phaser.Math.Clamp((distance * 1000) / STROLL_SPEED, 900, 3200),
      ease: 'Sine.easeInOut',
      onUpdate: () => {
        actor.baseY = actor.root.y;
      },
      onComplete: () => {
        actor.root.x = target.position.x;
        actor.root.y = target.position.y;
        actor.baseY = target.position.y;
        actor.motionTween = undefined;
        actor.motionMode = 'strolling';
        actor.nextStrollAt = Number.POSITIVE_INFINITY;
        if (target.amenity) {
          this.startAmenityVisit(actor, target.amenity);
          return;
        }
        this.time.delayedCall(Phaser.Math.Between(STROLL_RETURN_PAUSE_MIN, STROLL_RETURN_PAUSE_MAX), () => {
          if (!this.actors.includes(actor) || actor.dragging || !canAgentStroll(actor.datum)) return;
          this.clearActorIdleAction(actor);
          this.returnActorToDesk(actor, false);
        });
      },
    });
  }

  private updateOfficeUserKeyboard(delta: number) {
    const keys = this.cursorKeys;
    if (!keys) return;
    if (isTextEditingElement(document.activeElement)) {
      this.userKeyboardMoving = false;
      return;
    }
    const actor = this.actors.find((item) => item.datum.isUser);
    if (!actor || actor.dragging) return;
    const inputX = (keys.left.isDown ? -1 : 0) + (keys.right.isDown ? 1 : 0);
    const inputY = (keys.up.isDown ? -1 : 0) + (keys.down.isDown ? 1 : 0);
    if (inputX === 0 && inputY === 0) {
      if (this.userKeyboardMoving) {
        this.userKeyboardMoving = false;
      }
      return;
    }
    this.userKeyboardMoving = true;
    this.stopActorMotion(actor);
    this.clearActorIdleAction(actor);
    const current = { x: actor.root.x, y: actor.root.y };
    const length = Math.hypot(inputX, inputY) || 1;
    const step = USER_CONTROL_SPEED * (delta / 1000);
    const target = clampOfficePosition({
      x: current.x + (inputX / length) * step,
      y: current.y + (inputY / length) * step,
    }, true);
    if (isSameOfficePosition(current, target, 0)) return;
    actor.motionMode = 'strolling';
    this.applyDeskPosture(actor, this.actorIndex(actor));
    this.faceActorTowardX(actor, target.x, current.x);
    actor.root.x = target.x;
    actor.root.y = target.y;
    actor.baseY = target.y;
    actor.nextStrollAt = Number.POSITIVE_INFINITY;
    this.applyActorDepth(actor);
  }

  private pickStrollTarget(actor: AgentActor): { position: OfficePosition; amenity?: OfficeAmenityVisitTarget } {
    const current = { x: actor.root.x, y: actor.root.y };
    const amenity = this.pickAmenityTarget(actor);
    if (amenity) {
      return { position: amenity.position, amenity };
    }
    const candidates = WALK_SPOTS.filter((spot) => (
      officeDistance(current, spot) >= STROLL_MIN_DISTANCE
      && officeDistance(actor.homePosition, spot) >= STROLL_MIN_DISTANCE
    ));
    return {
      position: Phaser.Utils.Array.GetRandom(candidates.length > 0 ? candidates : WALK_SPOTS) ?? actor.homePosition,
    };
  }

  private pickAmenityTarget(actor: AgentActor, category?: OfficeAmenityCategory, force = false): OfficeAmenityVisitTarget | undefined {
    const placedTargets = this.amenityLayout.flatMap((amenity) => {
      const catalog = officeAmenityCatalog(amenity.catalogId);
      if (!catalog) return [];
      if (category && catalog.category !== category) return [];
      return [{ amenity, catalog, position: amenityVisitPosition(amenity, catalog) }];
    });
    if (placedTargets.length === 0) return undefined;
    if (!force && Phaser.Math.Between(0, 100) >= AUTO_AMENITY_VISIT_CHANCE) return undefined;
    const preferred = placedTargets.filter((target) => target.catalog.preferredMoods.includes(actor.datum.mood));
    const pool = preferred.length > 0 ? preferred : placedTargets;
    const candidates = pool.filter((target) => (
      officeDistance({ x: actor.root.x, y: actor.root.y }, target.position) >= STROLL_MIN_DISTANCE
      && officeDistance(actor.homePosition, target.position) >= STROLL_MIN_DISTANCE
    ));
    return Phaser.Utils.Array.GetRandom(candidates.length > 0 ? candidates : pool);
  }

  private returnActorToDesk(actor: AgentActor, urgent: boolean) {
    if (actor.dragging) return;
    actor.targetAmenity = undefined;
    const current = { x: actor.root.x, y: actor.root.y };
    if (urgent && actorUsesSeatedWorkstation(actor.datum)) {
      this.stopActorMotion(actor);
      actor.root.x = actor.homePosition.x;
      actor.root.y = actor.homePosition.y;
      actor.deskRoot.x = actor.homePosition.x;
      actor.deskRoot.y = actor.homePosition.y;
      actor.baseY = actor.homePosition.y;
      actor.motionMode = 'at-desk';
      actor.sprite.setFlipX(false);
      actor.nextStrollAt = this.nextStrollTime();
      this.applyDeskPosture(actor, this.actorIndex(actor));
      this.applyActorDepth(actor);
      return;
    }
    if (isSameOfficePosition(current, actor.homePosition)) {
      this.stopActorMotion(actor);
      actor.root.x = actor.homePosition.x;
      actor.root.y = actor.homePosition.y;
      actor.deskRoot.x = actor.homePosition.x;
      actor.deskRoot.y = actor.homePosition.y;
      actor.baseY = actor.homePosition.y;
      actor.motionMode = 'at-desk';
      actor.sprite.setFlipX(false);
      actor.nextStrollAt = this.nextStrollTime();
      this.applyDeskPosture(actor, this.actorIndex(actor));
      this.applyActorDepth(actor);
      return;
    }
    if (actor.motionMode === 'returning' && actor.motionTween) return;
    this.stopActorMotion(actor);
    const distance = officeDistance(current, actor.homePosition);
    const speed = urgent ? RETURN_SPEED : STROLL_SPEED * 1.25;
    actor.motionMode = 'returning';
    this.applyDeskPosture(actor, this.actorIndex(actor));
    this.faceActorTowardX(actor, actor.homePosition.x, current.x);
    actor.motionTween = this.tweens.add({
      targets: actor.root,
      x: actor.homePosition.x,
      y: actor.homePosition.y,
      duration: Phaser.Math.Clamp((distance * 1000) / speed, urgent ? 180 : 520, urgent ? 780 : 1800),
      ease: urgent ? 'Quad.easeOut' : 'Sine.easeInOut',
      onUpdate: () => {
        actor.baseY = actor.root.y;
      },
      onComplete: () => {
        actor.root.x = actor.homePosition.x;
        actor.root.y = actor.homePosition.y;
        actor.deskRoot.x = actor.homePosition.x;
        actor.deskRoot.y = actor.homePosition.y;
        actor.baseY = actor.homePosition.y;
        actor.motionTween = undefined;
        actor.motionMode = 'at-desk';
        actor.sprite.setFlipX(false);
        actor.nextStrollAt = this.nextStrollTime();
        this.applyDeskPosture(actor, this.actorIndex(actor));
        this.applyActorDepth(actor);
      },
    });
  }

  private updateActorIdleAction(actor: AgentActor, time: number) {
    if (!canAgentIdleAct(actor.datum) || actor.motionMode === 'returning' || actor.dragging) {
      this.clearActorIdleAction(actor);
      actor.nextActionAt = this.nextIdleActionTime();
      return;
    }
    if (actor.actionMode && time < actor.actionUntil) return;
    if (actor.actionMode) {
      this.clearActorIdleAction(actor);
    }
    if (time < actor.nextActionAt) return;
    this.startActorIdleAction(actor);
  }

  private startActorIdleAction(actor: AgentActor) {
    const action = this.pickIdleAction(actor);
    actor.actionMode = action;
    actor.actionUntil = this.time.now + IDLE_ACTION_DURATION;
    actor.nextActionAt = this.time.now + IDLE_ACTION_DURATION + Phaser.Math.Between(IDLE_ACTION_MIN_DELAY, IDLE_ACTION_MAX_DELAY);
    if (action === 'self-talk') {
      this.showActorSelfTalk(actor);
    } else if (action === 'sip-coffee') {
      this.playSipCoffeeAction(actor);
    } else if (action === 'stretch') {
      this.playStretchAction(actor);
    } else if (action === 'look-around') {
      this.playLookAroundAction(actor);
    } else if (action === 'check-notes') {
      this.playCheckNotesAction(actor);
    } else {
      this.playKeyboardTapAction(actor);
    }
  }

  private pickIdleAction(actor: AgentActor): IdleAction {
    const actions = actor.motionMode === 'strolling' ? WALKING_ACTIONS : IDLE_ACTIONS;
    if (actor.datum.mood === '喝咖啡' && actor.motionMode === 'at-desk' && Phaser.Math.Between(0, 100) < 44) {
      return 'sip-coffee';
    }
    if (actor.datum.mood === '思考中' && Phaser.Math.Between(0, 100) < 14) {
      return 'self-talk';
    }
    return actions[Phaser.Math.Between(0, actions.length - 1)];
  }

  private clearActorIdleAction(actor: AgentActor) {
    actor.actionTweens.forEach((tween) => tween.stop());
    actor.actionTweens = [];
    actor.actionRoot?.destroy();
    actor.actionBubble?.destroy();
    actor.actionRoot = undefined;
    actor.actionBubble = undefined;
    actor.actionMode = undefined;
    actor.actionUntil = 0;
    actor.sprite.setAngle(0);
    actor.sprite.setScale(CHARACTER_SPRITE_SCALE);
    actor.sprite.setAlpha(1);
  }

  private applyDeskPosture(actor: AgentActor, index: number) {
    if (actor.datum.isUser || actor.datum.officeKind === 'company') {
      actor.deskSprite.setVisible(false);
      actor.sprite.setVisible(true);
      this.applyActorCharacterPose(actor, this.actorCharacterPose(actor));
      return;
    }
    const seated = !actor.dragging && (actor.motionMode === 'at-desk' || (actor.motionMode !== 'strolling' && actorUsesSeatedWorkstation(actor.datum)));
    const keepDeskLook = seated || actor.dragging;
    const deskKey = keepDeskLook ? workstationImageKey(actor.datum, index) : 'workstation-empty';
    const deskScale = keepDeskLook ? CHARACTER_SPRITE_SCALE : DESK_SPRITE_SCALE;
    actor.deskSprite.setTexture(deskKey);
    actor.deskSprite.setOrigin(0.5, 0.68);
    actor.deskSprite.setScale(deskScale);
    actor.deskSprite.y = keepDeskLook ? 6 : 10;
    actor.deskSprite.setVisible(true);
    actor.sprite.setVisible(!keepDeskLook);
    if (keepDeskLook) {
      actor.root.x = actor.deskRoot.x;
      actor.root.y = actor.deskRoot.y;
      actor.baseY = actor.deskRoot.y;
    }
    this.applyActorCharacterPose(actor, this.actorCharacterPose(actor));
  }

  private actorCharacterPose(actor: AgentActor): CharacterPose {
    if (actor.motionTween || (actor.datum.isUser && this.userKeyboardMoving)) return 'walking';
    return 'standing';
  }

  private applyActorCharacterPose(actor: AgentActor, pose: CharacterPose) {
    actor.sprite.setTexture(characterImageKey(actor.datum, this.actorIndex(actor), pose));
  }

  private applyActorDepth(actor: AgentActor, forcedDepth?: number) {
    const deskDepth = forcedDepth ?? ACTOR_DEPTH_BASE + Math.round(actor.deskRoot.y);
    const actorDepth = forcedDepth ?? ACTOR_DEPTH_BASE + Math.round(this.actorDepthY(actor));
    actor.deskRoot.setDepth(deskDepth);
    actor.root.setDepth(actorDepth + ACTOR_LABEL_DEPTH_OFFSET);
  }

  private sortWorldByDepth() {
    this.worldRoot?.sort('depth');
  }

  private actorDepthY(actor: AgentActor) {
    return actor.sprite.visible ? actor.root.y + CHARACTER_FOOT_DEPTH_OFFSET : actor.root.y;
  }

  private trackActorActionTween(actor: AgentActor, tween: Phaser.Tweens.Tween) {
    actor.actionTweens.push(tween);
    return tween;
  }

  private showActorSelfTalk(actor: AgentActor, text: string = this.pickSelfTalkLine(actor)) {
    const bubble = this.drawAmbientBubble(actor, text);
    actor.actionBubble = bubble;
    this.trackActorActionTween(actor, this.tweens.add({
      targets: bubble,
      alpha: { from: 0, to: 1 },
      y: bubble.y - 6,
      duration: 170,
      ease: 'Quad.easeOut',
    }));
    this.trackActorActionTween(actor, this.tweens.add({
      targets: bubble,
      alpha: 0,
      delay: IDLE_ACTION_DURATION - 360,
      duration: 260,
      ease: 'Quad.easeIn',
    }));
  }

  private maybeShowActorActionText(actor: AgentActor, text: string) {
    if (Phaser.Math.Between(0, 100) >= IDLE_ACTION_TEXT_CHANCE) return;
    this.showActorSelfTalk(actor, text);
  }

  private pickSelfTalkLine(actor: AgentActor) {
    const seed = `${actor.datum.agent.id}:${actor.datum.activityCount}:${Math.floor(this.time.now / 1000)}`;
    let hash = 0;
    for (let index = 0; index < seed.length; index += 1) {
      hash = (hash * 33 + seed.charCodeAt(index)) >>> 0;
    }
    return SELF_TALK_LINES[hash % SELF_TALK_LINES.length];
  }

  private drawAmbientBubble(actor: AgentActor, value: string) {
    const text = fitBubbleText(value, 13);
    const width = Phaser.Math.Clamp(text.length * 14 + 30, 116, 218);
    const bubble = this.add.container(-128, -190);
    addRect(this, bubble, 0, 0, width, 42, 0xfffbf2, 0x665f58);
    addRect(this, bubble, 70, 36, 14, 12, 0xfffbf2, 0x665f58);
    addLabel(this, bubble, text, 15, 12, 13, '#252833');
    bubble.setAlpha(0);
    actor.root.add(bubble);
    return bubble;
  }

  private createActionRoot(actor: AgentActor) {
    const root = this.add.container(0, 0);
    actor.root.add(root);
    actor.actionRoot = root;
    return root;
  }

  private playSipCoffeeAction(actor: AgentActor) {
    this.maybeShowActorActionText(actor, '咖啡还热着');
    const root = this.createActionRoot(actor);
    const steam = [
      addPixel(this, root, 38, -54, 5, 7, 0xf7f0df),
      addPixel(this, root, 48, -60, 4, 8, 0xe9ddc7),
      addPixel(this, root, 58, -55, 5, 6, 0xf7f0df),
    ];
    steam.forEach((pixel, index) => {
      pixel.setAlpha(0.22);
      this.trackActorActionTween(actor, this.tweens.add({
        targets: pixel,
        y: pixel.y - 30,
        alpha: 0.82,
        delay: index * 120,
        duration: 620,
        yoyo: true,
        repeat: 2,
        ease: 'Sine.easeInOut',
      }));
    });
    this.trackActorActionTween(actor, this.tweens.add({
      targets: actor.sprite,
      y: actor.sprite.y - 3,
      duration: 180,
      yoyo: true,
      repeat: 3,
      ease: 'Sine.easeInOut',
    }));
  }

  private playStretchAction(actor: AgentActor) {
    this.maybeShowActorActionText(actor, '伸个懒腰');
    this.trackActorActionTween(actor, this.tweens.add({
      targets: actor.sprite,
      scaleX: CHARACTER_SPRITE_SCALE - 0.02,
      scaleY: CHARACTER_SPRITE_SCALE + 0.03,
      y: actor.sprite.y - 8,
      duration: 360,
      yoyo: true,
      repeat: 1,
      ease: 'Sine.easeInOut',
    }));
  }

  private playLookAroundAction(actor: AgentActor) {
    if (Phaser.Math.Between(0, 1) === 1) {
      actor.sprite.toggleFlipX();
    }
    this.maybeShowActorActionText(actor, '刚才谁路过？');
    this.trackActorActionTween(actor, this.tweens.add({
      targets: actor.sprite,
      angle: { from: -2, to: 2 },
      duration: 180,
      yoyo: true,
      repeat: 5,
      ease: 'Sine.easeInOut',
    }));
  }

  private playCheckNotesAction(actor: AgentActor) {
    this.maybeShowActorActionText(actor, '清单再过一遍');
    const root = this.createActionRoot(actor);
    const note = addRect(this, root, -72, -42, 34, 40, 0xffd66d, 0x8f6a22);
    addPixel(this, root, -64, -31, 18, 3, 0x8f6a22);
    addPixel(this, root, -64, -20, 22, 3, 0x8f6a22);
    addPixel(this, root, -64, -9, 14, 3, 0x8f6a22);
    note.setAlpha(0.86);
    root.setAlpha(0);
    this.trackActorActionTween(actor, this.tweens.add({
      targets: root,
      alpha: 1,
      x: 6,
      duration: 220,
      yoyo: true,
      hold: 1200,
      ease: 'Quad.easeOut',
    }));
  }

  private playKeyboardTapAction(actor: AgentActor) {
    this.maybeShowActorActionText(actor, '这个点记下来');
    const root = this.createActionRoot(actor);
    const keys = [
      addPixel(this, root, -22, -16, 6, 5, 0xfff3c4),
      addPixel(this, root, -9, -18, 6, 5, 0xffd66d),
      addPixel(this, root, 4, -16, 6, 5, 0xfff3c4),
      addPixel(this, root, 17, -18, 6, 5, 0xffd66d),
    ];
    keys.forEach((key, index) => {
      key.setAlpha(0.2);
      this.trackActorActionTween(actor, this.tweens.add({
        targets: key,
        alpha: 0.95,
        y: key.y - 4,
        delay: index * 80,
        duration: 120,
        yoyo: true,
        repeat: 8,
        ease: 'Linear',
      }));
    });
  }

  private startAmenityVisit(actor: AgentActor, target: OfficeAmenityVisitTarget) {
    if (!this.actors.includes(actor) || actor.dragging) return;
    this.clearActorIdleAction(actor);
    actor.actionMode = 'use-amenity';
    actor.actionUntil = this.time.now + IDLE_ACTION_DURATION + 900;
    actor.nextActionAt = actor.actionUntil + Phaser.Math.Between(IDLE_ACTION_MIN_DELAY, IDLE_ACTION_MAX_DELAY);
    this.faceActorTowardX(actor, target.amenity.position.x);
    this.showActorSelfTalk(actor, target.catalog.lines[Phaser.Math.Between(0, target.catalog.lines.length - 1)] ?? target.catalog.label);
    if (target.catalog.kind === 'coffee-machine') {
      this.playCoffeeVisit(actor);
    } else if (target.catalog.kind === 'water-cooler') {
      this.playWaterVisit(actor);
    } else {
      this.playPrinterVisit(actor);
    }
    this.time.delayedCall(IDLE_ACTION_DURATION + 900, () => {
      if (!this.actors.includes(actor) || actor.dragging) return;
      this.clearActorIdleAction(actor);
      this.returnActorToDesk(actor, false);
    });
  }

  private playCoffeeVisit(actor: AgentActor) {
    const root = this.createActionRoot(actor);
    [0, 1, 2].forEach((index) => {
      const steam = addPixel(this, root, 30 + index * 10, -54 - index * 3, 4, 10, index === 1 ? 0xd8c3a2 : 0xf7f0df);
      steam.setAlpha(0.24);
      this.trackActorActionTween(actor, this.tweens.add({
        targets: steam,
        y: steam.y - 28,
        alpha: 0.84,
        delay: index * 120,
        duration: 720,
        yoyo: true,
        repeat: 3,
        ease: 'Sine.easeInOut',
      }));
    });
  }

  private playWaterVisit(actor: AgentActor) {
    const root = this.createActionRoot(actor);
    [0, 1, 2, 3].forEach((index) => {
      const drop = addPixel(this, root, 36 + index * 5, -54 - index * 2, 4, 6, 0x72c6e8);
      drop.setAlpha(0.2);
      this.trackActorActionTween(actor, this.tweens.add({
        targets: drop,
        y: drop.y + 32,
        alpha: 0.86,
        delay: index * 90,
        duration: 460,
        repeat: 4,
        ease: 'Sine.easeIn',
      }));
    });
  }

  private playPrinterVisit(actor: AgentActor) {
    const root = this.createActionRoot(actor);
    const paper = addRect(this, root, -52, -44, 34, 42, 0xfffbf2, 0x8090a0);
    addPixel(this, root, -45, -32, 20, 3, 0x8090a0);
    addPixel(this, root, -45, -20, 24, 3, 0x8090a0);
    paper.setAlpha(0.9);
    this.trackActorActionTween(actor, this.tweens.add({
      targets: paper,
      y: paper.y + 18,
      alpha: 0.48,
      duration: 520,
      yoyo: true,
      repeat: 3,
      ease: 'Quad.easeInOut',
    }));
  }

  private createTaskBoard() {
    if (!this.worldRoot) return;
    const board = this.add.container(558, 98);
    setExpandedHitArea(board, 218, 116, TASK_BOARD_HIT_PADDING_X, TASK_BOARD_HIT_PADDING_Y);
    board.on('pointerdown', (_pointer: Phaser.Input.Pointer, _localX: number, _localY: number, event: Phaser.Types.Input.EventData) => {
      event.stopPropagation();
      this.tweens.add({ targets: board, scaleX: 0.98, scaleY: 0.98, duration: 70, yoyo: true });
      this.onOpenTaskBoard();
    });
    board.on('pointerover', () => {
      board.setDepth(10);
      this.tweens.add({ targets: board, scaleX: 1.025, scaleY: 1.025, duration: 110, ease: 'Quad.easeOut' });
    });
    board.on('pointerout', () => {
      board.setDepth(1);
      this.tweens.add({ targets: board, scaleX: 1, scaleY: 1, duration: 110, ease: 'Quad.easeOut' });
    });
    addLabel(this, board, '今日任务', 14, 12, 17, '#252833');
    ['需求调研', '方案设计', '开发实现', '测试上线'].forEach((item, index) => {
      addPixel(this, board, 18, 42 + index * 20, 6, 6, 0x566172);
      addLabel(this, board, `${index + 1}. ${item}`, 32, 34 + index * 20, 13, '#252833');
    });
    const notes = [
      addPixel(this, board, 148, 34, 18, 22, 0xffd36d),
      addPixel(this, board, 176, 56, 18, 22, 0x6fc08e),
      addPixel(this, board, 166, 78, 18, 22, 0x5da8d9),
    ];
    board.setAlpha(0);
    board.setScale(0.94);
    this.tweens.add({ targets: board, alpha: 1, scaleX: 1, scaleY: 1, duration: 260, ease: 'Back.easeOut' });
    this.worldRoot.add(board);
    this.taskBoard = { root: board, notes };
  }

  private clearTaskBoard() {
    this.taskBoard?.root.destroy();
    this.taskBoard = undefined;
  }

  private syncAmenities() {
    if (!this.worldRoot) return;
    const liveIds = new Set(this.amenityLayout.map((amenity) => amenity.instanceId));
    this.amenityObjects.forEach((root, instanceId) => {
      if (!liveIds.has(instanceId)) {
        root.destroy();
        this.amenityObjects.delete(instanceId);
      }
    });
    this.amenityLayout.forEach((amenity) => {
      const catalog = officeAmenityCatalog(amenity.catalogId);
      if (!catalog) return;
      const existing = this.amenityObjects.get(amenity.instanceId);
      if (existing) {
        const displayHeight = amenityDisplayHeight(catalog);
        const position = clampOfficeObjectPosition(amenity.position, catalog.displayWidth, displayHeight);
        existing.x = position.x;
        existing.y = position.y;
        existing.setDepth(ACTOR_DEPTH_BASE + position.y + displayHeight);
        return;
      }
      this.createPlacedAmenity(amenity, catalog);
    });
  }

  private createPlacedAmenity(amenity: PlacedAmenity, catalog: OfficeAmenityCatalogItem) {
    if (!this.worldRoot) return;
    const root = this.add.container(amenity.position.x, amenity.position.y);
    const sprite = this.add.image(0, 0, catalog.asset);
    sprite.setOrigin(0, 0);
    const displayHeight = catalog.displayWidth * (sprite.height / sprite.width);
    sprite.setDisplaySize(catalog.displayWidth, displayHeight);
    const position = clampOfficeObjectPosition(amenity.position, catalog.displayWidth, displayHeight);
    root.x = position.x;
    root.y = position.y;
    const visualWidth = Math.max(80, catalog.displayWidth);
    const visualHeight = Math.max(96, displayHeight);
    setExpandedHitArea(root, visualWidth, visualHeight, AMENITY_HIT_PADDING_X, AMENITY_HIT_PADDING_Y);
    root.setDepth(ACTOR_DEPTH_BASE + position.y + displayHeight);
    root.add(sprite);
    let moved = false;
    let downX = position.x;
    let downY = position.y;
    this.input.setDraggable(root);
    root.on('pointerdown', (_pointer: Phaser.Input.Pointer, _localX: number, _localY: number, event: Phaser.Types.Input.EventData) => {
      event.stopPropagation();
      moved = false;
      downX = root.x;
      downY = root.y;
    });
    root.on('pointerup', () => {
      if (!moved) {
        this.pulseAmenity(root, amenity, catalog);
      }
    });
    root.on('pointerover', () => {
      this.tweens.add({ targets: root, scaleX: 1.025, scaleY: 1.025, duration: 110, ease: 'Quad.easeOut' });
    });
    root.on('pointerout', () => {
      if (moved) return;
      this.tweens.add({ targets: root, scaleX: 1, scaleY: 1, duration: 110, ease: 'Quad.easeOut' });
    });
    root.on('dragstart', () => {
      moved = false;
      this.tweens.killTweensOf(root);
      root.setScale(1.025);
    });
    root.on('drag', (pointer: Phaser.Input.Pointer) => {
      const world = this.toWorldPosition(pointer.x, pointer.y);
      const next = clampOfficeObjectPosition(world, catalog.displayWidth, displayHeight);
      root.x = next.x;
      root.y = next.y;
      root.setDepth(ACTOR_DEPTH_BASE + next.y + displayHeight);
      moved = moved || Math.abs(root.x - downX) > 4 || Math.abs(root.y - downY) > 4;
    });
    root.on('dragend', () => {
      const next = clampOfficeObjectPosition({ x: root.x, y: root.y }, catalog.displayWidth, displayHeight);
      root.x = next.x;
      root.y = next.y;
      root.setDepth(ACTOR_DEPTH_BASE + next.y + displayHeight);
      this.tweens.add({ targets: root, scaleX: 1, scaleY: 1, duration: 110, ease: 'Quad.easeOut' });
      if (moved) {
        this.onAgentMove(amenity.instanceId, next);
      }
    });
    this.worldRoot.add(root);
    this.amenityObjects.set(amenity.instanceId, root);
  }

  private pulseAmenity(root: Phaser.GameObjects.Container, amenity: PlacedAmenity, catalog: OfficeAmenityCatalogItem) {
    this.tweens.add({ targets: root, y: root.y - 4, duration: 90, yoyo: true, ease: 'Quad.easeOut' });
    const bubble = this.add.container(root.x - 8, root.y - 38);
    addRect(this, bubble, 0, 0, 104, 32, 0xfffbf2, 0x665f58);
    addLabel(this, bubble, catalog.label, 16, 8, 13, '#252833');
    bubble.setDepth(ACTOR_DEPTH_BASE + root.y + amenityDisplayHeight(catalog) + 40);
    bubble.setAlpha(0);
    this.worldRoot?.add(bubble);
    this.tweens.add({
      targets: bubble,
      alpha: 1,
      y: bubble.y - 8,
      duration: 140,
      yoyo: true,
      hold: 760,
      ease: 'Quad.easeOut',
      onComplete: () => bubble.destroy(),
    });
  }

  private createAgent(
    datum: AgentOfficeDatum,
    index: number,
    position?: { currentPosition?: OfficePosition; homePosition?: OfficePosition },
    animate = true,
  ): AgentActor {
    const savedPosition = position?.homePosition ?? this.layout[datum.agent.id];
    const homePosition = this.homePositionForDatum(datum, index, savedPosition);
    if (actorHasTeamWorkstation(datum)) {
      this.reservedDeskSlots.add(`${homePosition.x}:${homePosition.y}`);
    }
    const currentPosition = position?.currentPosition
      ? clampOfficePosition(position.currentPosition, datum.isUser)
      : actorUsesSeatedWorkstation(datum)
        ? homePosition
        : clampOfficePosition(homePosition);
    const x = currentPosition.x;
    const y = currentPosition.y;
    const deskRoot = this.add.container(homePosition.x, homePosition.y);
    const deskSprite = this.add.image(0, 10, 'workstation-empty');
    deskSprite.setOrigin(0.5, 0.68);
    deskSprite.setScale(DESK_SPRITE_SCALE);
    deskRoot.add(deskSprite);
    this.worldRoot?.add(deskRoot);

    const root = this.add.container(x, y);
    root.setAlpha(animate ? 0 : 1);
    root.setScale(animate ? 0.76 : 1);
    root.setSize(178, 178);
    root.setInteractive(new Phaser.Geom.Rectangle(-86, -112, 214, 230), Phaser.Geom.Rectangle.Contains);
    let moved = false;
    let downX = 0;
    let downY = 0;
    let dragHomePosition = homePosition;
    let dropSlot: OfficePosition | null = null;
    root.on('pointerdown', (_pointer: Phaser.Input.Pointer, _localX: number, _localY: number, event: Phaser.Types.Input.EventData) => {
      event.stopPropagation();
      moved = false;
      downX = root.x;
      downY = root.y;
    });
    root.on('pointerup', () => {
      if (!this.draggedActor && !moved) {
        this.onInspectAgent(datum.agent.id);
        if (!datum.isUser) {
          this.onSelectAgent(datum.agent.id);
        }
      }
    });
    root.on('pointerover', () => {
      this.onHoverAgent(datum.agent.id);
    });
    root.on('pointerout', () => {
      this.onHoverAgent(null);
    });
    root.on('dragstart', () => {
      moved = false;
      dropSlot = null;
      const actor = this.actors.find((item) => item.root === root);
      if (actor) {
        this.stopActorMotion(actor);
        this.clearActorIdleAction(actor);
      }
      if (actor) {
        dragHomePosition = { ...actor.homePosition };
        actor.dragging = true;
        this.draggedActor = actor;
        if (!datum.isUser) {
          this.showDeskSlotGuides(datum.agent.id);
        }
        this.applyDeskPosture(actor, index);
        this.applyActorDepth(actor, ACTOR_DRAG_DEPTH);
      }
    });
    root.on('drag', (pointer: Phaser.Input.Pointer) => {
      const world = this.toWorldPosition(pointer.x, pointer.y);
      const actor = this.draggedActor;
      const pointerPosition = clampOfficePosition({ x: world.x, y: world.y }, datum.isUser);
      dropSlot = actor?.root === root && !datum.isUser ? this.deskSlotAtPosition(pointerPosition, datum.agent.id) : null;
      const nextPosition = dropSlot ?? pointerPosition;
      root.x = nextPosition.x;
      root.y = nextPosition.y;
      moved = moved || Math.abs(root.x - downX) > 4 || Math.abs(root.y - downY) > 4;
      if (actor?.root === root) {
        actor.baseY = root.y;
        actor.deskRoot.x = root.x;
        actor.deskRoot.y = root.y;
      }
    });
    root.on('dragend', () => {
      const actor = this.draggedActor;
      if (actor?.root === root) {
        actor.dragging = false;
        actor.baseY = root.y;
        if (moved && datum.isUser) {
          actor.homePosition = clampOfficePosition({ x: root.x, y: root.y }, true);
          root.x = actor.homePosition.x;
          root.y = actor.homePosition.y;
          actor.deskRoot.x = actor.homePosition.x;
          actor.deskRoot.y = actor.homePosition.y;
          actor.motionMode = 'strolling';
          actor.nextStrollAt = Number.POSITIVE_INFINITY;
          this.applyDeskPosture(actor, index);
          this.applyActorDepth(actor);
          this.onAgentMove(datum.agent.id, actor.homePosition);
        } else if (moved && dropSlot) {
          actor.homePosition = { x: dropSlot.x, y: dropSlot.y };
          root.x = actor.homePosition.x;
          root.y = actor.homePosition.y;
          actor.deskRoot.x = actor.homePosition.x;
          actor.deskRoot.y = actor.homePosition.y;
          actor.motionMode = 'at-desk';
          actor.nextStrollAt = this.nextStrollTime();
          this.applyDeskPosture(actor, index);
          this.applyActorDepth(actor);
          this.onAgentMove(datum.agent.id, actor.homePosition);
        } else {
          actor.homePosition = dragHomePosition;
          actor.deskRoot.x = dragHomePosition.x;
          actor.deskRoot.y = dragHomePosition.y;
          this.returnActorToDesk(actor, true);
        }
        this.clearDeskSlotGuides();
        this.draggedActor = null;
      }
      if (!moved) {
        this.onInspectAgent(datum.agent.id);
        if (!datum.isUser) {
          this.onSelectAgent(datum.agent.id);
        }
      }
    });

    this.drawNameLabel(root, datum);
    const sprite = this.add.image(0, 6, characterImageKey(datum, index));
    sprite.setOrigin(0.5, 0.68);
    sprite.setScale(CHARACTER_SPRITE_SCALE);
    root.add(sprite);

    let statusMark: Phaser.GameObjects.Text | undefined;
    const effectMarks: Phaser.GameObjects.Text[] = [];
    const effectPixels: Phaser.GameObjects.Rectangle[] = [];
    if (datum.status === 'running') {
      statusMark = addLabel(this, root, '!!', -64, -128, 26, '#d9543c');
      for (let offset = 0; offset < 4; offset += 1) {
        effectPixels.push(addPixel(this, root, -26 + offset * 14, -18 - offset * 5, 6, 6, 0xffd66d));
      }
    } else if (datum.status === 'idle' && datum.mood === '打瞌睡') {
      statusMark = addLabel(this, root, 'Zz', -68, -128, 24, '#4f82bd');
    } else if (datum.mood === '听音乐') {
      statusMark = addLabel(this, root, '♫', 84, -112, 24, '#7f56c6');
      effectMarks.push(addLabel(this, root, '♪', 106, -92, 20, '#7f56c6'));
    } else if (datum.status === 'working') {
      effectMarks.push(addLabel(this, root, '...', 82, -116, 20, '#5da8d9'));
    }

    this.worldRoot?.add(root);
    const actor: AgentActor = {
      datum,
      deskRoot,
      deskSprite,
      root,
      sprite,
      effectMarks,
      effectPixels,
      statusMark,
      baseY: y,
      homePosition,
      phase: index * 0.72,
      dragging: false,
      motionMode: isSameOfficePosition(currentPosition, homePosition) ? 'at-desk' : 'strolling',
      nextStrollAt: this.nextStrollTime(index * 140),
      actionTweens: [],
      actionUntil: 0,
      nextActionAt: this.nextIdleActionTime(index * 220),
      visualKey: actorVisualKey(datum, index),
    };
    this.applyDeskPosture(actor, index);
    this.applyActorDepth(actor);
    if (animate) {
      this.tweens.add({
        targets: root,
        alpha: 1,
        scaleX: 1,
        scaleY: 1,
        delay: index * 90,
        duration: 260,
        ease: 'Back.easeOut',
      });
    }
    return actor;
  }

  private playNewMailEvents() {
    this.mailEvents.forEach((event) => {
      if (this.playedMailEventIds.has(event.id)) return;
      this.playedMailEventIds.add(event.id);
      this.playMailEvent(event);
    });
  }

  private rememberExistingMailEvents() {
    this.mailEvents.forEach((event) => {
      this.playedMailEventIds.add(event.id);
    });
  }

  private playMailEvent(event: MailEvent) {
    if (!this.worldRoot) return;
    const sourceActor = this.actors.find((actor) => actor.datum.agent.id === event.fromAgentId)
      ?? this.actors[0];
    const targetActor = this.actors.find((actor) => agentName(actor.datum.agent) === event.targetAgentName || actor.datum.agent.id === event.targetAgentName);
    if (!sourceActor || !targetActor || sourceActor === targetActor) return;
    const mail = this.add.container(sourceActor.root.x + 8, sourceActor.root.y - 8);
    addPixel(this, mail, -22, -15, 44, 30, 0x3c2a1c);
    addRect(this, mail, -20, -17, 40, 26, 0xfff3c4, 0x8f6a22);
    addPixel(this, mail, -15, -11, 30, 5, 0xffd66d);
    addPixel(this, mail, -6, -5, 12, 6, 0x8f6a22);
    addPixel(this, mail, -12, 3, 24, 3, 0xd9a441);
    mail.setDepth(MAIL_DEPTH);
    this.worldRoot.add(mail);
    this.tweens.add({
      targets: mail,
      x: targetActor.root.x + 8,
      y: targetActor.root.y - 8,
      duration: 980,
      ease: 'Sine.easeInOut',
      onComplete: () => {
        this.tweens.add({
          targets: mail,
          alpha: 0,
          scaleX: 1.45,
          scaleY: 1.45,
          duration: 140,
          onComplete: () => mail.destroy(),
        });
      },
    });
  }

  private toWorldPosition(x: number, y: number) {
    const root = this.worldRoot;
    const scale = root?.scaleX || 1;
    return {
      x: (x - (root?.x || 0)) / scale,
      y: (y - (root?.y || 0)) / scale,
    };
  }

  private drawNameLabel(root: Phaser.GameObjects.Container, datum: AgentOfficeDatum) {
    const label = this.add.text(0, -158, fitBubbleText(`${agentName(datum.agent)} · ${officeDisplayRole(datum)}`, 16), {
      color: '#252833',
      fontFamily: TEXT_FONT,
      fontSize: '15px',
      fontStyle: '700',
      resolution: 2,
      stroke: '#fff8e8',
      strokeThickness: 4,
    });
    label.setOrigin(0.5, 0);
    root.add(label);
  }
}

export function PixelOfficeScene({
  conversation,
  conversations,
  activeConversationId,
  items,
  runningRunByAgent,
  selectedAgentId,
  contextUsage,
  agentContextUsage,
  ownerProfile,
  chatPanel,
  onSelectAgent,
  onCreateConversation,
  onSelectConversation,
  onSelectCompanyContact,
  companyChatOpen,
  onCompanyChatOpenChange,
  onDeleteConversation,
  onOpenConsoleTab,
  onOpenEmployeeManagement,
  onOpenCompanyManagement,
}: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const gameRef = useRef<Phaser.Game | null>(null);
  const sceneRef = useRef<OfficeScene | null>(null);
  const [, setHoveredAgentId] = useState<string | null>(null);
  const [inspectedAgentId, setInspectedAgentId] = useState<string | null>(null);
  const [taskBoardOpen, setTaskBoardOpen] = useState(false);
  const [teamListOpen, setTeamListOpen] = useState(false);
  const [chatOpen, setChatOpen] = useState(false);
  const [chatAgentId, setChatAgentId] = useState<string | null>(null);
  const [expandedCompanyDirectoryKeys, setExpandedCompanyDirectoryKeys] = useState<Set<string>>(() => new Set());
  const [sceneReady, setSceneReady] = useState(false);
  const [officeLayout, setOfficeLayout] = useState<OfficeLayout>(() => readOfficeLayout(conversation?.id));
  const officeKind = conversation?.kind === 'company' ? 'company' : 'team';
  const companyOfficeConversation = conversations.find((item) => item.kind === 'company') || null;
  const teamConversations = useMemo(() => conversations.filter((item) => item.kind !== 'company'), [conversations]);
  const agents = useMemo(() => officeAgents(conversation, ownerProfile), [conversation, ownerProfile]);
  const data = useMemo(
    () => buildAgentData(agents, officeKind, items, runningRunByAgent, inspectedAgentId || '', contextUsage, agentContextUsage),
    [agentContextUsage, agents, contextUsage, inspectedAgentId, items, officeKind, runningRunByAgent],
  );
  const mailEvents = useMemo(() => buildMailEvents(items), [items]);
  const inspectedDatum = data.find((item) => item.agent.id === inspectedAgentId) || null;
  const chatDatum = data.find((item) => item.agent.id === chatAgentId) || inspectedDatum;
  const chatDatumIndex = chatDatum ? Math.max(0, data.findIndex((item) => item.agent.id === chatDatum.agent.id)) : 0;
  const chatAppearance = chatDatum ? agentAppearance(chatDatum.agent, chatDatumIndex) : '';
  const chatWorkstationKey = chatDatum ? `${chatAppearance}-${workstationState(chatDatum)}` : '';
  const chatWorkstationSrc = chatDatum
    ? WORKSTATION_ASSETS[chatWorkstationKey] || WORKSTATION_ASSETS[`${chatAppearance}-idle`]
    : WORKSTATION_ASSETS.empty;
  const detailDatum = inspectedDatum;
  const task = currentTask(conversation, items);
  const projectGroups = useMemo(() => groupConversationsByProject(teamConversations), [teamConversations]);
  const companyDirectoryGroups = useMemo(() => buildCompanyDirectoryGroups(conversations), [conversations]);
  const assistantDirectoryGroup = companyDirectoryGroups.find((group) => group.key === '__assistant__') || null;
  const projectDirectoryGroups = companyDirectoryGroups.filter((group) => group.key !== '__assistant__');
  const fallbackCompanyContact = firstCompanyDirectoryContact(companyDirectoryGroups);
  const selectedCompanyContact = useMemo(() => {
    for (const group of companyDirectoryGroups) {
      for (const team of group.teams) {
        const contact = team.contacts.find((item) => item.conversationId === activeConversationId && item.agent.id === selectedAgentId);
        if (contact) return contact;
      }
    }
    return fallbackCompanyContact;
  }, [activeConversationId, companyDirectoryGroups, fallbackCompanyContact, selectedAgentId]);
  const activeChatContact = companyChatOpen ? selectedCompanyContact : null;
  const chatTitle = activeChatContact
    ? `${agentName(activeChatContact.agent)} - ${activeChatContact.isAssistant ? '董事长助理' : agentRole(activeChatContact.agent)}`
    : chatDatum ? `${agentName(chatDatum.agent)} - ${agentRole(chatDatum.agent)}` : '会话聊天';
  const chatSpriteSrc = activeChatContact ? companyContactSpriteSrc(activeChatContact) : chatWorkstationSrc;
  const chatName = activeChatContact ? agentName(activeChatContact.agent) : chatDatum ? agentName(chatDatum.agent) : 'Agent';
  const chatRole = activeChatContact
    ? activeChatContact.isAssistant ? '董事长助理' : `${activeChatContact.teamName} · ${agentRole(activeChatContact.agent)}`
    : chatDatum ? agentRole(chatDatum.agent) : '成员';
  const chatStatus = activeChatContact
    ? activeChatContact.isLeader ? '团队 leader' : activeChatContact.isAssistant ? '公司中枢' : '团队成员'
    : chatDatum ? `${statusLabel(chatDatum.status)} · ${chatDatum.mood}` : '等待指令';
  const chatWork = activeChatContact
    ? activeChatContact.isAssistant ? '董事长助理' : `${activeChatContact.projectName} / ${activeChatContact.teamName}`
    : chatDatum?.work || '等待新的任务';
  const chatTokenText = activeChatContact
    ? contactTokenText(activeChatContact.agent, contextUsage, agentContextUsage)
    : chatDatum?.tokenText || '暂无 token';
  const chatActivityText = activeChatContact
    ? String(contactActivityCount(activeChatContact.agent, items))
    : String(chatDatum?.activityCount ?? 0);
  const currentProjectName = conversation ? officeProjectName(conversation.workspacePath) : '未选择项目';
  const currentDisplayName = conversation?.title?.trim() || '未命名团队';
  const currentTeamName = conversation ? officeTeamName(conversation) : '暂无团队';
  const showReturnToOffice = Boolean(companyOfficeConversation && companyOfficeConversation.id !== activeConversationId);
  const activeAmenityLayout = useMemo(() => {
    const baseLayout = officeKind === 'company' ? COMPANY_OFFICE_AMENITY_LAYOUT : FIXED_OFFICE_AMENITY_LAYOUT;
    return baseLayout.map((amenity) => ({
      ...amenity,
      position: officeLayout[amenity.instanceId] ?? amenity.position,
    }));
  }, [officeKind, officeLayout]);
  const taskItems = items
    .flatMap((item) => (item.kind === 'message' && item.role === 'user' ? [compactText(item.content, 34)] : []))
    .slice(-4);
  const handleAgentMove = useCallback((agentId: string, position: OfficePosition) => {
    setOfficeLayout((currentLayout) => {
      const nextLayout = {
        ...currentLayout,
        [agentId]: position,
      };
      writeOfficeLayout(conversation?.id, nextLayout);
      return nextLayout;
    });
  }, [conversation?.id]);
  const handleSceneReady = useCallback(() => setSceneReady(true), []);

  useEffect(() => {
    setOfficeLayout(readOfficeLayout(conversation?.id));
    setHoveredAgentId(null);
    setInspectedAgentId(null);
    setChatAgentId(null);
    setChatOpen(false);
    setTaskBoardOpen(false);
    setTeamListOpen(false);
  }, [conversation?.id]);

  function openAgentChat(agentId: string) {
    const targetDatum = data.find((item) => item.agent.id === agentId);
    if (targetDatum?.isUser) return;
    onCompanyChatOpenChange(false);
    setChatAgentId(agentId);
    setInspectedAgentId(agentId);
    setChatOpen(true);
    window.setTimeout(() => onSelectAgent(agentId), 0);
  }

  function openCompanyChat() {
    setChatOpen(false);
    onCompanyChatOpenChange(true);
    if (selectedCompanyContact) {
      onSelectCompanyContact(selectedCompanyContact.conversationId, selectedCompanyContact.agent.id);
    } else if (fallbackCompanyContact) {
      onSelectCompanyContact(fallbackCompanyContact.conversationId, fallbackCompanyContact.agent.id);
    }
  }

  function closeCompanyChat() {
    onCompanyChatOpenChange(false);
    if (companyOfficeConversation) {
      onSelectConversation(companyOfficeConversation.id);
    }
  }

  function toggleCompanyDirectoryKey(key: string) {
    setExpandedCompanyDirectoryKeys((current) => {
      const next = new Set(current);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }

  function renderCompanyContactButton(contact: CompanyDirectoryContact) {
    const active = selectedCompanyContact?.key === contact.key;
    return (
      <button
        type="button"
        className={active ? 'active' : ''}
        key={contact.key}
        onClick={() => {
          onCompanyChatOpenChange(true);
          onSelectCompanyContact(contact.conversationId, contact.agent.id);
        }}
      >
        <strong>{agentName(contact.agent)}</strong>
        <span>{contact.isAssistant ? '董事长助理' : contact.teamName}</span>
        <em>{contact.isLeader ? 'leader' : contact.isAssistant ? 'assistant' : agentRole(contact.agent)}</em>
      </button>
    );
  }

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    setSceneReady(false);
    gameRef.current?.destroy(true);
    host.replaceChildren();
    const scene = new OfficeScene({
      data,
      officeKind,
      selectedAgentId,
      layout: officeLayout,
      amenityLayout: activeAmenityLayout,
      mailEvents,
      onReady: handleSceneReady,
      onSelectAgent,
      onInspectAgent: setInspectedAgentId,
      onHoverAgent: setHoveredAgentId,
      onOpenTaskBoard: () => setTaskBoardOpen(true),
      onAgentMove: handleAgentMove,
    });
    sceneRef.current = scene;
    const game = new Phaser.Game({
      type: Phaser.CANVAS,
      parent: host,
      width: host.clientWidth,
      height: host.clientHeight,
      backgroundColor: '#12161d',
      pixelArt: true,
      roundPixels: true,
      scale: {
        mode: Phaser.Scale.RESIZE,
        parent: host,
        width: '100%',
        height: '100%',
      },
      scene,
    });
    const canvas = game.canvas || host.querySelector('canvas');
    canvas?.classList.add('pixel-office-canvas');
    gameRef.current = game;
    return () => {
      game.destroy(true);
      gameRef.current = null;
      sceneRef.current = null;
    };
  }, []);

  useEffect(() => {
    sceneRef.current?.refresh({
      data,
      officeKind,
      selectedAgentId,
      layout: officeLayout,
      amenityLayout: activeAmenityLayout,
      mailEvents,
      onReady: handleSceneReady,
      onSelectAgent,
      onInspectAgent: setInspectedAgentId,
      onHoverAgent: setHoveredAgentId,
      onOpenTaskBoard: () => setTaskBoardOpen(true),
      onAgentMove: handleAgentMove,
    });
  }, [activeAmenityLayout, data, handleAgentMove, mailEvents, officeKind, officeLayout, onSelectAgent, selectedAgentId]);

  return (
    <main className="pixel-office-page" aria-label="像素办公室团队场景">
      <div className="pixel-office-stage" ref={hostRef} />
      <div className={sceneReady ? 'pixel-office-loading ready' : 'pixel-office-loading'} aria-hidden={sceneReady}>
        <div className="pixel-office-loading-window">
          <div className="pixel-office-loading-title">
            <span className="pixel-office-loading-lights"><i /><i /><i /></span>
            正在布置办公室
          </div>
          <div className="pixel-office-loading-room">
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-runner" />
          </div>
          <div className="pixel-office-loading-bar"><span /></div>
          <div className="pixel-office-loading-status">搬进桌椅 / 打开灯光 / 同步团队</div>
        </div>
      </div>
      <section
        className={officeKind === 'company' ? 'pixel-office-company-card company' : 'pixel-office-company-card'}
        aria-label="当前公司状态"
      >
        <strong>{currentDisplayName}</strong>
        {officeKind !== 'company' && <span>{currentProjectName} · {currentTeamName}</span>}
      </section>
      <nav className="pixel-office-quick-actions" aria-label="办公室团队入口">
        {showReturnToOffice && companyOfficeConversation && (
          <button type="button" onClick={() => onSelectConversation(companyOfficeConversation.id)}>回到办公室</button>
        )}
        <button type="button" onClick={() => setTeamListOpen(true)}>团队列表</button>
      </nav>
      <nav className="pixel-office-control-dock" aria-label="办公室功能入口">
        {officeKind !== 'company' && (
          <>
            <button type="button" onClick={() => onOpenConsoleTab('overview')}>
              <span>项目概览</span>
              <em>状态 / 成员 / Git</em>
            </button>
            <button type="button" onClick={() => onOpenConsoleTab('chat')}>
              <span>团队聊天</span>
              <em>员工头像 / 状态 / 消息</em>
            </button>
            <button type="button" onClick={() => onOpenConsoleTab('changes')}>
              <span>文件修改</span>
              <em>查看本轮改动</em>
            </button>
            <button type="button" onClick={() => onOpenConsoleTab('terminal')}>
              <span>终端</span>
              <em>运行项目命令</em>
            </button>
            <button type="button" onClick={() => onOpenConsoleTab('files')}>
              <span>项目文件</span>
              <em>浏览工作区</em>
            </button>
          </>
        )}
        {officeKind === 'company' && (
          <>
            <button type="button" onClick={openCompanyChat}>
              <span>公司通讯</span>
              <em>助理 / 项目组 / 员工</em>
            </button>
            <button type="button" onClick={onOpenEmployeeManagement}>
              <span>员工管理</span>
              <em>姓名 / 工号 / 权限</em>
            </button>
            <button type="button" onClick={onOpenCompanyManagement}>
              <span>公司管理</span>
              <em>模型 / 岗位配置 / 团队模版</em>
            </button>
          </>
        )}
      </nav>
      {teamListOpen && (
        <aside className="pixel-office-team-panel" aria-label="团队列表">
          <header>
            <strong>团队列表</strong>
            <button type="button" onClick={() => setTeamListOpen(false)} aria-label="关闭团队列表">×</button>
          </header>
          <div className="pixel-office-team-list">
            <button
              className="pixel-office-create-team-button"
              type="button"
              onClick={() => {
                setTeamListOpen(false);
                onCreateConversation();
              }}
            >
              创建团队
            </button>
            {teamConversations.length === 0 && <p>还没有团队。</p>}
            {projectGroups.map((group) => (
              <section className="pixel-office-team-group" key={group.workspacePath || group.projectName}>
                <div className="pixel-office-team-group-title">
                  <strong>{group.projectName}</strong>
                  <span>{group.conversations.length} 个团队</span>
                </div>
                <div className="pixel-office-team-group-items">
                  {group.conversations.map((item) => {
                    const active = item.id === activeConversationId;
                    return (
                      <article className={active ? 'active' : ''} key={item.id}>
                        <button
                          type="button"
                          onClick={() => {
                            onSelectConversation(item.id);
                            setTeamListOpen(false);
                          }}
                        >
                          <strong>{officeTeamName(item)}</strong>
                          <span>{officeRelativeTime(item.updatedAt)}</span>
                          <em>{officeTeamMeta(item)}</em>
                        </button>
                        <button
                          type="button"
                          className="pixel-office-team-delete"
                          onClick={(event) => {
                            event.stopPropagation();
                            onDeleteConversation(item.id);
                          }}
                          aria-label={`删除团队 ${officeTeamName(item)}`}
                          title="删除团队"
                        >
                          ×
                        </button>
                      </article>
                    );
                  })}
                </div>
              </section>
            ))}
          </div>
        </aside>
      )}
      {taskBoardOpen && (
        <aside className="pixel-office-task-panel">
          <button type="button" aria-label="关闭任务板" onClick={() => setTaskBoardOpen(false)}>×</button>
          <strong>当前任务</strong>
          <p>{task}</p>
          <ul>
            {(taskItems.length > 0 ? taskItems : ['等待新的任务']).map((item, index) => (
              <li key={`${item}-${index}`}>{item}</li>
            ))}
          </ul>
        </aside>
      )}
      {detailDatum && (
        <aside className="pixel-office-detail" onPointerDown={(event) => event.stopPropagation()}>
          <strong>{agentName(detailDatum.agent)} - {officeDisplayRole(detailDatum)}</strong>
          {!detailDatum.isUser && <span>{statusLabel(detailDatum.status)} · {detailDatum.mood}</span>}
          <p>{detailDatum.work}</p>
          {!detailDatum.isUser && (
            <div className="pixel-office-menu-actions">
              {actorUsesSeatedWorkstation(detailDatum) && (
                <button type="button" onClick={() => sceneRef.current?.commandActorReturnToDesk(detailDatum.agent.id)}>回到座位</button>
              )}
              <button type="button" onClick={() => sceneRef.current?.commandActorTakeBreak(detailDatum.agent.id)}>休息一下</button>
              <button
                type="button"
                onMouseDown={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  openAgentChat(detailDatum.agent.id);
                }}
                onPointerDown={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  openAgentChat(detailDatum.agent.id);
                }}
                onClick={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  openAgentChat(detailDatum.agent.id);
                }}
              >
                发送消息
              </button>
              <button type="button" onClick={() => setInspectedAgentId(detailDatum.agent.id)}>查看状态</button>
            </div>
          )}
          {!detailDatum.isUser && (
            <dl>
              <div>
                <dt>Agent ID</dt>
                <dd>{detailDatum.agent.id}</dd>
              </div>
              <div>
                <dt>活动数量</dt>
                <dd>{detailDatum.activityCount}</dd>
              </div>
              <div>
                <dt>Agent Token</dt>
                <dd>{detailDatum.tokenText}</dd>
              </div>
            </dl>
          )}
        </aside>
      )}
      {(chatOpen || companyChatOpen) && (
        <section className={companyChatOpen ? 'pixel-office-chat-overlay company-directory-mode' : 'pixel-office-chat-overlay'} aria-label={companyChatOpen ? '公司通讯录' : '动画会话聊天界面'}>
          <header className="pixel-office-chat-header">
            <div>
              <strong>{companyChatOpen ? '公司通讯录' : chatTitle}</strong>
              {companyChatOpen && <span>{chatTitle}</span>}
            </div>
            <button type="button" onClick={() => (companyChatOpen ? closeCompanyChat() : setChatOpen(false))}>返回办公室</button>
          </header>
          <div className="pixel-office-chat-body">
            {companyChatOpen && (
              <aside className="pixel-office-company-directory" aria-label="公司成员">
                <header>
                  <strong>公司成员</strong>
                  <span>{companyDirectoryTotal(companyDirectoryGroups)} 人</span>
                </header>
                {assistantDirectoryGroup && (
                  <div className="pixel-office-company-directory-pinned">
                    {assistantDirectoryGroup.teams.flatMap((team) => team.contacts).map((contact) => renderCompanyContactButton(contact))}
                  </div>
                )}
                <div className="pixel-office-company-directory-list">
                  {projectDirectoryGroups.map((group) => {
                    const projectExpanded = expandedCompanyDirectoryKeys.has(group.key);
                    return (
                      <section key={group.key}>
                        <button
                          type="button"
                          className="pixel-office-company-directory-toggle project-toggle"
                          onClick={() => toggleCompanyDirectoryKey(group.key)}
                          aria-expanded={projectExpanded}
                        >
                          <strong>{group.label}</strong>
                          <span>{companyDirectoryGroupCount(group)}</span>
                        </button>
                        {projectExpanded && group.teams.map((team) => {
                          const teamExpanded = expandedCompanyDirectoryKeys.has(team.key);
                          return (
                            <section key={team.key}>
                              <button
                                type="button"
                                className="pixel-office-company-directory-toggle team-toggle"
                                onClick={() => toggleCompanyDirectoryKey(team.key)}
                                aria-expanded={teamExpanded}
                              >
                                <strong>{team.label}</strong>
                                <span>{team.contacts.length}</span>
                              </button>
                              {teamExpanded && team.contacts.map((contact) => renderCompanyContactButton(contact))}
                            </section>
                          );
                        })}
                      </section>
                    );
                  })}
                </div>
              </aside>
            )}
            <aside className="pixel-office-chat-agent-card" aria-label="当前员工">
              <div className="pixel-office-chat-agent-window" />
              <div className="pixel-office-chat-agent-nameplate">
                <strong>{chatName}</strong>
                <span>{chatRole}</span>
                <em>{chatStatus}</em>
              </div>
              <img
                alt={`${chatName} 的形象`}
                className="pixel-office-chat-agent-sprite"
                src={chatSpriteSrc}
              />
              <dl>
                <div>
                  <dt>当前工作</dt>
                  <dd>{chatWork}</dd>
                </div>
                <div>
                  <dt>Agent Token</dt>
                  <dd>{chatTokenText}</dd>
                </div>
                <div>
                  <dt>活动数量</dt>
                  <dd>{chatActivityText}</dd>
                </div>
              </dl>
            </aside>
            <section className="pixel-office-chat-panel" aria-label="员工聊天记录">
              {chatPanel}
            </section>
          </div>
        </section>
      )}
    </main>
  );
}
