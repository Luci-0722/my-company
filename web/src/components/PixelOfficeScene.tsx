import { useEffect, useMemo, useRef, useState } from 'react';
import Phaser from 'phaser';
import type { Conversation, ConversationAgent, TimelineItem } from '../types/events';
import type { ContextUsage } from './Composer';

type AgentOfficeStatus = 'running' | 'selected' | 'working' | 'idle';

type AgentOfficeDatum = {
  agent: ConversationAgent;
  status: AgentOfficeStatus;
  work: string;
  activityCount: number;
  tokenText: string;
  mood: string;
};

type AgentActor = {
  datum: AgentOfficeDatum;
  root: Phaser.GameObjects.Container;
  head: Phaser.GameObjects.Rectangle;
  face: Phaser.GameObjects.Container;
  leftArm: Phaser.GameObjects.Rectangle;
  rightArm: Phaser.GameObjects.Rectangle;
  laptop: Phaser.GameObjects.Rectangle;
  statusMark?: Phaser.GameObjects.Text;
  baseY: number;
  phase: number;
};

type Props = {
  conversation: Conversation | null;
  items: TimelineItem[];
  runningRunByAgent: Record<string, string>;
  selectedAgentId: string;
  contextUsage: ContextUsage | null;
  onSelectAgent: (agentId: string) => void;
  onExit: () => void;
};

type OfficeScenePayload = {
  data: AgentOfficeDatum[];
  selectedAgentId: string;
  onSelectAgent: (agentId: string) => void;
  onInspectAgent: (agentId: string | null) => void;
  onHoverAgent: (agentId: string | null) => void;
};

const SCENE_WIDTH = 1536;
const SCENE_HEIGHT = 960;
const OFFICE_BACKGROUND_SRC = '/assets/pixel-office-bg.png';
const TEXT_FONT = 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace';

const DESK_SLOTS = [
  [300, 423], [560, 423], [820, 423], [1080, 423], [1340, 423],
  [300, 618], [560, 618], [820, 618], [1080, 618], [1340, 618],
  [420, 800], [730, 800], [1060, 800],
];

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

