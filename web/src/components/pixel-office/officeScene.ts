import type { ReactNode } from 'react';
import Phaser from 'phaser';
import type { Conversation, ConversationAgent, ImageAttachment, MessageNoticeSummary, OwnerProfile, TimelineItem } from '../../types/events';
import { agentOfficeAppearance as agentAppearance } from '../../utils/officeAppearance';
import { OFFICE_BACKGROUND_STYLES, type OfficeBackgroundStyle } from '../../utils/officeBackgroundStyles';
import {
  officeCharacterFramePath,
  officeCharacterStandingPath,
  officeSpriteRootPath,
  versionedOfficeSpritePath,
  workstationCompositePath,
  workstationDeskFrontPath,
  workstationPersonPath,
} from '../../utils/officeSpritePaths';
import type { ContextUsage } from '../Composer';
import type { TeamHomeTab } from '../TeamHome';
import characterAnimationManifestJson from './characterAnimationManifest.generated.json';
import type { CharacterAnimationManifest } from './characterAnimationManifest';
import { mergeCharacterAnimationManifest } from './characterAnimationManifest';
import { characterActionFromPose, characterAnimationDefinition, frameKeyAtTime } from './officeSpriteAnimations';

export type AgentOfficeStatus = 'running' | 'selected' | 'working' | 'idle';
export type WorkstationState = 'idle' | 'selected' | 'working' | 'thinking' | 'sleeping' | 'loafing' | 'coffee' | 'daze' | 'tidying';
export type OfficeDirection = 'n' | 'e' | 's' | 'w';
export type CharacterBasePose = 'standing' | 'walking' | 'walking-step' | 'working' | 'drowsy' | 'scolded';
export type CharacterPose = CharacterBasePose | `${CharacterBasePose}-${OfficeDirection}`;

export type AgentOfficeDatum = {
  agent: ConversationAgent;
  officeKind: 'team' | 'company';
  isUser: boolean;
  status: AgentOfficeStatus;
  work: string;
  thinking: string;
  thinkingKey: string;
  speech: string;
  speechKey: string;
  activityCount: number;
  tokenText: string;
  mood: string;
};

type OfficeSpeechBubbleOptions = {
  speechFreshAfter?: string;
};

export type IdleAction = 'self-talk' | 'sip-coffee' | 'stretch' | 'look-around' | 'check-notes' | 'keyboard-tap' | 'use-amenity';

export type OfficeAmenityKind = 'water-cooler' | 'coffee-machine' | 'printer';
export type OfficeAmenityCategory = 'break' | 'utility';

export type OfficeAmenityCatalogItem = {
  id: string;
  kind: OfficeAmenityKind;
  asset: string;
  label: string;
  category: OfficeAmenityCategory;
  displayWidth: number;
  preferredMoods: string[];
  lines: readonly string[];
};

export type PlacedAmenity = {
  instanceId: string;
  catalogId: string;
  position: OfficePosition;
};

export type OfficeAmenityVisitTarget = {
  catalog: OfficeAmenityCatalogItem;
  amenity: PlacedAmenity;
  position: OfficePosition;
};

export type AgentActor = {
  datum: AgentOfficeDatum;
  deskRoot: Phaser.GameObjects.Container;
  deskSprite: Phaser.GameObjects.Image;
  deskFrontSprite: Phaser.GameObjects.Image;
  root: Phaser.GameObjects.Container;
  sprite: Phaser.GameObjects.Image;
  effectMarks: Phaser.GameObjects.Text[];
  effectPixels: Phaser.GameObjects.Rectangle[];
  statusMark?: Phaser.GameObjects.Text;
  baseY: number;
  homePosition: OfficePosition;
  facingDirection: OfficeDirection;
  phase: number;
  dragging: boolean;
  motionMode: 'at-desk' | 'strolling' | 'returning';
  motionTween?: Phaser.Tweens.Tween;
  nextStrollAt: number;
  actionMode?: IdleAction;
  actionRoot?: Phaser.GameObjects.Container;
  actionBubble?: Phaser.GameObjects.Container;
  actionBubbleText?: string;
  actionBubbleUntil: number;
  actionBubbleTweens: Phaser.Tweens.Tween[];
  actionTweens: Phaser.Tweens.Tween[];
  actionUntil: number;
  nextActionAt: number;
  targetAmenity?: OfficeAmenityVisitTarget;
  visualKey: string;
  nextThinkingBubbleAt: number;
  lastThinkingBubbleText: string;
  lastThinkingBubbleKey: string;
  lastSeenThinkingText: string;
  pendingThinkingText: string;
  nextThinkingFallbackAt: number;
  educatePresses: number[];
  educateCooldownUntil: number;
  educateReactionUntil: number;
  nextEducateCooldownPromptAt: number;
};

export type OfficePosition = {
  x: number;
  y: number;
};

export type OfficeLayout = Record<string, OfficePosition>;
export type OfficeAmenityLayout = PlacedAmenity[];

export type MailEvent = {
  id: string;
  fromAgentId: string;
  targetId: string;
};

export type CompanyDirectoryContact = {
  key: string;
  conversationId: string;
  agent: ConversationAgent;
  appearance: string;
  projectName: string;
  teamName: string;
  isAssistant: boolean;
  isLeader: boolean;
  isGroup: boolean;
};

export type CompanyDirectoryTeam = {
  key: string;
  label: string;
  contacts: CompanyDirectoryContact[];
};

export type CompanyDirectoryGroup = {
  key: string;
  label: string;
  detail: string;
  teams: CompanyDirectoryTeam[];
};

export type OfficeTimePeriod = 'morning' | 'noon' | 'evening' | 'night';

export type Props = {
  conversation: Conversation | null;
  conversations: Conversation[];
  activeConversationId: string | null;
  items: TimelineItem[];
  agentItemsById?: Record<string, TimelineItem[]>;
  agentRunningRunById?: Record<string, string>;
  runningRunByAgent: Record<string, string>;
  selectedAgentId: string;
  messageNoticeSummary?: MessageNoticeSummary | null;
  contextUsage: ContextUsage | null;
  agentContextUsage: Record<string, ContextUsage>;
  companyName?: string;
  ownerProfile?: OwnerProfile;
  decorationTheme: string;
  chairmanOfficeStyle: OfficeBackgroundStyle;
  projectOfficeStyle: OfficeBackgroundStyle;
  chatPanel: ReactNode;
  onSelectAgent: (agentId: string, conversationId?: string) => void;
  onCreateConversation: () => void;
  onSelectConversation: (conversationId: string) => void;
  onSelectCompanyContact: (conversationId: string, agentId: string) => void;
  companyChatOpen: boolean;
  onCompanyChatOpenChange: (open: boolean) => void;
  onOpenCompanyDirectory: (conversationId?: string, agentId?: string) => void;
  onDeleteConversation: (conversationId: string) => void;
  onOpenConsoleTab: (tab: TeamHomeTab) => void;
  onOpenCompanyManagement: () => void;
  onSubmitToAgent: (agentId: string, text: string, attachments: ImageAttachment[], conversationId?: string) => Promise<void>;
};

export type OfficeScenePayload = {
  data: AgentOfficeDatum[];
  officeKind: 'team' | 'company';
  bubbleBaselineKey: string;
  backgroundStyle: OfficeBackgroundStyle;
  timePeriod: OfficeTimePeriod;
  selectedAgentId: string;
  taskText: string;
  layout: OfficeLayout;
  amenityLayout: OfficeAmenityLayout;
  mailEvents: MailEvent[];
  onReady: () => void;
  onSelectAgent: (agentId: string) => void;
  onInspectAgent: (agentId: string | null) => void;
  onHoverAgent: (agentId: string | null) => void;
  onDialogueTargetChange: (agentId: string | null) => void;
  onOpenDialogueInput: (agentId: string) => void;
  onOpenAgentChat: (agentId: string) => void;
  onOpenTaskBoard: () => void;
  onOpenOfficeNavigator: () => void;
  onCloseOfficeNavigator: () => void;
  onAgentMove: (agentId: string, position: OfficePosition) => void;
};

export const SCENE_WIDTH = 1536;
export const SCENE_HEIGHT = 960;
export const OFFICE_BACKGROUND_SRC = '/assets/office-backgrounds/time-themes/project-style-01-morning.png';
export const CHAIRMAN_OFFICE_BACKGROUND_SRC = '/assets/office-backgrounds/time-themes/chairman-style-01-morning.png';
export const OFFICE_TIME_PERIOD_LABELS: Record<OfficeTimePeriod, string> = {
  morning: '上午',
  noon: '中午',
  evening: '傍晚',
  night: '夜晚',
};
export const OFFICE_TIME_PERIODS: OfficeTimePeriod[] = ['morning', 'noon', 'evening', 'night'];
export const OFFICE_BACKGROUND_SOURCES: Record<'team' | 'company', Record<OfficeBackgroundStyle, Record<OfficeTimePeriod, string>>> = {
  company: {
    'style-01': {
      morning: '/assets/office-backgrounds/time-themes/chairman-style-01-morning.png',
      noon: '/assets/office-backgrounds/time-themes/chairman-style-01-noon.png',
      evening: '/assets/office-backgrounds/time-themes/chairman-style-01-evening.png',
      night: '/assets/office-backgrounds/time-themes/chairman-style-01-night.png',
    },
    'style-02': {
      morning: '/assets/office-backgrounds/time-themes/chairman-style-02-morning.png',
      noon: '/assets/office-backgrounds/time-themes/chairman-style-02-noon.png',
      evening: '/assets/office-backgrounds/time-themes/chairman-style-02-evening.png',
      night: '/assets/office-backgrounds/time-themes/chairman-style-02-night.png',
    },
    'style-03': {
      morning: '/assets/office-backgrounds/time-themes/chairman-style-03-morning.png',
      noon: '/assets/office-backgrounds/time-themes/chairman-style-03-noon.png',
      evening: '/assets/office-backgrounds/time-themes/chairman-style-03-evening.png',
      night: '/assets/office-backgrounds/time-themes/chairman-style-03-night.png',
    },
  },
  team: {
    'style-01': {
      morning: '/assets/office-backgrounds/time-themes/project-style-01-morning.png',
      noon: '/assets/office-backgrounds/time-themes/project-style-01-noon.png',
      evening: '/assets/office-backgrounds/time-themes/project-style-01-evening.png',
      night: '/assets/office-backgrounds/time-themes/project-style-01-night.png',
    },
    'style-02': {
      morning: '/assets/office-backgrounds/time-themes/project-style-02-morning.png',
      noon: '/assets/office-backgrounds/time-themes/project-style-02-noon.png',
      evening: '/assets/office-backgrounds/time-themes/project-style-02-evening.png',
      night: '/assets/office-backgrounds/time-themes/project-style-02-night.png',
    },
    'style-03': {
      morning: '/assets/office-backgrounds/time-themes/project-style-03-morning.png',
      noon: '/assets/office-backgrounds/time-themes/project-style-03-noon.png',
      evening: '/assets/office-backgrounds/time-themes/project-style-03-evening.png',
      night: '/assets/office-backgrounds/time-themes/project-style-03-night.png',
    },
  },
};
export const CHAIRMAN_BOSS_DESK_SRC = '/assets/office-sprites/boss-desk-front.png';
export const TASK_BOARD_SRC = '/assets/office-sprites/office-task-board.png';
export const OFFICE_USER_AGENT_ID = '__office_user__';
export const CHAIRMAN_BOSS_DESK_ID = '__chairman_boss_desk__';
export const TASK_BOARD_ID = '__office_task_board__';
export const CHAIRMAN_BOSS_DESK_WIDTH = 440;
export const CHAIRMAN_BOSS_DESK_HEIGHT = 440;
export const CHAIRMAN_BOSS_DESK_HIT_WIDTH = 404;
export const CHAIRMAN_BOSS_DESK_HIT_HEIGHT = 175;
export const OFFICE_APPEARANCE_IDS = ['style-01', 'style-02', 'style-03', 'style-04', 'style-05', 'style-06', 'style-07', 'style-08'] as const;
export const ASSISTANT_APPEARANCE_IDS = ['assistant-01', 'assistant-02', 'assistant-03', 'assistant-04', 'assistant-05', 'assistant-06', 'assistant-07'] as const;
export const CHAIRMAN_APPEARANCE_IDS = ['chairman-01', 'chairman-02', 'chairman-03', 'chairman-04', 'chairman-05', 'chairman-06'] as const;
export const ASSISTANT_APPEARANCE_ID = ASSISTANT_APPEARANCE_IDS[0];
export const WORKSTATION_STATES: WorkstationState[] = ['idle', 'selected', 'working', 'thinking', 'sleeping', 'loafing', 'coffee', 'daze', 'tidying'];
export const CHARACTER_POSES: CharacterPose[] = ['standing', 'walking', 'walking-step', 'scolded'];
export const OFFICE_DIRECTIONS: OfficeDirection[] = ['e', 's', 'w', 'n'];
const BASE_WORKSTATION_STATES: WorkstationState[] = ['idle', 'selected', 'working', 'thinking', 'sleeping'];
const WORKSTATION_ANIMATED_PERSON_STATES: WorkstationState[] = ['working', 'loafing', 'coffee', 'daze', 'sleeping', 'tidying'];
const WORKSTATION_PERSON_ANIMATION_FRAMES = Object.fromEntries(OFFICE_APPEARANCE_IDS.map((appearance) => [
  appearance,
  Object.fromEntries(WORKSTATION_ANIMATED_PERSON_STATES.map((state) => [
    state,
    Array.from({ length: 4 }, (_, index) => `${appearance}-${state}-${String(index + 1).padStart(2, '0')}`),
  ])),
])) as Partial<Record<string, Partial<Record<WorkstationState, string[]>>>>;
const WORKSTATION_PERSON_ANIMATION_ASSET_KEYS = Object.values(WORKSTATION_PERSON_ANIMATION_FRAMES).flatMap((states) => (
  Object.values(states ?? {}).flat()
));
const SCENE_CHARACTER_APPEARANCE_IDS = [...OFFICE_APPEARANCE_IDS, ...ASSISTANT_APPEARANCE_IDS, ...CHAIRMAN_APPEARANCE_IDS] as const;
export const WORKSTATION_ASSETS = {
  empty: versionedOfficeSpritePath(officeSpriteRootPath('workstation-empty.png')),
  ...Object.fromEntries(OFFICE_APPEARANCE_IDS.flatMap((appearance) => (
    BASE_WORKSTATION_STATES.map((state) => [
      `${appearance}-${state}`,
      versionedOfficeSpritePath(workstationCompositePath(appearance, state)),
    ])
  ))),
  'style-01-loafing': versionedOfficeSpritePath(workstationCompositePath('style-01', 'loafing')),
} as Record<string, string>;
export const WORKSTATION_DESK_FRONT_ASSETS = Object.fromEntries(OFFICE_APPEARANCE_IDS.map((appearance) => [
  appearance,
  versionedOfficeSpritePath(workstationDeskFrontPath(appearance)),
])) as Record<string, string>;
const WORKSTATION_PERSON_ASSET_KEYS = [
  ...OFFICE_APPEARANCE_IDS.map((appearance) => `${appearance}-idle`),
  ...OFFICE_APPEARANCE_IDS.map((appearance) => `${appearance}-thinking`),
  ...OFFICE_APPEARANCE_IDS.map((appearance) => `${appearance}-working`),
  ...OFFICE_APPEARANCE_IDS.map((appearance) => `${appearance}-loafing`),
  ...OFFICE_APPEARANCE_IDS.map((appearance) => `${appearance}-sleeping`),
  ...WORKSTATION_PERSON_ANIMATION_ASSET_KEYS,
] as const;
export const WORKSTATION_PERSON_ASSETS = {
  empty: WORKSTATION_ASSETS.empty,
  ...Object.fromEntries(WORKSTATION_PERSON_ASSET_KEYS.map((key) => [
    key,
    versionedOfficeSpritePath(workstationPersonPath(key)),
  ])),
} as Record<string, string>;
export const CHARACTER_ASSETS = Object.fromEntries(SCENE_CHARACTER_APPEARANCE_IDS.map((appearance) => [
  `${appearance}-standing`,
  versionedOfficeSpritePath(officeCharacterStandingPath(appearance)),
])) as Record<string, string>;
const CHARACTER_ANIMATION_MANIFEST = mergeCharacterAnimationManifest(characterAnimationManifestJson as CharacterAnimationManifest);
const CHARACTER_ANIMATION_ASSETS = Object.fromEntries(Object.values(CHARACTER_ANIMATION_MANIFEST).flatMap((actions) => (
  Object.values(actions).flatMap((animation) => (
    animation?.keys.map((key) => [
      key,
      versionedOfficeSpritePath(officeCharacterFramePath(key)),
    ]) ?? []
  ))
))) as Record<string, string>;
export const AMENITY_ASSETS = {
  'water-cooler': '/assets/office-amenities-v2/water-cooler.png',
  'coffee-machine': '/assets/office-amenities-v2/coffee-machine.png',
  'printer-corner': '/assets/office-amenities-v2/printer-corner.png',
};
export const TEXT_FONT = 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace';
export const OFFICE_LAYOUT_STORAGE_PREFIX = 'nocode-office-layout';
export const DESK_SPRITE_SCALE = 0.5;
export const CHARACTER_SPRITE_SCALE = 0.44;
export const ASSISTANT_CHARACTER_SCALE_MULTIPLIER = 1.14;
export const CHAIRMAN_CHARACTER_SCALE_MULTIPLIER = 1.1;
export const CHARACTER_SPRITE_Y = 6;
export const CHARACTER_SPRITE_CANVAS_SIZE = 512;
export const CHARACTER_Q_SPRITE_CANVAS_SIZE = 256;
export const CHARACTER_SPRITE_ORIGIN_Y = 0.68;
export const CHARACTER_NAME_LABEL_GAP = 10;
export const DESK_SLOT_WIDTH = 186;
export const DESK_SLOT_HEIGHT = 132;
export const STROLL_MIN_DISTANCE = 58;
export const STROLL_MIN_DELAY = 9000;
export const STROLL_MAX_DELAY = 18000;
export const STROLL_SPEED = 92;
export const RETURN_SPEED = 420;
export const USER_CONTROL_SPEED = 240;
export const STROLL_RETURN_PAUSE_MIN = 1600;
export const STROLL_RETURN_PAUSE_MAX = 4200;
export const AUTO_STROLL_MAX_ACTIVE = 3;
export const AUTO_AMENITY_VISIT_CHANCE = 18;
export const IDLE_ACTION_MIN_DELAY = 9000;
export const IDLE_ACTION_MAX_DELAY = 18000;
export const IDLE_ACTION_DURATION = 3200;
export const BUBBLE_MIN_DISPLAY_MS = 3800;
export const BUBBLE_MAX_DISPLAY_MS = 12000;
export const OFFICE_SPEECH_BUBBLE_MAX_AGE_MS = 60_000;
export const OFFICE_BUBBLE_CACHE_LIMIT = 360;
export const EDUCATE_PRESS_WINDOW_MS = 1400;
export const EDUCATE_PRESS_LIMIT = 3;
export const EDUCATE_COOLDOWN_MS = 4200;
export const EDUCATE_COOLDOWN_PROMPT_MS = 1200;
export const EDUCATE_REACTION_LOCK_MS = 380;
export const EDUCATE_COOLDOWN_TEXT = '我知道错了，别教育了，休息一会吧';
export const IDLE_ACTION_TEXT_CHANCE = 18;
export const ACTOR_DEPTH_BASE = 100;
export const ACTOR_LABEL_DEPTH_OFFSET = 1;
export const CHARACTER_FOOT_DEPTH_OFFSET = 70;
export const ACTOR_DRAG_DEPTH = 2400;
export const DESK_SLOT_GUIDE_DEPTH = 2300;
export const MAIL_DEPTH = 2500;
export const TASK_BOARD_HIT_PADDING_X = 28;
export const TASK_BOARD_HIT_PADDING_Y = 22;
export const TASK_BOARD_WIDTH = 360;
export const TASK_BOARD_HEIGHT = 360;
export const TASK_BOARD_DEFAULT_POSITION: OfficePosition = { x: 500, y: 26 };
export const OFFICE_DOOR_ZONE = { x: 76, y: 214, width: 112, height: 160 };
export const CHAIRMAN_OFFICE_DOOR_ZONE = { x: 116, y: 252, width: 110, height: 210 };
export const EMPLOYEE_PROXIMITY_DISTANCE = 118;
export const EMPLOYEE_PROXIMITY_COOLDOWN_MS = 9000;
export const AMENITY_HIT_PADDING_X = 32;
export const AMENITY_HIT_PADDING_Y = 28;
export const AMENITY_POSITION_PADDING = 20;
export const IDLE_ACTIONS = ['self-talk', 'sip-coffee', 'stretch', 'look-around', 'check-notes', 'keyboard-tap'] as const;
export const WALKING_ACTIONS = ['self-talk', 'look-around'] as const;
export const SELF_TALK_LINES = [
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
export const EXECUTIVE_ASSISTANT_GUIDE_LINES = [
  '技能市场能淘技能哦',
  '一个团队盯一个项目',
  '先给团队选项目地盘',
  '模型先配好才开工',
  'APIKey别到处乱塞',
  '员工权限看岗位牌',
  '工具箱能收住手',
  '项目技能只管本项目',
  '公司技能全员可用',
  '普通员工别越级哦',
  '负责人可以找我哦',
  '我专门对接负责人',
  '大事丢群聊同步',
  '小灶任务走私聊',
  '新岗位先点亮开关',
  '团队模版能排兵布阵',
  '老板形象一锤定音',
  '董事长办公室是中枢',
  '权限弹窗别晾太久',
  '微信渠道能远程办公',
  '代理影响模型出门',
  'MCP能加新工具',
  '查工号去员工列表',
  '文件改动看项目台',
  '终端面板能开跑',
] as const;
export const DESK_SLOTS: OfficePosition[] = [
  { x: 300, y: 423 }, { x: 560, y: 423 }, { x: 820, y: 423 }, { x: 1080, y: 423 }, { x: 1340, y: 423 },
  { x: 300, y: 618 }, { x: 560, y: 618 }, { x: 820, y: 618 }, { x: 1080, y: 618 }, { x: 1340, y: 618 },
  { x: 420, y: 800 }, { x: 730, y: 800 }, { x: 1060, y: 800 },
];

export const WALK_SPOTS: OfficePosition[] = [
  { x: 1092, y: 366 }, { x: 1206, y: 360 }, { x: 1284, y: 708 },
  { x: 390, y: 332 }, { x: 650, y: 334 }, { x: 925, y: 334 }, { x: 1188, y: 334 },
  { x: 420, y: 524 }, { x: 690, y: 526 }, { x: 945, y: 526 }, { x: 1215, y: 526 },
  { x: 310, y: 724 }, { x: 585, y: 704 }, { x: 875, y: 706 }, { x: 1188, y: 704 },
  { x: 522, y: 890 }, { x: 875, y: 884 }, { x: 1260, y: 872 },
];
export const OFFICE_USER_PATROL_POSITION: OfficePosition = { x: 430, y: 535 };
export const COMPANY_OWNER_POSITION: OfficePosition = { x: 690, y: 500 };
export const COMPANY_ASSISTANT_POSITION: OfficePosition = { x: 430, y: 540 };
export const COMPANY_BOSS_DESK_POSITION: OfficePosition = { x: 640, y: 690 };
export const OFFICE_AMENITY_CATALOG: OfficeAmenityCatalogItem[] = [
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
export const FIXED_OFFICE_AMENITY_LAYOUT: OfficeAmenityLayout = [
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
export const COMPANY_OFFICE_AMENITY_LAYOUT: OfficeAmenityLayout = [];

export function itemAgentId(item: TimelineItem) {
  return 'agentId' in item ? item.agentId || '' : '';
}

export function summarizeItem(item: TimelineItem) {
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

export function compactText(value: string, maxLength = 36) {
  const singleLine = value.replace(/\s+/g, ' ').trim();
  return singleLine.length > maxLength ? `${singleLine.slice(0, maxLength)}...` : singleLine;
}

export function compactRecentText(value: string, maxLength = 36) {
  const singleLine = value.replace(/\s+/g, ' ').trim();
  if (singleLine.length <= maxLength) return singleLine;
  return `...${singleLine.slice(Math.max(0, singleLine.length - maxLength + 3))}`;
}

export function bubbleTextKey(value: string) {
  return value.replace(/\s+/g, ' ').trim();
}

const shownOfficeBubbleKeySet = new Set<string>();
const shownOfficeBubbleKeys: string[] = [];

export function officeBubbleCacheKey(agentId: string, bubbleKey: string) {
  const normalized = bubbleTextKey(bubbleKey);
  return normalized ? `${agentId}:${normalized}` : '';
}

export function shouldShowOfficeBubble(cache: Set<string>, agentId: string, bubbleKey: string) {
  const cacheKey = officeBubbleCacheKey(agentId, bubbleKey);
  return Boolean(cacheKey) && !cache.has(cacheKey);
}

export function markOfficeBubbleShown(cache: Set<string>, order: string[], agentId: string, bubbleKey: string, limit = OFFICE_BUBBLE_CACHE_LIMIT) {
  const cacheKey = officeBubbleCacheKey(agentId, bubbleKey);
  if (!cacheKey || cache.has(cacheKey)) return false;
  cache.add(cacheKey);
  order.push(cacheKey);
  while (order.length > limit) {
    const removed = order.shift();
    if (removed) {
      cache.delete(removed);
    }
  }
  return true;
}

export function markExistingOfficeBubblesShown(cache: Set<string>, order: string[], data: AgentOfficeDatum[], limit = OFFICE_BUBBLE_CACHE_LIMIT) {
  data.forEach((datum) => {
    const bubbleKey = datum.speechKey || bubbleTextKey(datum.speech);
    if (!bubbleKey) return;
    markOfficeBubbleShown(cache, order, datum.agent.id, bubbleKey, limit);
  });
}

export function shouldPrimeExistingOfficeBubbles(primed: boolean, data: AgentOfficeDatum[]) {
  return !primed && data.length > 0;
}

function recentUserMessageKeys(items: TimelineItem[], agentId: string) {
  return new Set([...items]
    .reverse()
    .flatMap((item) => (
      item.kind === 'message' && item.role === 'user' && (!item.agentId || item.agentId === agentId)
        ? [bubbleTextKey(item.content)]
        : []
    ))
    .slice(0, 8)
    .filter(Boolean));
}

export function latestAgentThought(items: TimelineItem[], agentId: string) {
  const userKeys = recentUserMessageKeys(items, agentId);
  const latest = [...items].reverse().find((item) => (
    item.kind === 'message'
    && item.role === 'assistant'
    && item.agentId === agentId
    && Boolean(item.thinkingContent?.trim())
    && !userKeys.has(bubbleTextKey(item.thinkingContent || ''))
  ));
  if (!latest || latest.kind !== 'message') return { text: '', key: '' };
  const text = bubbleTextKey(latest.thinkingContent || '');
  return {
    text,
    key: `${latest.id}:${text.length}:${text}`,
  };
}

export function latestAgentThinking(items: TimelineItem[], agentId: string) {
  return latestAgentThought(items, agentId).text;
}

export function latestAgentSpeech(items: TimelineItem[], agentId: string) {
  return latestAgentSpeechEvent(items, agentId).text;
}

function timelineItemIsFreshEnough(item: TimelineItem, freshAfter?: string) {
  if (!freshAfter) return true;
  if (!('createdAt' in item) || !item.createdAt) return false;
  const itemTime = Date.parse(item.createdAt);
  const freshAfterTime = Date.parse(freshAfter);
  if (Number.isNaN(itemTime) || Number.isNaN(freshAfterTime)) return false;
  return itemTime >= freshAfterTime;
}

export function latestAgentSpeechEvent(items: TimelineItem[], agentId: string, freshAfter?: string) {
  const userKeys = recentUserMessageKeys(items, agentId);
  const latest = [...items].reverse().find((item) => (
    item.kind === 'message'
    && item.role === 'assistant'
    && item.agentId === agentId
    && Boolean(item.content?.trim())
    && !item.showingThinking
    && timelineItemIsFreshEnough(item, freshAfter)
    && !userKeys.has(bubbleTextKey(item.content))
  ));
  if (!latest || latest.kind !== 'message') return { text: '', key: '' };
  const text = bubbleTextKey(latest.content || '');
  return {
    text,
    key: `${latest.id}:${text.length}:${text}`,
  };
}

export function latestUserSpeech(items: TimelineItem[]) {
  const latest = [...items].reverse().find((item) => (
    item.kind === 'message'
    && item.role === 'user'
    && Boolean(item.content?.trim())
  ));
  if (!latest || latest.kind !== 'message') return '';
  return compactText(latest.content || '', 132);
}

export function latestUserSpeechEvent(items: TimelineItem[], freshAfter?: string) {
  const latest = [...items].reverse().find((item) => (
    item.kind === 'message'
    && item.role === 'user'
    && Boolean(item.content?.trim())
    && timelineItemIsFreshEnough(item, freshAfter)
  ));
  if (!latest || latest.kind !== 'message') return { text: '', key: '' };
  const text = compactText(latest.content || '', 132);
  return {
    text,
    key: `${latest.id}:${bubbleTextKey(latest.content || '').length}:${bubbleTextKey(latest.content || '')}`,
  };
}

export function officeAgentRunningRunId(
  runningRunByAgent: Record<string, string>,
  agentRunningRunById: Record<string, string>,
  agentId: string,
) {
  if (Object.prototype.hasOwnProperty.call(agentRunningRunById, agentId)) {
    return agentRunningRunById[agentId] || '';
  }
  return runningRunByAgent[agentId] || '';
}

export function shouldBubbleTextSpeak(spokenTexts: Map<string, Set<string>>, agentId: string, text: string) {
  const normalized = bubbleTextKey(text);
  return Boolean(normalized) && !spokenTexts.get(agentId)?.has(normalized);
}

export function markBubbleTextSpoken(spokenTexts: Map<string, Set<string>>, agentId: string, text: string) {
  const normalized = bubbleTextKey(text);
  if (!normalized) return;
  const current = spokenTexts.get(agentId) ?? new Set<string>();
  current.add(normalized);
  spokenTexts.set(agentId, current);
}

export function nextActorBubbleText(datum: AgentOfficeDatum, spokenTexts: Map<string, Set<string>>, selfTalkText = '', pendingThinkingText = '') {
  const agentId = datum.agent.id;
  if (datum.isUser) {
    return shouldBubbleTextSpeak(spokenTexts, agentId, datum.speech) ? datum.speech : '';
  }
  if (datum.speech) {
    return shouldBubbleTextSpeak(spokenTexts, agentId, datum.speech) ? datum.speech : '';
  }
  const thinkingText = pendingThinkingText || (datum.status === 'running' || datum.status === 'working' ? datum.thinking : '');
  if (thinkingText) {
    return shouldBubbleTextSpeak(spokenTexts, agentId, thinkingText) ? thinkingText : '';
  }
  if (datum.status === 'idle') {
    return shouldBubbleTextSpeak(spokenTexts, agentId, selfTalkText) ? selfTalkText : '';
  }
  return '';
}

export function shouldDelayIdleBubble(datum: AgentOfficeDatum, pendingThinkingText: string, time: number, nextThinkingFallbackAt: number) {
  if (datum.isUser || datum.status !== 'idle' || pendingThinkingText) return false;
  if (bubbleTextKey(datum.speech)) return false;
  return time < nextThinkingFallbackAt;
}

export function nextActionAtAfterBubble(currentNextActionAt: number, now: number, bubbleDuration: number, idleDelay: number) {
  return Math.max(currentNextActionAt, now + bubbleDuration + idleDelay);
}

export function fitBubbleText(value: string, maxLength: number) {
  const singleLine = value.replace(/\s+/g, ' ').trim();
  if (singleLine.length <= maxLength) return singleLine;
  return `${singleLine.slice(0, Math.max(1, maxLength - 3))}...`;
}

export function bubbleDisplayDuration(value: string) {
  const length = value.replace(/\s+/g, ' ').trim().length;
  return Phaser.Math.Clamp(BUBBLE_MIN_DISPLAY_MS + length * 72, BUBBLE_MIN_DISPLAY_MS, BUBBLE_MAX_DISPLAY_MS);
}

export function bubbleLifecycleTiming(value: string) {
  const displayDuration = bubbleDisplayDuration(value);
  const fadeDuration = 260;
  return {
    displayDuration,
    fadeDelay: displayDuration,
    fadeDuration,
    totalDuration: displayDuration + fadeDuration,
  };
}

export function estimateBubbleTextLines(text: string, wrapWidth: number) {
  const cjkCount = (text.match(/[\u3400-\u9fff\uff00-\uffef]/g) || []).length;
  const otherCount = Math.max(0, text.length - cjkCount);
  const estimatedUnits = cjkCount * 1.05 + otherCount * 0.62;
  const unitsPerLine = Math.max(8, Math.floor(wrapWidth / 18));
  return Math.max(1, Math.ceil(estimatedUnits / unitsPerLine));
}

export function ambientBubbleMetrics(value: string) {
  const text = fitBubbleText(value, 420);
  const length = Math.max(1, text.length);
  const width = Phaser.Math.Clamp(176 + Math.min(length, 56) * 7, 208, 600);
  const paddingX = 18;
  const paddingTop = 15;
  const paddingBottom = 24;
  const wrapWidth = width - paddingX * 2;
  const estimatedLines = estimateBubbleTextLines(text, wrapWidth);
  const lineHeight = 25;
  const height = Phaser.Math.Clamp(estimatedLines * lineHeight + paddingTop + paddingBottom, 66, 430);
  return {
    text,
    width,
    height,
    wrapWidth,
    lineHeight,
  };
}

export function educateReactionForPress(pressTimes: number[], now: number) {
  const recentCount = pressTimes.filter((time) => now - time <= EDUCATE_PRESS_WINDOW_MS).length;
  return recentCount >= EDUCATE_PRESS_LIMIT ? 'cooldown' : 'posture';
}

export function currentTask(conversation: Conversation | null, items: TimelineItem[]) {
  const latestUser = [...items].reverse().find((item) => item.kind === 'message' && item.role === 'user');
  if (latestUser?.kind === 'message') {
    return compactText(latestUser.content, 42);
  }
  return compactText(conversation?.title?.trim() || '等待新的任务', 42);
}

export function officeLayoutStorageKey(conversationId: string) {
  return `${OFFICE_LAYOUT_STORAGE_PREFIX}:${conversationId}`;
}

export function readOfficeLayout(conversationId: string | undefined): OfficeLayout {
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

export function writeOfficeLayout(conversationId: string | undefined, layout: OfficeLayout) {
  if (!conversationId) return;
  localStorage.setItem(officeLayoutStorageKey(conversationId), JSON.stringify(layout));
}

export function clampOfficePosition(position: OfficePosition, isBoss = false): OfficePosition {
  return {
    x: Phaser.Math.Clamp(Math.round(position.x), isBoss ? 230 : 285, isBoss ? SCENE_WIDTH - 230 : SCENE_WIDTH - 285),
    y: Phaser.Math.Clamp(Math.round(position.y), isBoss ? 300 : 335, isBoss ? SCENE_HEIGHT - 110 : SCENE_HEIGHT - 90),
  };
}

export function clampOfficeUserPosition(position: OfficePosition): OfficePosition {
  return {
    x: Phaser.Math.Clamp(Math.round(position.x), 64, SCENE_WIDTH - 230),
    y: Phaser.Math.Clamp(Math.round(position.y), 205, SCENE_HEIGHT - 110),
  };
}

export function clampOfficeObjectPosition(position: OfficePosition, width: number, height: number): OfficePosition {
  return {
    x: Phaser.Math.Clamp(Math.round(position.x), AMENITY_POSITION_PADDING, SCENE_WIDTH - width - AMENITY_POSITION_PADDING),
    y: Phaser.Math.Clamp(Math.round(position.y), AMENITY_POSITION_PADDING, SCENE_HEIGHT - height - AMENITY_POSITION_PADDING),
  };
}

export function officeAmenityCatalog(catalogId: string) {
  return OFFICE_AMENITY_CATALOG.find((item) => item.id === catalogId) ?? null;
}

export function amenityDisplayHeight(catalog: OfficeAmenityCatalogItem) {
  if (catalog.kind === 'water-cooler') return Math.round(catalog.displayWidth * (488 / 215));
  if (catalog.kind === 'coffee-machine') return Math.round(catalog.displayWidth * (486 / 352));
  return Math.round(catalog.displayWidth * (439 / 486));
}

export function amenityVisitPosition(amenity: PlacedAmenity, catalog: OfficeAmenityCatalogItem): OfficePosition {
  return clampOfficePosition({
    x: amenity.position.x + catalog.displayWidth / 2,
    y: amenity.position.y + amenityDisplayHeight(catalog) + 42,
  });
}

export function officeDistance(from: OfficePosition, to: OfficePosition) {
  return Phaser.Math.Distance.Between(from.x, from.y, to.x, to.y);
}

export function officeDirectionFromVector(dx: number, dy: number, fallback: OfficeDirection = 's'): OfficeDirection {
  if (Math.abs(dx) < 0.001 && Math.abs(dy) < 0.001) return fallback;
  if (Math.abs(dx) >= Math.abs(dy)) {
    return dx >= 0 ? 'e' : 'w';
  }
  return dy >= 0 ? 's' : 'n';
}

export type DialogueTargetPoint = OfficePosition & {
  id: string;
  isUser: boolean;
};

export function describeDialogueTarget(
  user: DialogueTargetPoint | null,
  candidates: DialogueTargetPoint[],
  distanceLimit: number,
) {
  if (!user) return null;
  const availableCandidates = candidates
    .filter((candidate) => !candidate.isUser && candidate.id !== user.id)
    .map((candidate) => ({
      id: candidate.id,
      distance: officeDistance(user, candidate),
    }))
    .filter((candidate) => candidate.distance <= distanceLimit)
    .sort((left, right) => left.distance - right.distance);
  return availableCandidates[0] ?? null;
}

export function isDialogueActorLocked(agentId: string, dialogueAgentId: string | null) {
  return Boolean(dialogueAgentId && agentId === dialogueAgentId);
}

export function isSameOfficePosition(from: OfficePosition, to: OfficePosition, tolerance = 3) {
  return Math.abs(from.x - to.x) <= tolerance && Math.abs(from.y - to.y) <= tolerance;
}

export function canAgentStroll(datum: AgentOfficeDatum) {
  return !datum.isUser && datum.status === 'idle';
}

export function shouldReturnForStatus(datum: AgentOfficeDatum) {
  return datum.status === 'running' || datum.status === 'working';
}

export function canAgentIdleAct(datum: AgentOfficeDatum) {
  return !datum.isUser && datum.status === 'idle' && datum.mood !== '打瞌睡';
}

export function shouldClearBlockedIdleAction(actionMode: IdleAction | undefined, hasActionRoot: boolean) {
  return Boolean(actionMode || hasActionRoot);
}

export function isExecutiveAssistantDatum(datum: AgentOfficeDatum) {
  return datum.officeKind === 'company' && !datum.isUser;
}

export function actorUsesSeatedWorkstation(datum: AgentOfficeDatum) {
  return datum.officeKind !== 'company' && !datum.isUser && !canAgentStroll(datum);
}

export function isOfficeUserAgent(agent: ConversationAgent) {
  return agent.id === OFFICE_USER_AGENT_ID || agent.type === 'user';
}

export function isTextEditingElement(element: Element | null) {
  return element instanceof HTMLInputElement
    || element instanceof HTMLTextAreaElement
    || element instanceof HTMLSelectElement
    || (element instanceof HTMLElement && element.isContentEditable);
}

export function createOfficeCursorKeys(keyboard: Phaser.Input.Keyboard.KeyboardPlugin) {
  return keyboard.addKeys({
    up: Phaser.Input.Keyboard.KeyCodes.UP,
    down: Phaser.Input.Keyboard.KeyCodes.DOWN,
    left: Phaser.Input.Keyboard.KeyCodes.LEFT,
    right: Phaser.Input.Keyboard.KeyCodes.RIGHT,
    space: Phaser.Input.Keyboard.KeyCodes.SPACE,
    shift: Phaser.Input.Keyboard.KeyCodes.SHIFT,
  }, false) as Phaser.Types.Input.Keyboard.CursorKeys;
}

export type OfficeDialogueEnterAction = 'quick-dialogue' | 'open-chat' | 'none';

export function officeDialogueEnterKeyAction(
  key: Pick<Phaser.Input.Keyboard.Key, 'altKey' | 'shiftKey' | 'metaKey' | 'ctrlKey'>,
  hasDialogueTarget: boolean,
  isEditingText: boolean,
): OfficeDialogueEnterAction {
  if (!hasDialogueTarget || isEditingText) return 'none';
  if (key.shiftKey || key.ctrlKey) return 'none';
  return key.altKey || key.metaKey ? 'open-chat' : 'quick-dialogue';
}

export function createOfficeUserAgent(conversation: Conversation | null, ownerProfile?: OwnerProfile): ConversationAgent | null {
  if (!conversation) return null;
  return {
    id: OFFICE_USER_AGENT_ID,
    type: 'user',
    name: ownerProfile?.name?.trim() || '我',
    description: ownerProfile?.title?.trim() || '老板',
    joinedAt: conversation.createdAt || new Date(0).toISOString(),
    appearance: ownerProfile?.appearance?.trim() || 'style-01',
  };
}

export function officeAgents(conversation: Conversation | null, ownerProfile?: OwnerProfile) {
  const userAgent = createOfficeUserAgent(conversation, ownerProfile);
  return userAgent ? [userAgent, ...(conversation?.participants || [])] : conversation?.participants || [];
}

export function isExecutiveAssistantAgent(agent: ConversationAgent) {
  return agent.role === 'executive_assistant'
    || agent.type === 'executive_assistant'
    || agent.title?.trim() === '董事长助理';
}

export function officeAgentsWithAssistantFollower(
  conversation: Conversation | null,
  ownerProfile: OwnerProfile | undefined,
  assistantAgent: ConversationAgent | null,
) {
  const agents = officeAgents(conversation, ownerProfile);
  if (!conversation || conversation.kind === 'company' || !assistantAgent) return agents;
  if (agents.some((agent) => agent.id === assistantAgent.id || agent.employeeId === assistantAgent.employeeId)) return agents;
  return [agents[0], assistantAgent, ...agents.slice(1)].filter(Boolean);
}

export function officeSubmitConversationId(
  currentConversationId: string | undefined,
  companyConversationId: string | undefined,
  agentId: string,
  assistantAgentId: string | undefined,
) {
  if (companyConversationId && assistantAgentId && agentId === assistantAgentId) {
    return companyConversationId;
  }
  return currentConversationId;
}

export function buildAgentData(
  agents: ConversationAgent[],
  officeKind: 'team' | 'company',
  items: TimelineItem[],
  agentItemsById: Record<string, TimelineItem[]>,
  agentRunningRunById: Record<string, string>,
  runningRunByAgent: Record<string, string>,
  officeSelectedAgentId: string,
  contextUsage: ContextUsage | null,
  agentContextUsage: Record<string, ContextUsage>,
  options: OfficeSpeechBubbleOptions = {},
): AgentOfficeDatum[] {
  const fallbackConversationTokenText = contextUsage
    ? `${contextUsage.input + contextUsage.output} tokens，剩余 ${Math.round(contextUsage.tokensLeftPercent)}%`
    : '';
  return agents.map((agent, index) => {
    const isUserAgent = isOfficeUserAgent(agent);
    const datumOfficeKind = officeKind === 'team' && isExecutiveAssistantAgent(agent) ? 'company' : officeKind;
    const usage = agentContextUsage[agent.id];
    const tokenText = usage
      ? `${usage.input + usage.output} tokens，剩余 ${Math.round(usage.tokensLeftPercent)}%`
      : fallbackConversationTokenText
        ? `暂无个人统计，会话 ${fallbackConversationTokenText}`
        : '暂无个人 token 统计';
    const agentSourceItems = agentItemsById[agent.id] || items;
    const agentItems = agentSourceItems.filter((item) => {
      if (isUserAgent) {
        return item.kind === 'message' && item.role === 'user';
      }
      if (item.kind === 'message') {
        return item.role === 'assistant' && item.agentId === agent.id;
      }
      return itemAgentId(item) === agent.id;
    });
    const latest = [...agentItems].reverse().find((item) => item.kind !== 'status' || item.text.trim());
    const hasRunningTool = agentItems.some((item) => item.kind === 'tool' && item.status === 'running');
    const runningRunId = officeAgentRunningRunId(runningRunByAgent, agentRunningRunById, agent.id);
    const status: AgentOfficeStatus = runningRunId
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
    const latestThought = isUserAgent ? { text: '', key: '' } : latestAgentThought(agentSourceItems, agent.id);
    const latestSpeech = isUserAgent ? latestUserSpeechEvent(agentSourceItems, options.speechFreshAfter) : latestAgentSpeechEvent(agentSourceItems, agent.id, options.speechFreshAfter);
    return {
      agent,
      officeKind: datumOfficeKind,
      isUser: isUserAgent,
      status,
      work: compactText(latest ? summarizeItem(latest) : agent.description || mood, 34),
      thinking: latestThought.text,
      thinkingKey: latestThought.key,
      speech: latestSpeech.text,
      speechKey: latestSpeech.key,
      activityCount: agentItems.length,
      tokenText,
      mood,
    };
  });
}

export function buildMailEvents(items: TimelineItem[]): MailEvent[] {
  return items.flatMap((item) => {
    if (item.kind !== 'tool' || item.name !== 'send_message') return [];
    const targetId = targetIdFromSendMessage(item);
    if (!targetId || /^G\d{4}$/i.test(targetId)) return [];
    return [{
      id: item.toolCallId,
      fromAgentId: itemAgentId(item),
      targetId,
    }];
  }).slice(-4);
}

export function teamWorkstationIndex(data: AgentOfficeDatum[], datumIndex: number) {
  let workstationIndex = 0;
  for (let index = 0; index < datumIndex; index += 1) {
    const datum = data[index];
    if (datum.officeKind !== 'company' && !datum.isUser) {
      workstationIndex += 1;
    }
  }
  return workstationIndex;
}

export function actorHasTeamWorkstation(datum: AgentOfficeDatum) {
  return datum.officeKind !== 'company' && !datum.isUser;
}

export function targetIdFromSendMessage(item: TimelineItem) {
  if (item.kind !== 'tool') return '';
  const fromArguments = String(item.arguments.target_id || '').trim();
  if (fromArguments) return fromArguments;
  const summary = item.resultSummary || '';
  const match = summary.match(/已发送给\s*([^，,\s]+)/) || summary.match(/已向\s*([^，,\s]+)\s*发送消息/);
  return match?.[1]?.trim() || '';
}

export function statusLabel(status: AgentOfficeStatus) {
  if (status === 'running') return '努力工作';
  if (status === 'selected') return '已选中';
  if (status === 'working') return '处理中';
  return '待命';
}

export function statusColor(status: AgentOfficeStatus) {
  if (status === 'running') return 0xd9543c;
  if (status === 'selected') return 0x5fa95b;
  if (status === 'working') return 0xd09b42;
  return 0x4f82bd;
}

export function workstationState(datum: AgentOfficeDatum): WorkstationState {
  if (datum.status === 'running') return 'working';
  if (datum.status === 'selected') return 'selected';
  if (datum.status === 'working') return 'thinking';
  if (datum.status === 'idle' && datum.mood === '打瞌睡') return 'sleeping';
  if (datum.status === 'idle' && datum.mood === '喝咖啡') return 'coffee';
  if (datum.status === 'idle' && (datum.mood === '思考中' || datum.mood === '发呆')) return 'daze';
  if (datum.status === 'idle' && datum.mood === '听音乐') return 'loafing';
  if (datum.status === 'idle' && datum.mood === '整理桌面') return 'tidying';
  return 'idle';
}

export function workstationImageKey(datum: AgentOfficeDatum, index: number) {
  const customKey = customAppearanceTextureKey(datum.agent);
  if (customKey) return customKey;
  const appearance = agentAppearance(datum.agent, index);
  return `workstation-person-${workstationPersonAssetKey(appearance, workstationState(datum))}`;
}

export function workstationDeskFrontImageKey(datum: AgentOfficeDatum, index: number) {
  const appearance = agentAppearance(datum.agent, index);
  const key = workstationDeskFrontAssetKey(appearance);
  return key ? `workstation-desk-front-${key}` : '';
}

export function workstationAnimationFrameKeys(datum: AgentOfficeDatum, index: number) {
  const customKey = customAppearanceTextureKey(datum.agent);
  if (customKey) return [customKey];
  const appearance = agentAppearance(datum.agent, index);
  const state = workstationState(datum);
  const animatedFrames = WORKSTATION_PERSON_ANIMATION_FRAMES[appearance]?.[state];
  const availableAnimatedFrames = animatedFrames?.filter((key) => WORKSTATION_PERSON_ASSETS[key]);
  if (availableAnimatedFrames?.length) {
    return uniqueTextureKeys(availableAnimatedFrames.map((key) => `workstation-person-${key}`));
  }
  const primaryKey = workstationPersonAssetKey(appearance, state);
  const frames = [primaryKey];
  if (state === 'working') frames.push(workstationPersonAssetKey(appearance, 'thinking'));
  if (state === 'thinking') frames.push(workstationPersonAssetKey(appearance, 'working'));
  if (state === 'sleeping') frames.push(workstationPersonAssetKey(appearance, 'idle'));
  if (state === 'loafing') frames.push(workstationPersonAssetKey(appearance, 'idle'));
  if (state === 'coffee') frames.push(workstationPersonAssetKey(appearance, 'idle'));
  if (state === 'daze') frames.push(workstationPersonAssetKey(appearance, 'idle'));
  if (state === 'tidying') frames.push(workstationPersonAssetKey(appearance, 'working'), workstationPersonAssetKey(appearance, 'thinking'), workstationPersonAssetKey(appearance, 'idle'));
  return uniqueTextureKeys(frames.map((key) => `workstation-person-${key}`));
}

export function characterImageKey(datum: AgentOfficeDatum, index: number, pose: CharacterPose = 'standing') {
  const customKey = customAppearanceTextureKey(datum.agent);
  if (customKey) return customKey;
  const appearance = agentAppearance(datum.agent, index);
  return `character-${characterAssetKey(appearance, pose)}`;
}

export function characterAnimationFrameKeys(datum: AgentOfficeDatum, index: number, pose: CharacterPose = 'standing') {
  const customKey = customAppearanceTextureKey(datum.agent);
  if (customKey) return [customKey];
  const appearance = agentAppearance(datum.agent, index);
  const action = characterActionFromPose(pose);
  return uniqueTextureKeys(characterAnimationDefinition(appearance, action, CHARACTER_ANIMATION_MANIFEST).keys);
}

export function characterImageFlipX(datum: AgentOfficeDatum, index: number, pose: CharacterPose = 'standing') {
  if (customAppearanceTextureKey(datum.agent)) return false;
  const appearance = agentAppearance(datum.agent, index);
  const action = characterActionFromPose(pose);
  return characterAnimationDefinition(appearance, action, CHARACTER_ANIMATION_MANIFEST).flipX ?? characterAssetFlipX(appearance, pose);
}

function uniqueTextureKeys(keys: string[]) {
  return keys.filter((key, index) => keys.indexOf(key) === index);
}

function customAppearanceImage(agent: ConversationAgent) {
  return agent.customAppearanceImage?.trim() || '';
}

function customAppearanceTextureKey(agent: ConversationAgent) {
  const image = customAppearanceImage(agent);
  if (!image) return '';
  return `custom-appearance-${hashString(`${agent.id}|${image}`)}`;
}

function customAppearanceTextureEntries(data: AgentOfficeDatum[]) {
  const entries = new Map<string, string>();
  data.forEach((datum) => {
    const key = customAppearanceTextureKey(datum.agent);
    const image = customAppearanceImage(datum.agent);
    if (key && image) entries.set(key, image);
  });
  return Array.from(entries.entries());
}

function hashString(value: string) {
  let hash = 2166136261;
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(36);
}

function directionalPose(basePose: CharacterBasePose, direction: OfficeDirection): CharacterPose {
  if (basePose === 'scolded' || basePose === 'working' || basePose === 'drowsy') return basePose;
  return `${basePose}-${direction}`;
}

function parseDirectionalPose(pose: CharacterPose): { basePose: CharacterBasePose; direction?: OfficeDirection } {
  const direction = OFFICE_DIRECTIONS.find((item) => pose.endsWith(`-${item}`));
  if (!direction) return { basePose: pose as CharacterBasePose };
  return {
    basePose: pose.slice(0, -direction.length - 1) as CharacterBasePose,
    direction,
  };
}

type CharacterVisualMetric = {
  width: number;
  top: number;
  height: number;
  bottom: number;
};

type SpriteVisualBounds = {
  width: number;
  top: number;
  bottom: number;
};

const CHARACTER_VISUAL_TARGET: Record<CharacterBasePose, CharacterVisualMetric> = {
  standing: { width: 169, top: 43, height: 413, bottom: 456 },
  walking: { width: 182, top: 66, height: 365, bottom: 431 },
  'walking-step': { width: 182, top: 66, height: 365, bottom: 431 },
  working: { width: 169, top: 43, height: 413, bottom: 456 },
  drowsy: { width: 169, top: 43, height: 413, bottom: 456 },
  scolded: { width: 169, top: 43, height: 413, bottom: 456 },
};

const CHARACTER_Q_VISUAL_METRIC: CharacterVisualMetric = { width: 140, top: 40, height: 180, bottom: 220 };
const CHARACTER_Q_VISUAL_METRICS: Record<string, CharacterVisualMetric> = {
  'assistant-01': { width: 92, top: 28, height: 198, bottom: 226 },
  'assistant-02': { width: 96, top: 28, height: 198, bottom: 226 },
  'assistant-03': { width: 90, top: 28, height: 198, bottom: 226 },
  'assistant-04': { width: 75, top: 28, height: 198, bottom: 226 },
  'assistant-05': { width: 73, top: 38, height: 199, bottom: 237 },
  'assistant-06': { width: 83, top: 38, height: 199, bottom: 237 },
  'assistant-07': { width: 74, top: 38, height: 199, bottom: 237 },
  'chairman-01': { width: 75, top: 28, height: 198, bottom: 226 },
  'chairman-02': { width: 90, top: 28, height: 198, bottom: 226 },
  'chairman-03': { width: 70, top: 28, height: 198, bottom: 226 },
  'chairman-04': { width: 86, top: 34, height: 203, bottom: 237 },
  'chairman-05': { width: 79, top: 34, height: 203, bottom: 237 },
  'chairman-06': { width: 110, top: 34, height: 203, bottom: 237 },
  'style-01': { width: 84, top: 28, height: 198, bottom: 226 },
  'style-02': { width: 90, top: 28, height: 198, bottom: 226 },
  'style-03': { width: 78, top: 28, height: 198, bottom: 226 },
  'style-04': { width: 73, top: 28, height: 198, bottom: 226 },
  'style-05': { width: 71, top: 28, height: 198, bottom: 226 },
  'style-06': { width: 81, top: 28, height: 198, bottom: 226 },
  'style-07': { width: 81, top: 28, height: 198, bottom: 226 },
  'style-08': { width: 70, top: 28, height: 198, bottom: 226 },
};
const CHARACTER_Q_VISUAL_TARGET: CharacterVisualMetric = { width: 100, top: 88, height: 140, bottom: 220 };

// 这些数值来自各 PNG 的非透明像素边界，用于避免透明画布放大人物点击区。
const CHARACTER_VISUAL_METRICS: Record<string, CharacterVisualMetric> = {
  'assistant-01-standing': { width: 121, top: 43, height: 413, bottom: 456 },
  'assistant-01-walking': { width: 139, top: 43, height: 413, bottom: 456 },
  'assistant-01-walking-e': { width: 178, top: 43, height: 413, bottom: 456 },
  'assistant-01-walking-s': { width: 139, top: 43, height: 413, bottom: 456 },
  'assistant-01-walking-w': { width: 178, top: 43, height: 413, bottom: 456 },
  'assistant-01-walking-n': { width: 137, top: 43, height: 413, bottom: 456 },
  'assistant-01-walking-step': { width: 139, top: 43, height: 413, bottom: 456 },
  'assistant-01-scolded': { width: 131, top: 43, height: 413, bottom: 456 },
  'assistant-02-standing': { width: 160, top: 34, height: 430, bottom: 464 },
  'assistant-02-walking': { width: 160, top: 34, height: 430, bottom: 464 },
  'assistant-02-walking-e': { width: 206, top: 34, height: 430, bottom: 464 },
  'assistant-02-walking-n': { width: 168, top: 34, height: 430, bottom: 464 },
  'assistant-02-walking-s': { width: 144, top: 34, height: 430, bottom: 464 },
  'assistant-02-walking-w': { width: 190, top: 34, height: 430, bottom: 464 },
  'assistant-02-walking-step': { width: 169, top: 34, height: 430, bottom: 464 },
  'assistant-02-scolded': { width: 165, top: 34, height: 430, bottom: 464 },
  'assistant-03-standing': { width: 142, top: 34, height: 430, bottom: 464 },
  'assistant-03-walking': { width: 142, top: 34, height: 430, bottom: 464 },
  'assistant-03-walking-e': { width: 176, top: 34, height: 430, bottom: 464 },
  'assistant-03-walking-n': { width: 145, top: 34, height: 430, bottom: 464 },
  'assistant-03-walking-s': { width: 142, top: 34, height: 430, bottom: 464 },
  'assistant-03-walking-w': { width: 159, top: 34, height: 430, bottom: 464 },
  'assistant-03-walking-step': { width: 142, top: 34, height: 430, bottom: 464 },
  'assistant-03-scolded': { width: 151, top: 34, height: 430, bottom: 464 },
  'assistant-04-standing': { width: 163, top: 34, height: 430, bottom: 464 },
  'assistant-04-walking': { width: 163, top: 34, height: 430, bottom: 464 },
  'assistant-04-walking-e': { width: 170, top: 34, height: 430, bottom: 464 },
  'assistant-04-walking-n': { width: 128, top: 34, height: 430, bottom: 464 },
  'assistant-04-walking-s': { width: 142, top: 34, height: 430, bottom: 464 },
  'assistant-04-walking-w': { width: 158, top: 34, height: 430, bottom: 464 },
  'assistant-04-walking-step': { width: 152, top: 34, height: 430, bottom: 464 },
  'assistant-04-scolded': { width: 141, top: 34, height: 430, bottom: 464 },
  'assistant-05-standing': { width: 185, top: 66, height: 414, bottom: 480 },
  'assistant-05-walking': { width: 80, top: 29, height: 208, bottom: 237 },
  'assistant-05-walking-e': { width: 82, top: 36, height: 201, bottom: 237 },
  'assistant-05-walking-s': { width: 85, top: 31, height: 206, bottom: 237 },
  'assistant-05-walking-w': { width: 82, top: 36, height: 201, bottom: 237 },
  'assistant-05-walking-n': { width: 75, top: 36, height: 201, bottom: 237 },
  'assistant-05-walking-step': { width: 80, top: 29, height: 208, bottom: 237 },
  'assistant-05-scolded': { width: 87, top: 43, height: 194, bottom: 237 },
  'assistant-06-standing': { width: 211, top: 66, height: 414, bottom: 480 },
  'assistant-06-walking': { width: 79, top: 32, height: 205, bottom: 237 },
  'assistant-06-walking-e': { width: 83, top: 36, height: 201, bottom: 237 },
  'assistant-06-walking-s': { width: 82, top: 35, height: 202, bottom: 237 },
  'assistant-06-walking-w': { width: 83, top: 36, height: 201, bottom: 237 },
  'assistant-06-walking-n': { width: 77, top: 36, height: 201, bottom: 237 },
  'assistant-06-walking-step': { width: 79, top: 32, height: 205, bottom: 237 },
  'assistant-06-scolded': { width: 79, top: 41, height: 196, bottom: 237 },
  'assistant-07-standing': { width: 158, top: 66, height: 414, bottom: 480 },
  'assistant-07-walking': { width: 83, top: 32, height: 205, bottom: 237 },
  'assistant-07-walking-e': { width: 87, top: 35, height: 202, bottom: 237 },
  'assistant-07-walking-s': { width: 84, top: 35, height: 202, bottom: 237 },
  'assistant-07-walking-w': { width: 87, top: 35, height: 202, bottom: 237 },
  'assistant-07-walking-n': { width: 82, top: 36, height: 201, bottom: 237 },
  'assistant-07-walking-step': { width: 83, top: 32, height: 205, bottom: 237 },
  'assistant-07-scolded': { width: 77, top: 43, height: 194, bottom: 237 },
  'chairman-01-standing': { width: 142, top: 34, height: 430, bottom: 464 },
  'chairman-01-walking': { width: 142, top: 34, height: 430, bottom: 464 },
  'chairman-01-walking-e': { width: 193, top: 34, height: 430, bottom: 464 },
  'chairman-01-walking-n': { width: 156, top: 34, height: 430, bottom: 464 },
  'chairman-01-walking-s': { width: 160, top: 34, height: 430, bottom: 464 },
  'chairman-01-walking-w': { width: 178, top: 34, height: 430, bottom: 464 },
  'chairman-01-walking-step': { width: 163, top: 34, height: 430, bottom: 464 },
  'chairman-01-scolded': { width: 144, top: 34, height: 430, bottom: 464 },
  'chairman-02-standing': { width: 146, top: 34, height: 430, bottom: 464 },
  'chairman-02-walking': { width: 146, top: 34, height: 430, bottom: 464 },
  'chairman-02-walking-e': { width: 180, top: 34, height: 430, bottom: 464 },
  'chairman-02-walking-n': { width: 143, top: 34, height: 430, bottom: 464 },
  'chairman-02-walking-s': { width: 135, top: 34, height: 430, bottom: 464 },
  'chairman-02-walking-w': { width: 177, top: 34, height: 430, bottom: 464 },
  'chairman-02-walking-step': { width: 134, top: 34, height: 430, bottom: 464 },
  'chairman-02-scolded': { width: 123, top: 34, height: 430, bottom: 464 },
  'chairman-03-standing': { width: 143, top: 34, height: 430, bottom: 464 },
  'chairman-03-walking': { width: 143, top: 34, height: 430, bottom: 464 },
  'chairman-03-walking-e': { width: 178, top: 34, height: 430, bottom: 464 },
  'chairman-03-walking-n': { width: 158, top: 34, height: 430, bottom: 464 },
  'chairman-03-walking-s': { width: 161, top: 34, height: 430, bottom: 464 },
  'chairman-03-walking-w': { width: 173, top: 34, height: 430, bottom: 464 },
  'chairman-03-walking-step': { width: 137, top: 34, height: 430, bottom: 464 },
  'chairman-03-scolded': { width: 120, top: 34, height: 430, bottom: 464 },
  'chairman-04-standing': { width: 243, top: 60, height: 420, bottom: 480 },
  'chairman-04-walking': { width: 96, top: 28, height: 209, bottom: 237 },
  'chairman-04-walking-e': { width: 99, top: 31, height: 206, bottom: 237 },
  'chairman-04-walking-s': { width: 96, top: 30, height: 207, bottom: 237 },
  'chairman-04-walking-w': { width: 99, top: 31, height: 206, bottom: 237 },
  'chairman-04-walking-n': { width: 94, top: 32, height: 205, bottom: 237 },
  'chairman-04-walking-step': { width: 96, top: 28, height: 209, bottom: 237 },
  'chairman-04-scolded': { width: 110, top: 40, height: 197, bottom: 237 },
  'chairman-05-standing': { width: 176, top: 60, height: 420, bottom: 480 },
  'chairman-05-walking': { width: 73, top: 31, height: 206, bottom: 237 },
  'chairman-05-walking-e': { width: 77, top: 32, height: 205, bottom: 237 },
  'chairman-05-walking-s': { width: 73, top: 32, height: 205, bottom: 237 },
  'chairman-05-walking-w': { width: 77, top: 32, height: 205, bottom: 237 },
  'chairman-05-walking-n': { width: 72, top: 32, height: 205, bottom: 237 },
  'chairman-05-walking-step': { width: 73, top: 31, height: 206, bottom: 237 },
  'chairman-05-scolded': { width: 74, top: 38, height: 199, bottom: 237 },
  'chairman-06-standing': { width: 237, top: 60, height: 420, bottom: 480 },
  'chairman-06-walking': { width: 105, top: 23, height: 214, bottom: 237 },
  'chairman-06-walking-e': { width: 107, top: 31, height: 206, bottom: 237 },
  'chairman-06-walking-s': { width: 106, top: 25, height: 212, bottom: 237 },
  'chairman-06-walking-w': { width: 107, top: 31, height: 206, bottom: 237 },
  'chairman-06-walking-n': { width: 101, top: 32, height: 205, bottom: 237 },
  'chairman-06-walking-step': { width: 105, top: 23, height: 214, bottom: 237 },
  'chairman-06-scolded': { width: 108, top: 36, height: 201, bottom: 237 },
  'style-01-standing': { width: 169, top: 43, height: 413, bottom: 456 },
  'style-02-standing': { width: 170, top: 52, height: 405, bottom: 457 },
  'style-03-standing': { width: 154, top: 51, height: 400, bottom: 451 },
  'style-04-standing': { width: 144, top: 52, height: 385, bottom: 437 },
  'style-05-standing': { width: 152, top: 48, height: 413, bottom: 461 },
  'style-06-standing': { width: 171, top: 46, height: 410, bottom: 456 },
  'style-07-standing': { width: 162, top: 57, height: 389, bottom: 446 },
  'style-08-standing': { width: 153, top: 37, height: 429, bottom: 466 },
  'style-01-walking': { width: 182, top: 66, height: 365, bottom: 431 },
  'style-02-walking': { width: 185, top: 66, height: 365, bottom: 431 },
  'style-03-walking': { width: 180, top: 66, height: 365, bottom: 431 },
  'style-04-walking': { width: 185, top: 66, height: 365, bottom: 431 },
  'style-05-walking': { width: 178, top: 66, height: 365, bottom: 431 },
  'style-06-walking': { width: 186, top: 66, height: 365, bottom: 431 },
  'style-07-walking': { width: 189, top: 66, height: 365, bottom: 431 },
  'style-08-walking': { width: 165, top: 66, height: 365, bottom: 431 },
  'style-01-walking-e': { width: 182, top: 53, height: 363, bottom: 416 },
  'style-01-walking-s': { width: 136, top: 71, height: 329, bottom: 400 },
  'style-01-walking-w': { width: 182, top: 53, height: 363, bottom: 416 },
  'style-01-walking-n': { width: 132, top: 67, height: 346, bottom: 413 },
  'style-02-walking-n': { width: 141, top: 63, height: 376, bottom: 439 },
  'style-02-walking-e': { width: 201, top: 64, height: 382, bottom: 446 },
  'style-02-walking-s': { width: 185, top: 66, height: 365, bottom: 431 },
  'style-02-walking-w': { width: 201, top: 64, height: 382, bottom: 446 },
  'style-02-walking-step': { width: 162, top: 53, height: 354, bottom: 407 },
  'style-03-walking-n': { width: 133, top: 71, height: 363, bottom: 434 },
  'style-03-walking-e': { width: 183, top: 76, height: 350, bottom: 426 },
  'style-03-walking-s': { width: 180, top: 66, height: 365, bottom: 431 },
  'style-03-walking-w': { width: 183, top: 76, height: 350, bottom: 426 },
  'style-04-walking-n': { width: 142, top: 63, height: 366, bottom: 429 },
  'style-04-walking-e': { width: 190, top: 54, height: 372, bottom: 426 },
  'style-04-walking-s': { width: 185, top: 66, height: 365, bottom: 431 },
  'style-04-walking-w': { width: 190, top: 54, height: 372, bottom: 426 },
  'style-05-walking-n': { width: 139, top: 67, height: 378, bottom: 445 },
  'style-05-walking-e': { width: 166, top: 64, height: 364, bottom: 428 },
  'style-05-walking-s': { width: 178, top: 66, height: 365, bottom: 431 },
  'style-05-walking-w': { width: 166, top: 64, height: 364, bottom: 428 },
  'style-06-walking-n': { width: 144, top: 71, height: 359, bottom: 430 },
  'style-06-walking-e': { width: 158, top: 71, height: 359, bottom: 430 },
  'style-06-walking-s': { width: 186, top: 66, height: 365, bottom: 431 },
  'style-06-walking-w': { width: 158, top: 71, height: 359, bottom: 430 },
  'style-07-walking-n': { width: 144, top: 72, height: 357, bottom: 429 },
  'style-07-walking-e': { width: 182, top: 64, height: 362, bottom: 426 },
  'style-07-walking-s': { width: 189, top: 66, height: 365, bottom: 431 },
  'style-07-walking-w': { width: 182, top: 64, height: 362, bottom: 426 },
  'style-08-walking-n': { width: 144, top: 60, height: 377, bottom: 437 },
  'style-08-walking-e': { width: 164, top: 69, height: 365, bottom: 434 },
  'style-08-walking-s': { width: 165, top: 66, height: 365, bottom: 431 },
  'style-08-walking-w': { width: 164, top: 69, height: 365, bottom: 434 },
  'style-01-walking-step': { width: 160, top: 46, height: 413, bottom: 459 },
  'style-01-scolded': { width: 166, top: 48, height: 404, bottom: 452 },
};

const WORKSTATION_VISUAL_BOUNDS: Record<string, SpriteVisualBounds> = {
  'style-01': { width: 345, top: 79, bottom: 460 },
  'style-02': { width: 346, top: 93, bottom: 461 },
  'style-03': { width: 327, top: 96, bottom: 460 },
  'style-04': { width: 338, top: 77, bottom: 460 },
  'style-05': { width: 339, top: 55, bottom: 435 },
  'style-06': { width: 327, top: 66, bottom: 435 },
  'style-07': { width: 327, top: 67, bottom: 435 },
  'style-08': { width: 334, top: 65, bottom: 435 },
};

function characterVisualMetric(appearance: string, pose: CharacterPose) {
  if (CHARACTER_ANIMATION_MANIFEST[appearance]) return CHARACTER_Q_VISUAL_METRICS[appearance] || CHARACTER_Q_VISUAL_METRIC;
  return CHARACTER_VISUAL_METRICS[characterAssetKey(appearance, pose)] || CHARACTER_VISUAL_TARGET[parseDirectionalPose(pose).basePose];
}

function roleAppearanceUsesMirroredEastWalking(appearance: string) {
  return appearance !== ASSISTANT_APPEARANCE_ID && (appearance.startsWith('assistant-') || appearance.startsWith('chairman-'));
}

function workstationAssetKey(appearance: string, state: WorkstationState) {
  const exactKey = `${appearance}-${state}`;
  if (WORKSTATION_ASSETS[exactKey]) return exactKey;
  const ownIdleKey = `${appearance}-idle`;
  return WORKSTATION_ASSETS[ownIdleKey] ? ownIdleKey : 'empty';
}

function workstationPersonAssetKey(appearance: string, state: WorkstationState) {
  const exactKey = `${appearance}-${state}`;
  if (WORKSTATION_PERSON_ASSETS[exactKey]) return exactKey;
  const ownIdleKey = `${appearance}-idle`;
  return WORKSTATION_PERSON_ASSETS[ownIdleKey] ? ownIdleKey : 'empty';
}

function workstationDeskFrontAssetKey(appearance: string) {
  return WORKSTATION_DESK_FRONT_ASSETS[appearance] ? appearance : '';
}

function characterAssetKey(appearance: string, pose: CharacterPose) {
  void pose;
  if (CHARACTER_ASSETS[`${appearance}-standing`]) return `${appearance}-standing`;
  return 'style-01-standing';
}

function characterAssetFlipX(appearance: string, pose: CharacterPose) {
  const { direction } = parseDirectionalPose(pose);
  void appearance;
  if (!direction) return false;
  return direction === 'e';
}

function characterQSpriteScaleMultiplier(appearance: string, pose: CharacterPose) {
  const { basePose, direction } = parseDirectionalPose(pose);
  if (appearance === 'style-02' && (basePose === 'walking' || basePose === 'walking-step') && (direction === 'e' || direction === 'w')) {
    return 0.92;
  }
  if (appearance.startsWith('chairman-')) {
    return 1.06;
  }
  return 1;
}

export function characterSpriteVisual(datum: AgentOfficeDatum, index: number, pose: CharacterPose) {
  const appearance = agentAppearance(datum.agent, index);
  const basePose = parseDirectionalPose(pose).basePose;
  const usesQSprite = Boolean(CHARACTER_ANIMATION_MANIFEST[appearance]);
  const target = usesQSprite
    ? CHARACTER_Q_VISUAL_TARGET
    : roleAppearanceUsesMirroredEastWalking(appearance) && (basePose === 'walking' || basePose === 'walking-step')
      ? CHARACTER_VISUAL_TARGET.standing
      : CHARACTER_VISUAL_TARGET[basePose];
  const metric = characterVisualMetric(appearance, pose);
  const appearanceScale = usesQSprite
    ? 1
    : appearance.startsWith('assistant-')
      ? ASSISTANT_CHARACTER_SCALE_MULTIPLIER
      : appearance.startsWith('chairman-')
        ? CHAIRMAN_CHARACTER_SCALE_MULTIPLIER
        : 1;
  const qSpriteScale = usesQSprite ? characterQSpriteScaleMultiplier(appearance, pose) : 1;
  const scale = (usesQSprite ? 1 : CHARACTER_SPRITE_SCALE) * (target.height / metric.height) * appearanceScale * qSpriteScale;
  const originOffset = CHARACTER_SPRITE_ORIGIN_Y * (usesQSprite ? CHARACTER_Q_SPRITE_CANVAS_SIZE : CHARACTER_SPRITE_CANVAS_SIZE);
  const sceneFootY = CHARACTER_SPRITE_Y + (
    CHARACTER_VISUAL_TARGET.standing.bottom - CHARACTER_SPRITE_ORIGIN_Y * CHARACTER_SPRITE_CANVAS_SIZE
  ) * CHARACTER_SPRITE_SCALE;
  const targetBottomY = usesQSprite ? sceneFootY : CHARACTER_SPRITE_Y + (target.bottom - originOffset) * CHARACTER_SPRITE_SCALE;
  const y = targetBottomY - (metric.bottom - originOffset) * scale;
  const top = y + (metric.top - originOffset) * scale;
  const bottom = y + (metric.bottom - originOffset) * scale;
  return { scale, y, width: metric.width * scale, top, bottom };
}

export function characterNameLabelY(datum: AgentOfficeDatum, index: number) {
  return Math.floor(characterSpriteVisual(datum, index, 'standing').top - CHARACTER_NAME_LABEL_GAP);
}

function workstationVisualBounds(appearance: string) {
  return WORKSTATION_VISUAL_BOUNDS[appearance] || WORKSTATION_VISUAL_BOUNDS['style-01'];
}

export function workstationPersonScale(_appearance: string) {
  return CHARACTER_SPRITE_SCALE;
}

function workstationHitBounds(datum: AgentOfficeDatum, index: number) {
  const appearance = agentAppearance(datum.agent, index);
  const metric = workstationVisualBounds(appearance);
  const originOffset = CHARACTER_SPRITE_ORIGIN_Y * CHARACTER_SPRITE_CANVAS_SIZE;
  const y = 6;
  const scale = workstationPersonScale(appearance);
  return {
    width: metric.width * scale,
    top: y + (metric.top - originOffset) * scale,
    bottom: y + (metric.bottom - originOffset) * scale,
  };
}

function applyActorHitArea(root: Phaser.GameObjects.Container, bounds: { width: number; top: number; bottom: number }) {
  const width = Math.max(1, Math.ceil(bounds.width));
  const top = Math.floor(bounds.top);
  const height = Math.max(1, Math.ceil(bounds.bottom - bounds.top));
  const hitArea = new Phaser.Geom.Rectangle(-width / 2, top, width, height);
  root.setSize(width, height);
  if (root.input) {
    root.input.hitArea = hitArea;
    root.input.hitAreaCallback = Phaser.Geom.Rectangle.Contains;
  } else {
    root.setInteractive(hitArea, Phaser.Geom.Rectangle.Contains);
  }
}

export function actorVisualKey(datum: AgentOfficeDatum, index: number) {
  return [
    datum.officeKind,
    datum.isUser ? 'user' : 'agent',
    characterAnimationFrameKeys(datum, index, 'standing')[0],
    customAppearanceTextureKey(datum.agent),
    agentName(datum.agent),
    agentRole(datum.agent),
  ].join('|');
}

export function agentRole(agent: ConversationAgent) {
  const title = agent.title?.trim();
  if (title) return title;
  return agent.type?.trim() || '成员';
}

export function officeDisplayRole(datum: AgentOfficeDatum) {
  if (datum.isUser) return datum.agent.description?.trim() || '老板';
  return agentRole(datum.agent);
}

export function officeProjectName(workspacePath: string) {
  const cleaned = workspacePath.trim().replace(/[\\/]+$/, '');
  if (!cleaned) return '未命名项目';
  const parts = cleaned.split(/[\\/]+/);
  return parts.at(-1) || cleaned;
}

export function officeTeamName(conversation: Conversation) {
  return conversation.team?.name?.trim() || conversation.team?.templateId || '未指定团队';
}

export function officeTeamMeta(conversation: Conversation) {
  const agents = (conversation.participants || [])
    .map((agent) => agent.name?.trim() || agent.id)
    .filter(Boolean);
  return agents.length > 0 ? agents.join('、') : conversation.team?.description?.trim() || '暂无员工';
}

export function groupConversationsByProject(conversations: Conversation[]) {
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

export function companyDirectoryContactKey(conversationId: string, agentId: string) {
  return `${conversationId}:${agentId}`;
}

function companyDirectoryTeamKey(groupKey: string, conversation: Conversation, teamName: string) {
  const teamId = conversation.teamId?.trim() || conversation.team?.templateId?.trim() || conversation.id;
  return `${groupKey}:${teamName}:${teamId}`;
}

function teamGroupContact(conversation: Conversation, projectName: string, teamName: string): CompanyDirectoryContact {
  return {
    key: companyDirectoryContactKey(conversation.id, 'group'),
    conversationId: conversation.id,
    agent: {
      id: 'group',
      type: 'group',
      name: '团队群聊',
      title: '项目团队群聊',
      role: 'group',
      description: '团队所有成员都能看到的群聊',
      joinedAt: conversation.createdAt,
    },
    appearance: 'style-01',
    projectName,
    teamName,
    isAssistant: false,
    isLeader: false,
    isGroup: true,
  };
}

export function buildCompanyDirectoryGroups(conversations: Conversation[]) {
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
          isGroup: false,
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
    const teamKey = companyDirectoryTeamKey(groupKey, conversation, teamName);
    const team = group.teamMap.get(teamKey) || {
      key: teamKey,
      label: teamName,
      contacts: [teamGroupContact(conversation, projectName, teamName)],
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
        isGroup: false,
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
          contacts: team.contacts.sort((a, b) => Number(b.isGroup) - Number(a.isGroup) || Number(b.isLeader) - Number(a.isLeader) || agentName(a.agent).localeCompare(agentName(b.agent), 'zh-Hans-CN')),
        }))
        .sort((a, b) => a.label.localeCompare(b.label, 'zh-Hans-CN')),
    })),
  ];
}