function buildAgentData(
  agents: ConversationAgent[],
  items: TimelineItem[],
  runningRunByAgent: Record<string, string>,
  selectedAgentId: string,
  contextUsage: ContextUsage | null,
): AgentOfficeDatum[] {
  return agents.map((agent, index) => {
    const agentItems = items.filter((item) => itemAgentId(item) === agent.id);
    const latest = [...agentItems].reverse().find((item) => item.kind !== 'status' || item.text.trim());
    const hasRunningTool = agentItems.some((item) => item.kind === 'tool' && item.status === 'running');
    const status: AgentOfficeStatus = runningRunByAgent[agent.id]
      ? 'running'
      : agent.id === selectedAgentId
        ? 'selected'
        : hasRunningTool || agentItems.length > 0
          ? 'working'
          : 'idle';
    const tokenText = agent.id === selectedAgentId && contextUsage
      ? `${contextUsage.input + contextUsage.output} tokens，剩余 ${Math.round(contextUsage.tokensLeftPercent)}%`
      : '暂无单独 token 统计';
    const mood = status === 'running'
      ? '专注冲刺'
      : status === 'selected'
        ? '等待指令'
        : status === 'working'
          ? ['设计中', '分析中', '讨论中', '查资料'][index % 4]
          : ['喝咖啡', '听音乐', '打瞌睡', '思考中'][index % 4];
    return {
      agent,
      status,
      work: compactText(latest ? summarizeItem(latest) : agent.description || mood, 34),
      activityCount: agentItems.length,
      tokenText,
      mood,
    };
  });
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

function hairColor(index: number) {
  return [0x442716, 0x17191e, 0xa86d2d, 0x62351f, 0x7a4a24][index % 5];
}

function slotFor(index: number) {
  const slot = DESK_SLOTS[index];
  if (slot) return slot;
  return [270 + (index % 5) * 255, 430 + Math.floor(index / 5) * 170];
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

class OfficeScene extends Phaser.Scene {
  private actors: AgentActor[] = [];
  private agentData: AgentOfficeDatum[] = [];
  private selectedAgentId = '';
  private onSelectAgent: (agentId: string) => void = () => undefined;
  private onInspectAgent: (agentId: string | null) => void = () => undefined;
  private onHoverAgent: (agentId: string | null) => void = () => undefined;
  private worldRoot?: Phaser.GameObjects.Container;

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
    this.selectedAgentId = payload.selectedAgentId ?? this.selectedAgentId;
    this.onSelectAgent = payload.onSelectAgent ?? this.onSelectAgent;
    this.onInspectAgent = payload.onInspectAgent ?? this.onInspectAgent;
    this.onHoverAgent = payload.onHoverAgent ?? this.onHoverAgent;
  }

  preload() {
    this.load.image('office-background', OFFICE_BACKGROUND_SRC);
  }

  create() {
    this.cameras.main.setBackgroundColor('#12161d');
    this.worldRoot = this.add.container(0, 0);
    const background = this.add.image(0, 0, 'office-background').setOrigin(0, 0);
    background.setDisplaySize(SCENE_WIDTH, SCENE_HEIGHT);
    background.setTexture('office-background');
    this.worldRoot.add(background);
    this.actors = this.agentData.map((datum, index) => this.createAgent(datum, index));
    if (this.agentData.length === 0) {
      this.drawEmptyTeamHint();
    }
    this.scaleWorld();
    this.scale.on('resize', this.scaleWorld, this);
  }

  update(time: number) {
    this.actors.forEach((actor, index) => {
      const wave = Math.sin(time / 210 + actor.phase);
      const breathe = Math.sin(time / 480 + actor.phase);
      actor.root.y = actor.baseY + Math.round(breathe * 2);
      actor.head.y = -70 + Math.round((actor.datum.status === 'running' ? 3 : 2) * wave);
      actor.face.y = actor.head.y;
      actor.leftArm.rotation = actor.datum.status === 'running' ? wave * 0.18 : wave * 0.05;
      actor.rightArm.rotation = actor.datum.status === 'idle' ? wave * 0.04 : -wave * 0.16;
      actor.laptop.alpha = actor.datum.status === 'running' ? 0.78 + Math.sin(time / 110 + index) * 0.16 : 1;
      if (actor.statusMark) {
        actor.statusMark.y = -106 + Math.round(Math.sin(time / 180 + index) * 4);
      }
    });
  }

  private scaleWorld = () => {
    if (!this.worldRoot) return;
    const scale = Math.min(this.scale.width / SCENE_WIDTH, this.scale.height / SCENE_HEIGHT);
    this.worldRoot.setScale(scale);
    this.worldRoot.x = Math.floor((this.scale.width - SCENE_WIDTH * scale) / 2);
    this.worldRoot.y = Math.floor((this.scale.height - SCENE_HEIGHT * scale) / 2);
  };

  private drawEmptyTeamHint() {
    if (!this.worldRoot) return;
    const panel = this.add.container(610, 450);
    addRect(this, panel, 0, 0, 330, 78, 0xf6f0e6, 0x665f58);
    addLabel(this, panel, '当前会话还没有团队成员', 28, 24, 22, '#414852');
    this.worldRoot.add(panel);
  }

  private createAgent(datum: AgentOfficeDatum, index: number) {
    const [x, y] = slotFor(index);
    const root = this.add.container(x, y);
    root.setSize(178, 178);
    root.setInteractive(new Phaser.Geom.Rectangle(-86, -112, 214, 230), Phaser.Geom.Rectangle.Contains);
    root.on('pointerdown', () => {
      this.onInspectAgent(datum.agent.id);
      this.onSelectAgent(datum.agent.id);
    });
    root.on('pointerover', () => {
      root.setDepth(20);
      this.onHoverAgent(datum.agent.id);
    });
    root.on('pointerout', () => {
      root.setDepth(1);
      this.onHoverAgent(null);
    });

    this.drawSpeech(root, datum);
    const shirt = statusColor(datum.status);
    addRect(this, root, -44, -18, 88, 18, 0x1f2634, 0x131922);
    addRect(this, root, -30, -12, 60, 58, shirt, 0x2a2422);
    const leftArm = addRect(this, root, -54, 2, 24, 44, 0xf0bf88, 0x7a4b2b);
    const rightArm = addRect(this, root, 30, 2, 24, 44, 0xf0bf88, 0x7a4b2b);
    leftArm.setOrigin(0.5, 0);
    rightArm.setOrigin(0.5, 0);

    const head = addRect(this, root, -34, -70, 68, 58, 0xf0bf88, 0x7a4b2b);
    const face = this.add.container(0, -70);
    addPixel(this, face, -21, 21, 8, 8, 0x171717);
    addPixel(this, face, 13, 21, 8, 8, 0x171717);
    addPixel(this, face, -28, 34, 9, 5, 0xee8f78);
    addPixel(this, face, 20, 34, 9, 5, 0xee8f78);
    addPixel(this, face, -10, datum.status === 'running' ? 43 : 42, datum.status === 'running' ? 24 : 20, datum.status === 'running' ? 7 : 4, datum.status === 'running' ? 0x8e241d : 0x7a4b2b);
    root.add(face);

    const hair = hairColor(index);
    addRect(this, root, -42, -78, 84, 20, hair, 0x2a1b14);
    for (let hx = -36; hx < 32; hx += 14) {
      addPixel(this, root, hx, -58, 12, 10, hair);
    }
    if (index % 3 === 1) {
      addRect(this, root, -30, -52, 14, 20, 0x202936, 0x111820);
      addRect(this, root, 18, -52, 14, 20, 0x202936, 0x111820);
    }

    const laptop = addRect(this, root, -32, 34, 66, 44, 0xd9d5cc, 0x59606a);
    addPixel(this, root, -8, 43, 14, 8, 0x7f8790);
    addPixel(this, root, -29, 73, 22, 8, 0x2e3440);
    addPixel(this, root, 10, 73, 22, 8, 0x2e3440);

    let statusMark: Phaser.GameObjects.Text | undefined;
    if (datum.status === 'running') {
      statusMark = addLabel(this, root, '!!', -58, -106, 26, '#d9543c');
    } else if (datum.status === 'idle' && index % 3 === 0) {
      statusMark = addLabel(this, root, 'Zz', -62, -108, 24, '#4f82bd');
    } else if (datum.mood === '听音乐') {
      statusMark = addLabel(this, root, '♫', 74, -92, 24, '#7f56c6');
      addLabel(this, root, '♪', 96, -72, 20, '#7f56c6');
    }

    if (datum.agent.id === this.selectedAgentId) {
      const marker = this.add.rectangle(-94, -116, 226, 230).setOrigin(0, 0);
      marker.setStrokeStyle(4, 0xffd66d, 0.92);
      root.add(marker);
    }

    this.worldRoot?.add(root);
    return {
      datum,
      root,
      head,
      face,
      leftArm,
      rightArm,
      laptop,
      statusMark,
      baseY: y,
      phase: index * 0.72,
    };
  }

  private drawSpeech(root: Phaser.GameObjects.Container, datum: AgentOfficeDatum) {
    addRect(this, root, 18, -110, 124, 58, 0xfffbf2, 0x665f58);
    addRect(this, root, 28, -54, 18, 14, 0xfffbf2, 0x665f58);
    addLabel(this, root, datum.agent.name || datum.agent.id, 32, -102, 15, '#1f252d');
    addLabel(this, root, datum.mood, 32, -78, 15, '#1f252d');
  }
}

export function PixelOfficeScene({
  conversation,
  items,
  runningRunByAgent,
  selectedAgentId,
  contextUsage,
  onSelectAgent,
  onExit,
}: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const gameRef = useRef<Phaser.Game | null>(null);
  const sceneRef = useRef<OfficeScene | null>(null);
  const [hoveredAgentId, setHoveredAgentId] = useState<string | null>(null);
  const [inspectedAgentId, setInspectedAgentId] = useState<string | null>(null);
  const agents = conversation?.participants || [];
  const data = useMemo(
    () => buildAgentData(agents, items, runningRunByAgent, selectedAgentId, contextUsage),
    [agents, contextUsage, items, runningRunByAgent, selectedAgentId],
  );
  const hoveredDatum = data.find((item) => item.agent.id === hoveredAgentId) || null;
  const inspectedDatum = data.find((item) => item.agent.id === inspectedAgentId) || null;
  const detailDatum = hoveredDatum || inspectedDatum;

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    const scene = new OfficeScene({
      data,
      selectedAgentId,
      onSelectAgent,
      onInspectAgent: setInspectedAgentId,
      onHoverAgent: setHoveredAgentId,
    });
    sceneRef.current = scene;
    const game = new Phaser.Game({
      type: Phaser.AUTO,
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
    gameRef.current = game;
    return () => {
      game.destroy(true);
      gameRef.current = null;
      sceneRef.current = null;
    };
  }, []);

  useEffect(() => {
    const scene = sceneRef.current;
    if (!scene) return;
    if (scene.scene.isActive()) {
      scene.scene.restart({
        data,
        selectedAgentId,
        onSelectAgent,
        onInspectAgent: setInspectedAgentId,
        onHoverAgent: setHoveredAgentId,
      });
      return;
    }
    scene.scene.start('OfficeScene', {
      data,
      selectedAgentId,
      onSelectAgent,
      onInspectAgent: setInspectedAgentId,
      onHoverAgent: setHoveredAgentId,
    });
  }, [data, onSelectAgent, selectedAgentId]);

  return (
    <main className="pixel-office-page" aria-label="像素办公室团队场景">
      <div className="pixel-office-stage" ref={hostRef} />
      <button className="pixel-office-exit" type="button" onClick={onExit}>返回聊天</button>
      {detailDatum && (
        <aside className="pixel-office-detail">
          <strong>{detailDatum.agent.name || detailDatum.agent.id}</strong>
          <span>{statusLabel(detailDatum.status)} · {detailDatum.mood}</span>
          <p>{detailDatum.work}</p>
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
              <dt>Token</dt>
              <dd>{detailDatum.tokenText}</dd>
            </div>
          </dl>
        </aside>
      )}
    </main>
  );
}