export function firstCompanyDirectoryContact(groups: CompanyDirectoryGroup[]) {
  for (const group of groups) {
    for (const team of group.teams) {
      if (team.contacts.length > 0) return team.contacts[0];
    }
  }
  return null;
}

export function findCompanyDirectoryContactByKey(groups: CompanyDirectoryGroup[], key: string | null | undefined) {
  const normalizedKey = key?.trim();
  if (!normalizedKey) return null;
  for (const group of groups) {
    for (const team of group.teams) {
      const contact = team.contacts.find((item) => item.key === normalizedKey);
      if (contact) return contact;
    }
  }
  return null;
}

export function findCompanyDirectoryContact(
  groups: CompanyDirectoryGroup[],
  conversationId: string | null | undefined,
  agentId: string | null | undefined,
) {
  if (!conversationId || !agentId) return null;
  for (const group of groups) {
    for (const team of group.teams) {
      const contact = team.contacts.find((item) => item.conversationId === conversationId && item.agent.id === agentId);
      if (contact) return contact;
    }
  }
  return null;
}

export function companyDirectoryGroupCount(group: CompanyDirectoryGroup) {
  return group.teams.reduce((total, team) => total + team.contacts.length, 0);
}

export function companyDirectoryTotal(groups: CompanyDirectoryGroup[]) {
  return groups.reduce((total, group) => total + companyDirectoryGroupCount(group), 0);
}

export function officeShouldShowTeamListEntry(officeKind: 'team' | 'company') {
  return officeKind !== 'company';
}

export function companyContactSpriteSrc(contact: CompanyDirectoryContact | null) {
  if (!contact) return WORKSTATION_ASSETS.empty;
  if (contact.isGroup) return WORKSTATION_ASSETS.empty;
  if (contact.agent.customAppearanceImage?.trim()) return contact.agent.customAppearanceImage;
  const appearance = contact.appearance;
  if (contact.isAssistant) {
    return CHARACTER_ASSETS[`${appearance}-standing`] || CHARACTER_ASSETS['style-01-standing'];
  }
  return WORKSTATION_ASSETS[`${appearance}-idle`] || WORKSTATION_ASSETS.empty;
}

export function agentChatSpriteSrc(datum: AgentOfficeDatum | null, index: number) {
  if (!datum) return WORKSTATION_ASSETS.empty;
  if (datum.agent.customAppearanceImage?.trim()) return datum.agent.customAppearanceImage;
  const appearance = agentAppearance(datum.agent, index);
  if (!actorUsesSeatedWorkstation(datum)) {
    return CHARACTER_ASSETS[`${appearance}-standing`] || CHARACTER_ASSETS['style-01-standing'] || WORKSTATION_ASSETS.empty;
  }
  return WORKSTATION_ASSETS[`${appearance}-${workstationState(datum)}`] || WORKSTATION_ASSETS[`${appearance}-idle`] || WORKSTATION_ASSETS.empty;
}

export function contactTokenText(agent: ConversationAgent, contextUsage: ContextUsage | null, agentContextUsage: Record<string, ContextUsage>) {
  const usage = agentContextUsage[agent.id];
  if (usage) {
    return `${usage.input + usage.output} tokens，剩余 ${Math.round(usage.tokensLeftPercent)}%`;
  }
  if (contextUsage) {
    return `暂无个人统计，会话 ${contextUsage.input + contextUsage.output} tokens，剩余 ${Math.round(contextUsage.tokensLeftPercent)}%`;
  }
  return '暂无个人 token 统计';
}

export function contactActivityCount(agent: ConversationAgent, items: TimelineItem[]) {
  return items.filter((item) => itemAgentId(item) === agent.id).length;
}

export function officeRelativeTime(value: string) {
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

export function agentName(agent: ConversationAgent) {
  return agent.name?.trim() || agent.id;
}

export function slotFor(index: number) {
  const slot = DESK_SLOTS[index];
  if (slot) return slot;
  return DESK_SLOTS[index % DESK_SLOTS.length];
}

export function addRect(scene: Phaser.Scene, parent: Phaser.GameObjects.Container, x: number, y: number, width: number, height: number, color: number, stroke = 0x271d18) {
  const rect = scene.add.rectangle(x, y, width, height, color).setOrigin(0, 0);
  rect.setStrokeStyle(2, stroke, 0.42);
  parent.add(rect);
  return rect;
}

export function addPixel(scene: Phaser.Scene, parent: Phaser.GameObjects.Container, x: number, y: number, width: number, height: number, color: number) {
  const rect = scene.add.rectangle(Math.round(x), Math.round(y), width, height, color).setOrigin(0, 0);
  parent.add(rect);
  return rect;
}

export function addLabel(scene: Phaser.Scene, parent: Phaser.GameObjects.Container, value: string, x: number, y: number, size: number, color = '#1f252d') {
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

export function setExpandedHitArea(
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

export class OfficeScene extends Phaser.Scene {
  private actors: AgentActor[] = [];
  private agentData: AgentOfficeDatum[] = [];
  private officeKind: 'team' | 'company' = 'team';
  private backgroundStyle: OfficeBackgroundStyle = 'style-01';
  private timePeriod: OfficeTimePeriod = 'morning';
  private background?: Phaser.GameObjects.Image;
  private chairmanDesk?: Phaser.GameObjects.Container;
  private taskBoard?: {
    root: Phaser.GameObjects.Container;
    text: string;
  };
  private emptyHint?: Phaser.GameObjects.Container;
  private layout: OfficeLayout = {};
  private amenityLayout: OfficeAmenityLayout = [];
  private amenityObjects = new Map<string, Phaser.GameObjects.Container>();
  private mailEvents: MailEvent[] = [];
  private playedMailEventIds = new Set<string>();
  private spokenBubbleTexts = new Map<string, Set<string>>();
  private selectedAgentId = '';
  private taskText = '等待新的任务';
  private onSelectAgent: (agentId: string) => void = () => undefined;
  private onInspectAgent: (agentId: string | null) => void = () => undefined;
  private onHoverAgent: (agentId: string | null) => void = () => undefined;
  private onDialogueTargetChange: (agentId: string | null) => void = () => undefined;
  private onOpenDialogueInput: (agentId: string) => void = () => undefined;
  private onOpenAgentChat: (agentId: string) => void = () => undefined;
  private onReady: () => void = () => undefined;
  private onOpenTaskBoard: () => void = () => undefined;
  private onOpenOfficeNavigator: () => void = () => undefined;
  private onCloseOfficeNavigator: () => void = () => undefined;
  private onAgentMove: (agentId: string, position: OfficePosition) => void = () => undefined;
  private worldRoot?: Phaser.GameObjects.Container;
  private draggedActor: AgentActor | null = null;
  private deskSlotGuides?: Phaser.GameObjects.Container;
  private reservedDeskSlots = new Set<string>();
  private cursorKeys?: Phaser.Types.Input.Keyboard.CursorKeys;
  private enterKey?: Phaser.Input.Keyboard.Key;
  private educateKey?: Phaser.Input.Keyboard.Key;
  private userKeyboardMoving = false;
  private doorNavigatorOpen = false;
  private employeeInteractionCooldown = new Map<string, number>();
  private dialogueTargetAgentId: string | null = null;
  private customAppearanceTexturesLoading = false;
  private bubbleBaselineKey = '';
  private existingOfficeBubblesPrimed = false;

  constructor(payload?: Partial<OfficeScenePayload>) {
    super('OfficeScene');
    this.applyPayload(payload);
  }

  init(payload?: Partial<OfficeScenePayload>) {
    this.applyPayload(payload);
  }

  private applyPayload(payload?: Partial<OfficeScenePayload>) {
    if (!payload) return;
    if (payload.bubbleBaselineKey !== undefined && payload.bubbleBaselineKey !== this.bubbleBaselineKey) {
      this.bubbleBaselineKey = payload.bubbleBaselineKey;
      this.existingOfficeBubblesPrimed = false;
    }
    this.agentData = payload.data ?? this.agentData;
    this.officeKind = payload.officeKind ?? this.officeKind;
    this.backgroundStyle = payload.backgroundStyle ?? this.backgroundStyle;
    this.timePeriod = payload.timePeriod ?? this.timePeriod;
    this.selectedAgentId = payload.selectedAgentId ?? this.selectedAgentId;
    this.taskText = compactText(payload.taskText ?? this.taskText, 44);
    this.layout = payload.layout ?? this.layout;
    this.amenityLayout = payload.amenityLayout ?? this.amenityLayout;
    this.mailEvents = payload.mailEvents ?? this.mailEvents;
    this.onReady = payload.onReady ?? this.onReady;
    this.onSelectAgent = payload.onSelectAgent ?? this.onSelectAgent;
    this.onInspectAgent = payload.onInspectAgent ?? this.onInspectAgent;
    this.onHoverAgent = payload.onHoverAgent ?? this.onHoverAgent;
    this.onDialogueTargetChange = payload.onDialogueTargetChange ?? this.onDialogueTargetChange;
    this.onOpenDialogueInput = payload.onOpenDialogueInput ?? this.onOpenDialogueInput;
    this.onOpenAgentChat = payload.onOpenAgentChat ?? this.onOpenAgentChat;
    this.onOpenTaskBoard = payload.onOpenTaskBoard ?? this.onOpenTaskBoard;
    this.onOpenOfficeNavigator = payload.onOpenOfficeNavigator ?? this.onOpenOfficeNavigator;
    this.onCloseOfficeNavigator = payload.onCloseOfficeNavigator ?? this.onCloseOfficeNavigator;
    this.onAgentMove = payload.onAgentMove ?? this.onAgentMove;
  }

  preload() {
    this.loadOfficeBackgrounds();
    this.load.image('chairman-boss-desk', CHAIRMAN_BOSS_DESK_SRC);
    this.load.image('office-task-board', TASK_BOARD_SRC);
    Object.entries(WORKSTATION_ASSETS).forEach(([key, path]) => {
      this.load.image(`workstation-${key}`, path);
    });
    Object.entries(WORKSTATION_PERSON_ASSETS).forEach(([key, path]) => {
      this.load.image(`workstation-person-${key}`, path);
    });
    Object.entries(WORKSTATION_DESK_FRONT_ASSETS).forEach(([key, path]) => {
      this.load.image(`workstation-desk-front-${key}`, path);
    });
    Object.entries(CHARACTER_ASSETS).forEach(([key, path]) => {
      this.load.image(`character-${key}`, path);
    });
    Object.entries(CHARACTER_ANIMATION_ASSETS).forEach(([key, path]) => {
      this.load.image(key, path);
    });
    customAppearanceTextureEntries(this.agentData).forEach(([key, image]) => {
      this.load.image(key, image);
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
    this.cursorKeys = this.input.keyboard ? createOfficeCursorKeys(this.input.keyboard) : undefined;
    this.input.keyboard?.removeCapture(Phaser.Input.Keyboard.KeyCodes.SPACE);
    this.enterKey = this.input.keyboard?.addKey(Phaser.Input.Keyboard.KeyCodes.ENTER);
    this.educateKey = this.input.keyboard?.addKey(Phaser.Input.Keyboard.KeyCodes.X);
    this.syncChairmanFurniture();
    this.syncTaskBoard();
    this.syncAmenities();
    this.primeExistingOfficeBubbles();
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
    this.enterKey = undefined;
    this.educateKey = undefined;
  }

  update(time: number, delta: number) {
    this.updateOfficeUserKeyboard(delta);
    this.updateOfficeDoorProximity();
    this.updateEmployeeProximity(time);
    this.updateDialogueTarget();
    this.handleDialogueEnterKey();
    this.handleEducateKey();
    this.actors.forEach((actor, index) => {
      if (actor.dragging) return;
      this.updateActorMotion(actor, time);
      this.updateActorIdleAction(actor, time);
      this.updateActorThinkingBubble(actor, time);
      const characterPose = this.actorCharacterPose(actor, time);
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
      const characterBasePose = parseDirectionalPose(characterPose).basePose;
      actor.sprite.y = actor.motionMode === 'at-desk'
        ? 6
        : 6 + (characterBasePose === 'walking' || characterBasePose === 'walking-step' ? Math.round(Math.sin(time / 110 + actor.phase) * 2) : 0);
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
    this.primeExistingOfficeBubbles();
    if (this.queueCustomAppearanceTextureLoads()) {
      return;
    }
    this.syncActors();
    this.playNewMailEvents();
  }

  private queueCustomAppearanceTextureLoads() {
    if (this.customAppearanceTexturesLoading) {
      return true;
    }
    const entries = customAppearanceTextureEntries(this.agentData).filter(([key]) => !this.textures.exists(key));
    if (entries.length === 0) {
      return false;
    }
    this.customAppearanceTexturesLoading = true;
    entries.forEach(([key, image]) => {
      this.load.image(key, image);
    });
    this.load.once(Phaser.Loader.Events.COMPLETE, () => {
      this.customAppearanceTexturesLoading = false;
      this.syncActors();
      this.playNewMailEvents();
    });
    this.load.start();
    return true;
  }

  private primeExistingOfficeBubbles() {
    if (!shouldPrimeExistingOfficeBubbles(this.existingOfficeBubblesPrimed, this.agentData)) return;
    markExistingOfficeBubblesShown(shownOfficeBubbleKeySet, shownOfficeBubbleKeys, this.agentData);
    this.existingOfficeBubblesPrimed = true;
  }

  private backgroundKey() {
    return `${this.officeKind}-background-${this.backgroundStyle}-${this.timePeriod}`;
  }

  private loadOfficeBackgrounds() {
    (['team', 'company'] as const).forEach((kind) => {
      OFFICE_BACKGROUND_STYLES.forEach((style) => {
        OFFICE_TIME_PERIODS.forEach((period) => {
          this.load.image(`${kind}-background-${style}-${period}`, OFFICE_BACKGROUND_SOURCES[kind][style][period]);
        });
      });
    });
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
    if (this.taskBoard && this.taskBoard.text !== this.taskText) {
      this.clearTaskBoard();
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
    this.sendActorToAmenity(actor, target, { ignoreDialogueLock: true });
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
        const nextThinkingText = bubbleTextKey(datum.thinking);
        if (nextThinkingText && nextThinkingText !== bubbleTextKey(existing.lastSeenThinkingText)) {
          existing.pendingThinkingText = datum.thinking;
          existing.lastSeenThinkingText = datum.thinking;
        }
        existing.datum = datum;
        existing.homePosition = this.homePositionForDatum(datum, index, this.layout[datum.agent.id] ?? existing.homePosition);
        existing.deskRoot.x = existing.homePosition.x;
        existing.deskRoot.y = existing.homePosition.y;
        if (actorHasTeamWorkstation(datum)) {
          this.reservedDeskSlots.add(`${existing.homePosition.x}:${existing.homePosition.y}`);
        }
        const nextPosition = datum.isUser
          ? clampOfficeUserPosition({ x: existing.root.x, y: existing.root.y })
          : clampOfficePosition({ x: existing.root.x, y: existing.root.y });
        existing.root.x = nextPosition.x;
        existing.root.y = nextPosition.y;
        existing.baseY = nextPosition.y;
        this.syncActorStatusEffects(existing);
        this.applyDeskPosture(existing, index);
        this.applyActorDepth(existing);
        this.alignActorMotionToStatus(existing, true);
        nextActors.push(existing);
        existingById.delete(datum.agent.id);
        return;
      }
      const changingOfficeKind = Boolean(existing && existing.datum.officeKind !== datum.officeKind);
      const preservedHome = changingOfficeKind ? this.layout[datum.agent.id] : existing?.homePosition ?? this.layout[datum.agent.id];
      const preservedCurrent = existing && !changingOfficeKind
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

  private syncActorStatusEffects(actor: AgentActor) {
    actor.statusMark?.destroy();
    actor.statusMark = undefined;
    actor.effectMarks.forEach((mark) => mark.destroy());
    actor.effectMarks = [];
    actor.effectPixels.forEach((pixel) => pixel.destroy());
    actor.effectPixels = [];
    const { datum, root } = actor;
    if (datum.status === 'running') {
      actor.statusMark = addLabel(this, root, '!!', -64, -128, 26, '#d9543c');
      for (let offset = 0; offset < 4; offset += 1) {
        actor.effectPixels.push(addPixel(this, root, -26 + offset * 14, -18 - offset * 5, 6, 6, 0xffd66d));
      }
    } else if (datum.status === 'idle' && datum.mood === '打瞌睡') {
      actor.statusMark = addLabel(this, root, 'Zz', -68, -128, 24, '#4f82bd');
    } else if (datum.mood === '听音乐') {
      actor.statusMark = addLabel(this, root, '♫', 84, -112, 24, '#7f56c6');
      actor.effectMarks.push(addLabel(this, root, '♪', 106, -92, 20, '#7f56c6'));
    } else if (datum.status === 'working') {
      actor.effectMarks.push(addLabel(this, root, '...', 82, -116, 20, '#5da8d9'));
    }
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
      return clampOfficeUserPosition(savedPosition ?? COMPANY_OWNER_POSITION);
    }
    if (datum.officeKind === 'company') {
      return clampOfficePosition(savedPosition ?? COMPANY_ASSISTANT_POSITION);
    }
    if (datum.isUser) {
      return clampOfficeUserPosition(savedPosition ?? OFFICE_USER_PATROL_POSITION);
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
    if (actor.datum.isUser && actor.datum.status === 'idle') {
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
      if (!Number.isFinite(actor.nextStrollAt) || actor.nextStrollAt <= this.time.now) {
        actor.nextStrollAt = this.nextStrollTime(this.actorIndex(actor) * 4200);
      }
      return;
    }
    this.returnActorToDesk(actor, false);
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
    if (isDialogueActorLocked(actor.datum.agent.id, this.dialogueTargetAgentId)) return;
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

  private sendActorToAmenity(actor: AgentActor, target: OfficeAmenityVisitTarget, options: { ignoreDialogueLock?: boolean } = {}) {
    this.sendActorToTarget(actor, { position: target.position, amenity: target }, options);
  }

  private setActorFacingFromVector(actor: AgentActor, dx: number, dy: number) {
    actor.facingDirection = officeDirectionFromVector(dx, dy, actor.facingDirection);
  }

  private faceActorTowardX(actor: AgentActor, targetX: number, currentX = actor.root.x) {
    this.setActorFacingFromVector(actor, targetX - currentX, 0);
  }

  private sendActorToTarget(actor: AgentActor, target: { position: OfficePosition; amenity?: OfficeAmenityVisitTarget }, options: { ignoreDialogueLock?: boolean } = {}) {
    if (!options.ignoreDialogueLock && isDialogueActorLocked(actor.datum.agent.id, this.dialogueTargetAgentId)) return;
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
    this.setActorFacingFromVector(actor, target.position.x - current.x, target.position.y - current.y);
    this.applyDeskPosture(actor, this.actorIndex(actor));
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
    const target = clampOfficeUserPosition({
      x: current.x + (inputX / length) * step,
      y: current.y + (inputY / length) * step,
    });
    if (isSameOfficePosition(current, target, 0)) return;
    actor.motionMode = 'strolling';
    this.setActorFacingFromVector(actor, inputX, inputY);
    this.applyDeskPosture(actor, this.actorIndex(actor));
    actor.root.x = target.x;
    actor.root.y = target.y;
    actor.baseY = target.y;
    actor.nextStrollAt = Number.POSITIVE_INFINITY;
    this.applyActorDepth(actor);
  }

  private officeUserActor() {
    return this.actors.find((actor) => actor.datum.isUser) ?? null;
  }

  private activeOfficeDoorZone() {
    return this.officeKind === 'company' ? CHAIRMAN_OFFICE_DOOR_ZONE : OFFICE_DOOR_ZONE;
  }

  private officeDoorContains(position: OfficePosition) {
    const zone = this.activeOfficeDoorZone();
    return position.x >= zone.x
      && position.x <= zone.x + zone.width
      && position.y >= zone.y
      && position.y <= zone.y + zone.height;
  }

  private updateOfficeDoorProximity() {
    const user = this.officeUserActor();
    if (!user || user.dragging) return;
    const insideDoor = this.officeDoorContains({ x: user.root.x, y: user.root.y });
    if (!insideDoor) {
      if (this.doorNavigatorOpen) {
        this.onCloseOfficeNavigator();
      }
      this.doorNavigatorOpen = false;
      return;
    }
    if (!this.doorNavigatorOpen) {
      this.showActorSelfTalk(user, '门口可以切换办公室');
      this.doorNavigatorOpen = true;
      this.onOpenOfficeNavigator();
    }
  }

  private updateEmployeeProximity(time: number) {
    const user = this.officeUserActor();
    if (!user || user.dragging) return;
    for (const actor of this.actors) {
      if (actor === user || actor.datum.isUser || actor.dragging) continue;
      const distance = officeDistance({ x: user.root.x, y: user.root.y }, { x: actor.root.x, y: actor.root.y });
      if (distance > EMPLOYEE_PROXIMITY_DISTANCE) continue;
      const nextAllowedAt = this.employeeInteractionCooldown.get(actor.datum.agent.id) || 0;
      if (time < nextAllowedAt) continue;
      this.employeeInteractionCooldown.set(actor.datum.agent.id, time + EMPLOYEE_PROXIMITY_COOLDOWN_MS);
      this.faceActorTowardX(actor, user.root.x);
      break;
    }
  }

  private updateDialogueTarget() {
    const user = this.officeUserActor();
    const target = describeDialogueTarget(
      user ? { id: user.datum.agent.id, x: user.root.x, y: user.root.y, isUser: true } : null,
      this.actors
        .filter((actor) => !actor.dragging)
        .map((actor) => ({
          id: actor.datum.agent.id,
          x: actor.root.x,
          y: actor.root.y,
          isUser: actor.datum.isUser,
        })),
      EMPLOYEE_PROXIMITY_DISTANCE,
    );
    const nextAgentId = target?.id ?? null;
    if (nextAgentId === this.dialogueTargetAgentId) return;
    this.dialogueTargetAgentId = nextAgentId;
    this.onDialogueTargetChange(nextAgentId);
  }

  private handleDialogueEnterKey() {
    if (!this.enterKey || !Phaser.Input.Keyboard.JustDown(this.enterKey)) return;
    const action = officeDialogueEnterKeyAction(
      this.enterKey,
      Boolean(this.dialogueTargetAgentId),
      isTextEditingElement(document.activeElement),
    );
    if (action === 'none' || !this.dialogueTargetAgentId) return;
    if (action === 'open-chat') {
      this.onOpenAgentChat(this.dialogueTargetAgentId);
      return;
    }
    this.onSelectAgent(this.dialogueTargetAgentId);
    this.onOpenDialogueInput(this.dialogueTargetAgentId);
  }

  private handleEducateKey() {
    if (!this.educateKey || !Phaser.Input.Keyboard.JustDown(this.educateKey)) return;
    if (isTextEditingElement(document.activeElement)) return;
    if (!this.dialogueTargetAgentId) return;
    const actor = this.actors.find((item) => item.datum.agent.id === this.dialogueTargetAgentId);
    if (!actor || actor.datum.isUser || actor.dragging) return;
    if (this.time.now < actor.educateReactionUntil) return;
    if (this.time.now < actor.educateCooldownUntil) {
      if (this.time.now >= actor.nextEducateCooldownPromptAt) {
        actor.nextEducateCooldownPromptAt = this.time.now + EDUCATE_COOLDOWN_PROMPT_MS;
        this.showActorSelfTalk(actor, EDUCATE_COOLDOWN_TEXT);
      }
      return;
    }
    actor.educatePresses = actor.educatePresses
      .filter((pressedAt) => this.time.now - pressedAt <= EDUCATE_PRESS_WINDOW_MS)
      .concat(this.time.now);
    if (educateReactionForPress(actor.educatePresses, this.time.now) === 'cooldown') {
      actor.educateCooldownUntil = this.time.now + EDUCATE_COOLDOWN_MS;
      actor.nextEducateCooldownPromptAt = this.time.now + EDUCATE_COOLDOWN_PROMPT_MS;
      actor.educatePresses = [];
      this.tweens.killTweensOf(actor.root);
      actor.root.setScale(1);
      this.showActorSelfTalk(actor, EDUCATE_COOLDOWN_TEXT);
      return;
    }
    this.playEducateActor(actor);
  }

  private playEducateActor(actor: AgentActor) {
    this.stopActorMotion(actor);
    this.clearActorIdleAction(actor);
    this.tweens.killTweensOf(actor.root);
    actor.educateReactionUntil = this.time.now + EDUCATE_REACTION_LOCK_MS;
    this.applyDeskPosture(actor, this.actorIndex(actor));
    this.showActorSelfTalk(actor, '收到，我马上改');
    this.time.delayedCall(EDUCATE_REACTION_LOCK_MS, () => {
      if (!this.actors.includes(actor)) return;
      actor.root.setScale(1);
      actor.educateReactionUntil = 0;
      this.applyDeskPosture(actor, this.actorIndex(actor));
      this.applyActorDepth(actor);
    });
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
    if (isDialogueActorLocked(actor.datum.agent.id, this.dialogueTargetAgentId)) return;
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
      actor.facingDirection = 's';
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
      actor.facingDirection = 's';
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
    this.setActorFacingFromVector(actor, actor.homePosition.x - current.x, actor.homePosition.y - current.y);
    this.applyDeskPosture(actor, this.actorIndex(actor));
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
        actor.facingDirection = 's';
        actor.nextStrollAt = this.nextStrollTime();
        this.applyDeskPosture(actor, this.actorIndex(actor));
        this.applyActorDepth(actor);
      },
    });
  }

  private updateActorIdleAction(actor: AgentActor, time: number) {
    if (!canAgentIdleAct(actor.datum) || actor.motionMode === 'returning' || actor.dragging) {
      if (shouldClearBlockedIdleAction(actor.actionMode, Boolean(actor.actionRoot))) {
        this.clearActorIdleAction(actor);
      }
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
      return;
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

  private updateActorThinkingBubble(actor: AgentActor, time: number) {
    if (time < actor.nextThinkingBubbleAt) return;
    actor.nextThinkingBubbleAt = time + 1000;
    const bubbleText = actor.datum.speech;
    const bubbleKey = actor.datum.speechKey || bubbleTextKey(bubbleText);
    if (!bubbleText || !bubbleKey || bubbleKey === actor.lastThinkingBubbleKey) return;
    if (!shouldShowOfficeBubble(shownOfficeBubbleKeySet, actor.datum.agent.id, bubbleKey)) {
      actor.lastThinkingBubbleKey = bubbleKey;
      return;
    }
    actor.lastThinkingBubbleKey = bubbleKey;
    actor.lastThinkingBubbleText = bubbleText;
    markOfficeBubbleShown(shownOfficeBubbleKeySet, shownOfficeBubbleKeys, actor.datum.agent.id, bubbleKey);
    this.showActorSelfTalk(actor, bubbleText, { markSpoken: false });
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
    if (actor.actionBubble && this.time.now >= actor.actionBubbleUntil) {
      actor.actionBubbleTweens.forEach((tween) => tween.stop());
      actor.actionBubbleTweens = [];
      this.tweens.killTweensOf(actor.actionBubble);
      actor.actionBubble.destroy();
      actor.actionBubble = undefined;
      actor.actionBubbleText = undefined;
      actor.actionBubbleUntil = 0;
    }
    actor.actionRoot = undefined;
    actor.actionMode = undefined;
    actor.actionUntil = 0;
    actor.sprite.setAngle(0);
    this.applyActorSpriteVisual(actor, this.actorCharacterPose(actor));
    actor.sprite.setAlpha(1);
  }

  private applyDeskPosture(actor: AgentActor, index: number) {
    if (actor.datum.isUser || actor.datum.officeKind === 'company') {
      actor.deskSprite.setVisible(false);
      actor.deskFrontSprite.setVisible(false);
      actor.sprite.setVisible(true);
      const pose = this.actorCharacterPose(actor);
      this.applyActorCharacterPose(actor, pose);
      applyActorHitArea(actor.root, characterSpriteVisual(actor.datum, index, pose));
      return;
    }
    const seated = !actor.dragging && (actor.motionMode === 'at-desk' || (actor.motionMode !== 'strolling' && actorUsesSeatedWorkstation(actor.datum)));
    const showingReactionCharacter = this.time.now < actor.educateReactionUntil;
    const keepDeskLook = (seated || actor.dragging) && !showingReactionCharacter;
    const deskKey = keepDeskLook
      ? frameKeyAtTime(workstationAnimationFrameKeys(actor.datum, index), this.time.now, actor.phase, 460)
      : 'workstation-empty';
    const deskScale = keepDeskLook ? CHARACTER_SPRITE_SCALE : DESK_SPRITE_SCALE;
    const appearance = agentAppearance(actor.datum.agent, index);
    const personScale = keepDeskLook ? workstationPersonScale(appearance) : deskScale;
    actor.deskSprite.setTexture(deskKey);
    actor.deskSprite.setOrigin(0.5, 0.68);
    actor.deskSprite.setScale(personScale);
    actor.deskSprite.y = keepDeskLook ? 6 : 10;
    actor.deskSprite.setVisible(true);
    const deskFrontKey = keepDeskLook ? workstationDeskFrontImageKey(actor.datum, index) : '';
    if (deskFrontKey) {
      actor.deskFrontSprite.setTexture(deskFrontKey);
      actor.deskFrontSprite.setOrigin(0.5, 0.68);
      actor.deskFrontSprite.setScale(deskScale);
      actor.deskFrontSprite.y = actor.deskSprite.y;
      actor.deskFrontSprite.setVisible(true);
    } else {
      actor.deskFrontSprite.setVisible(false);
    }
    actor.sprite.setVisible(!keepDeskLook);
    if (keepDeskLook) {
      actor.root.x = actor.deskRoot.x;
      actor.root.y = actor.deskRoot.y;
      actor.baseY = actor.deskRoot.y;
    }
    const pose = this.actorCharacterPose(actor);
    this.applyActorCharacterPose(actor, pose);
    applyActorHitArea(actor.root, keepDeskLook
      ? workstationHitBounds(actor.datum, index)
      : characterSpriteVisual(actor.datum, index, pose));
  }

  private actorCharacterPose(actor: AgentActor, time = this.time.now): CharacterPose {
    if (time < actor.educateReactionUntil) return 'scolded';
    if (actor.motionTween || (actor.datum.isUser && this.userKeyboardMoving)) {
      const basePose = Math.floor(time / 170 + actor.phase) % 2 === 0 ? 'walking' : 'walking-step';
      return directionalPose(basePose, actor.facingDirection);
    }
    if (actor.datum.status === 'running' || actor.datum.status === 'working') return 'working';
    if (actor.datum.status === 'idle' && actor.datum.mood === '打瞌睡') return 'drowsy';
    return 'standing';
  }

  private applyActorCharacterPose(actor: AgentActor, pose: CharacterPose) {
    const index = this.actorIndex(actor);
    const customKey = customAppearanceTextureKey(actor.datum.agent);
    if (customKey) {
      actor.sprite.setTexture(customKey);
      actor.sprite.setFlipX(false);
      this.applyActorSpriteVisual(actor, pose);
      return;
    }
    const appearance = agentAppearance(actor.datum.agent, index);
    const action = characterActionFromPose(pose);
    const animation = characterAnimationDefinition(appearance, action, CHARACTER_ANIMATION_MANIFEST);
    actor.sprite.setTexture(frameKeyAtTime(animation.keys, this.time.now, actor.phase, 1000 / animation.fps));
    actor.sprite.setFlipX(animation.flipX ?? characterImageFlipX(actor.datum, index, pose));
    this.applyActorSpriteVisual(actor, pose);
  }

  private applyActorSpriteVisual(actor: AgentActor, pose: CharacterPose) {
    const visual = characterSpriteVisual(actor.datum, this.actorIndex(actor), pose);
    actor.sprite.setScale(visual.scale);
    actor.sprite.y = visual.y;
    if (actor.sprite.visible) {
      applyActorHitArea(actor.root, visual);
    }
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

  private trackActorBubbleTween(actor: AgentActor, tween: Phaser.Tweens.Tween) {
    actor.actionBubbleTweens.push(tween);
    return tween;
  }

  private showActorSelfTalk(actor: AgentActor, text: string = this.pickSelfTalkLine(actor), options: { markSpoken?: boolean } = {}) {
    const normalizedText = bubbleTextKey(text);
    if (!normalizedText) return 0;
    if (actor.actionBubble && this.time.now < actor.actionBubbleUntil && bubbleTextKey(actor.actionBubbleText || '') === normalizedText) {
      return Math.max(0, actor.actionBubbleUntil - this.time.now);
    }
    if (actor.actionBubble) {
      actor.actionBubbleTweens.forEach((tween) => tween.stop());
      actor.actionBubbleTweens = [];
      this.tweens.killTweensOf(actor.actionBubble);
      actor.actionBubble.destroy();
    }
    actor.actionBubble = undefined;
    actor.actionBubbleText = undefined;
    actor.actionBubbleUntil = 0;
    if (options.markSpoken !== false) {
      markBubbleTextSpoken(this.spokenBubbleTexts, actor.datum.agent.id, text);
    }
    const lifecycle = bubbleLifecycleTiming(text);
    const bubble = this.drawAmbientBubble(actor, text);
    actor.actionBubble = bubble;
    actor.actionBubbleText = text;
    actor.actionBubbleUntil = this.time.now + lifecycle.totalDuration;
    actor.actionUntil = Math.max(actor.actionUntil, actor.actionBubbleUntil);
    if (!actor.datum.isUser) {
      actor.nextActionAt = nextActionAtAfterBubble(
        actor.nextActionAt,
        this.time.now,
        lifecycle.totalDuration,
        Phaser.Math.Between(IDLE_ACTION_MIN_DELAY, IDLE_ACTION_MAX_DELAY),
      );
    }
    this.trackActorBubbleTween(actor, this.tweens.add({
      targets: bubble,
      alpha: { from: 0, to: 1 },
      y: bubble.y - 6,
      duration: 170,
      ease: 'Quad.easeOut',
    }));
    this.trackActorBubbleTween(actor, this.tweens.add({
      targets: bubble,
      alpha: 0,
      delay: lifecycle.fadeDelay,
      duration: lifecycle.fadeDuration,
      ease: 'Quad.easeIn',
      onComplete: () => {
        if (actor.actionBubble !== bubble || this.time.now < actor.actionBubbleUntil) return;
        actor.actionBubbleTweens = [];
        bubble.destroy();
        actor.actionBubble = undefined;
        actor.actionBubbleText = undefined;
        actor.actionBubbleUntil = 0;
      },
    }));
    return lifecycle.totalDuration;
  }

  private maybeShowActorActionText(actor: AgentActor, text: string) {
    if (Phaser.Math.Between(0, 100) >= IDLE_ACTION_TEXT_CHANCE) return;
    void actor;
    void text;
  }

  private pickSelfTalkLine(actor: AgentActor) {
    const seed = `${actor.datum.agent.id}:${actor.datum.activityCount}:${Math.floor(this.time.now / 1000)}`;
    let hash = 0;
    for (let index = 0; index < seed.length; index += 1) {
      hash = (hash * 33 + seed.charCodeAt(index)) >>> 0;
    }
    if (isExecutiveAssistantDatum(actor.datum)) {
      return EXECUTIVE_ASSISTANT_GUIDE_LINES[hash % EXECUTIVE_ASSISTANT_GUIDE_LINES.length];
    }
    return SELF_TALK_LINES[hash % SELF_TALK_LINES.length];
  }

  private drawAmbientBubble(actor: AgentActor, value: string) {
    const { text, width, height, wrapWidth, lineHeight } = ambientBubbleMetrics(value);
    const bubble = this.add.container(-Math.round(width / 2), -220 - Math.max(0, height - 58));
    addRect(this, bubble, 0, 0, width, height, 0xfffbf2, 0x665f58);
    addRect(this, bubble, Math.round(width * 0.58), height - 6, 16, 14, 0xfffbf2, 0x665f58);
    const label = this.add.text(17, 13, text, {
      color: '#252833',
      fontFamily: TEXT_FONT,
      fontSize: '17px',
      fontStyle: '700',
      resolution: 2,
      lineSpacing: 4,
      wordWrap: { width: wrapWidth, useAdvancedWrap: true },
    });
    label.setOrigin(0, 0);
    bubble.add(label);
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
    const baseScale = actor.sprite.scaleY || CHARACTER_SPRITE_SCALE;
    this.trackActorActionTween(actor, this.tweens.add({
      targets: actor.sprite,
      scaleX: baseScale - 0.02,
      scaleY: baseScale + 0.03,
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
    const position = clampOfficeObjectPosition(this.layout[TASK_BOARD_ID] ?? TASK_BOARD_DEFAULT_POSITION, TASK_BOARD_WIDTH, TASK_BOARD_HEIGHT);
    const board = this.add.container(position.x, position.y);
    setExpandedHitArea(board, TASK_BOARD_WIDTH, TASK_BOARD_HEIGHT, TASK_BOARD_HIT_PADDING_X, TASK_BOARD_HIT_PADDING_Y);
    const sprite = this.add.image(0, 0, 'office-task-board');
    sprite.setOrigin(0, 0);
    sprite.setDisplaySize(TASK_BOARD_WIDTH, TASK_BOARD_HEIGHT);
    board.add(sprite);
    const hoverLine = addRect(this, board, 86, 254, 188, 5, 0xf0b446, 0xf0b446);
    hoverLine.setAlpha(0);
    board.setDepth(ACTOR_DEPTH_BASE + position.y + TASK_BOARD_HEIGHT);
    this.input.setDraggable(board);
    let moved = false;
    let downX = position.x;
    let downY = position.y;
    let dragOffsetX = 0;
    let dragOffsetY = 0;
    board.on('pointerdown', (pointer: Phaser.Input.Pointer, _localX: number, _localY: number, event: Phaser.Types.Input.EventData) => {
      event.stopPropagation();
      moved = false;
      downX = board.x;
      downY = board.y;
      const world = this.toWorldPosition(pointer.x, pointer.y);
      dragOffsetX = world.x - board.x;
      dragOffsetY = world.y - board.y;
    });
    board.on('pointerup', () => {
      if (moved) return;
      this.tweens.add({ targets: board, scaleX: 0.98, scaleY: 0.98, duration: 70, yoyo: true });
      this.onOpenTaskBoard();
    });
    board.on('pointerover', () => {
      hoverLine.setAlpha(1);
      this.tweens.add({ targets: board, scaleX: 1.018, scaleY: 1.018, duration: 110, ease: 'Quad.easeOut' });
    });
    board.on('pointerout', () => {
      hoverLine.setAlpha(0);
      if (moved) return;
      this.tweens.add({ targets: board, scaleX: 1, scaleY: 1, duration: 110, ease: 'Quad.easeOut' });
    });
    board.on('dragstart', () => {
      moved = false;
      this.tweens.killTweensOf(board);
      board.setScale(1.018);
    });
    board.on('drag', (pointer: Phaser.Input.Pointer) => {
      const world = this.toWorldPosition(pointer.x, pointer.y);
      const next = clampOfficeObjectPosition({
        x: world.x - dragOffsetX,
        y: world.y - dragOffsetY,
      }, TASK_BOARD_WIDTH, TASK_BOARD_HEIGHT);
      board.x = next.x;
      board.y = next.y;
      board.setDepth(ACTOR_DEPTH_BASE + next.y + TASK_BOARD_HEIGHT);
      moved = moved || Math.abs(board.x - downX) > 4 || Math.abs(board.y - downY) > 4;
    });
    board.on('dragend', () => {
      const next = clampOfficeObjectPosition({ x: board.x, y: board.y }, TASK_BOARD_WIDTH, TASK_BOARD_HEIGHT);
      board.x = next.x;
      board.y = next.y;
      board.setDepth(ACTOR_DEPTH_BASE + next.y + TASK_BOARD_HEIGHT);
      this.tweens.add({ targets: board, scaleX: 1, scaleY: 1, duration: 110, ease: 'Quad.easeOut' });
      if (moved) {
        this.onAgentMove(TASK_BOARD_ID, next);
      }
    });
    const content = this.add.text(TASK_BOARD_WIDTH / 2, 150, compactText(this.taskText || '等待新的任务', 42), {
      align: 'center',
      color: '#252833',
      fixedWidth: 252,
      fontFamily: TEXT_FONT,
      fontSize: '13px',
      fontStyle: '700',
      lineSpacing: 2,
      maxLines: 3,
      wordWrap: { width: 240, useAdvancedWrap: true },
    });
    content.setOrigin(0.5, 0.5);
    board.add(content);
    board.setAlpha(0);
    board.setScale(0.94);
    this.tweens.add({ targets: board, alpha: 1, scaleX: 1, scaleY: 1, duration: 260, ease: 'Back.easeOut' });
    this.worldRoot.add(board);
    this.taskBoard = { root: board, text: this.taskText };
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
    let hoverBadge: Phaser.GameObjects.Container | undefined;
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
      hoverBadge?.destroy();
      hoverBadge = this.drawAmenityBadge(root, catalog);
      this.tweens.add({ targets: root, scaleX: 1.025, scaleY: 1.025, duration: 110, ease: 'Quad.easeOut' });
    });
    root.on('pointerout', () => {
      hoverBadge?.destroy();
      hoverBadge = undefined;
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

  private drawAmenityBadge(root: Phaser.GameObjects.Container, catalog: OfficeAmenityCatalogItem) {
    const width = Phaser.Math.Clamp(catalog.label.length * 14 + 34, 86, 128);
    const badge = this.add.container(root.x + 8, root.y - 34);
    addRect(this, badge, 0, 0, width, 30, 0xfffbf2, 0x665f58);
    addLabel(this, badge, catalog.label, 14, 7, 13, '#252833');
    badge.setDepth(root.depth + 80);
    badge.setAlpha(0);
    this.worldRoot?.add(badge);
    this.tweens.add({ targets: badge, alpha: 1, y: badge.y - 6, duration: 120, ease: 'Quad.easeOut' });
    return badge;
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
      ? datum.isUser
        ? clampOfficeUserPosition(position.currentPosition)
        : clampOfficePosition(position.currentPosition)
      : actorUsesSeatedWorkstation(datum)
        ? homePosition
        : datum.isUser
          ? clampOfficeUserPosition(homePosition)
          : clampOfficePosition(homePosition);
    const x = currentPosition.x;
    const y = currentPosition.y;
    const deskRoot = this.add.container(homePosition.x, homePosition.y);
    const deskSprite = this.add.image(0, 10, 'workstation-empty');
    deskSprite.setOrigin(0.5, 0.68);
    deskSprite.setScale(DESK_SPRITE_SCALE);
    deskRoot.add(deskSprite);
    const deskFrontSprite = this.add.image(0, 10, 'workstation-empty');
    deskFrontSprite.setOrigin(0.5, 0.68);
    deskFrontSprite.setScale(DESK_SPRITE_SCALE);
    deskFrontSprite.setVisible(false);
    deskRoot.add(deskFrontSprite);
    this.worldRoot?.add(deskRoot);

    const root = this.add.container(x, y);
    root.setAlpha(animate ? 0 : 1);
    root.setScale(animate ? 0.76 : 1);
    applyActorHitArea(root, characterSpriteVisual(datum, index, 'standing'));
    this.input.setDraggable(root);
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
      if (actor && isDialogueActorLocked(actor.datum.agent.id, this.dialogueTargetAgentId)) {
        return;
      }
      if (actor) {
        this.stopActorMotion(actor);
        this.clearActorIdleAction(actor);
      }
      if (actor) {
        dragHomePosition = { ...actor.homePosition };
        actor.dragging = true;
        this.draggedActor = actor;
        if (actorHasTeamWorkstation(datum)) {
          this.showDeskSlotGuides(datum.agent.id);
        }
        this.applyDeskPosture(actor, index);
        this.applyActorDepth(actor, ACTOR_DRAG_DEPTH);
      }
    });
    root.on('drag', (pointer: Phaser.Input.Pointer) => {
      const world = this.toWorldPosition(pointer.x, pointer.y);
      const actor = this.draggedActor;
      if (actor?.root !== root) return;
      const pointerPosition = datum.isUser
        ? clampOfficeUserPosition({ x: world.x, y: world.y })
        : clampOfficePosition({ x: world.x, y: world.y });
      dropSlot = actor?.root === root && actorHasTeamWorkstation(datum) ? this.deskSlotAtPosition(pointerPosition, datum.agent.id) : null;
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
      if (actor?.root !== root) return;
      if (actor?.root === root) {
        actor.dragging = false;
        actor.baseY = root.y;
        if (moved && !actorHasTeamWorkstation(datum)) {
          actor.homePosition = datum.isUser
            ? clampOfficeUserPosition({ x: root.x, y: root.y })
            : clampOfficePosition({ x: root.x, y: root.y });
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

    this.drawNameLabel(root, datum, index);
    const sprite = this.add.image(0, CHARACTER_SPRITE_Y, characterAnimationFrameKeys(datum, index, 'standing')[0]);
    sprite.setOrigin(0.5, CHARACTER_SPRITE_ORIGIN_Y);
    const visual = characterSpriteVisual(datum, index, 'standing');
    sprite.setScale(visual.scale);
    sprite.y = visual.y;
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
      deskFrontSprite,
      root,
      sprite,
      effectMarks,
      effectPixels,
      statusMark,
      baseY: y,
      homePosition,
      facingDirection: 's',
      phase: index * 0.72,
      dragging: false,
      motionMode: isSameOfficePosition(currentPosition, homePosition) ? 'at-desk' : 'strolling',
      nextStrollAt: this.nextStrollTime(index * 140),
      actionBubbleUntil: 0,
      actionBubbleTweens: [],
      actionTweens: [],
      actionUntil: 0,
      nextActionAt: this.nextIdleActionTime(index * 220),
      visualKey: actorVisualKey(datum, index),
      nextThinkingBubbleAt: this.time.now + index * 160,
      lastThinkingBubbleText: '',
      lastThinkingBubbleKey: '',
      lastSeenThinkingText: datum.thinking,
      pendingThinkingText: datum.status === 'running' || datum.status === 'working' ? datum.thinking : '',
      nextThinkingFallbackAt: this.time.now + IDLE_ACTION_DURATION,
      educatePresses: [],
      educateCooldownUntil: 0,
      educateReactionUntil: 0,
      nextEducateCooldownPromptAt: 0,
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
    const targetActor = this.actors.find((actor) => actor.datum.agent.employeeId === event.targetId || actor.datum.agent.id === event.targetId || agentName(actor.datum.agent) === event.targetId);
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

  private drawNameLabel(root: Phaser.GameObjects.Container, datum: AgentOfficeDatum, index: number) {
    const label = this.add.text(0, characterNameLabelY(datum, index), fitBubbleText(`${agentName(datum.agent)} · ${officeDisplayRole(datum)}`, 16), {
      color: '#252833',
      fontFamily: TEXT_FONT,
      fontSize: '15px',
      fontStyle: '700',
      resolution: 2,
      stroke: '#fff8e8',
      strokeThickness: 4,
    });
    label.setOrigin(0.5, 1);
    root.add(label);
  }
}
