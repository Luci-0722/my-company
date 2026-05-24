import { useEffect, useMemo, useRef, useState } from 'react';
import { Application, Assets, Container, Graphics, Rectangle, Sprite, Text, type Texture, type Ticker } from 'pixi.js';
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
  placeholder?: boolean;
};

type ActorRef = {
  group: Container;
  head: Graphics;
  leftArm: Graphics;
  rightArm: Graphics;
  laptop: Graphics;
  status: AgentOfficeStatus;
};

type SceneMode = 'bitmap' | 'drawn';

type Props = {
  conversation: Conversation | null;
  items: TimelineItem[];
  runningRunByAgent: Record<string, string>;
  selectedAgentId: string;
  contextUsage: ContextUsage | null;
  onSelectAgent: (agentId: string) => void;
  onExit: () => void;
};

const SCENE_WIDTH = 1536;
const SCENE_HEIGHT = 1024;
const TEXT_FONT = 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace';
const OFFICE_BACKGROUND_SRC = '/assets/pixel-office-bg.png';
const SAMPLE_AGENTS: ConversationAgent[] = [
  { id: 'sample-1', type: 'demo', name: '小明', description: '打瞌睡', joinedAt: '' },
  { id: 'sample-2', type: 'demo', name: '小红', description: '玩手机', joinedAt: '' },
  { id: 'sample-3', type: 'demo', name: '小刚', description: '努力工作', joinedAt: '' },
  { id: 'sample-4', type: 'demo', name: '小华', description: '代码开发', joinedAt: '' },
  { id: 'sample-5', type: 'demo', name: '小李', description: '喝咖啡', joinedAt: '' },
  { id: 'sample-6', type: 'demo', name: '小英', description: '数据分析', joinedAt: '' },
  { id: 'sample-7', type: 'demo', name: '小强', description: '思考中', joinedAt: '' },
  { id: 'sample-8', type: 'demo', name: '小艺', description: '设计中', joinedAt: '' },
  { id: 'sample-9', type: 'demo', name: '小凯', description: '调研资料', joinedAt: '' },
  { id: 'sample-10', type: 'demo', name: '小乐', description: '听音乐', joinedAt: '' },
  { id: 'sample-11', type: 'demo', name: '小王', description: '赶进度', joinedAt: '' },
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

function currentTask(conversation: Conversation | null, items: TimelineItem[]) {
  const latestUser = [...items].reverse().find((item) => item.kind === 'message' && item.role === 'user');
  if (latestUser?.kind === 'message') {
    return compactText(latestUser.content, 42);
  }
  return compactText(conversation?.title?.trim() || '等待新的任务', 42);
}

function buildAgentData(
  agents: ConversationAgent[],
  items: TimelineItem[],
  runningRunByAgent: Record<string, string>,
  selectedAgentId: string,
  contextUsage: ContextUsage | null,
): AgentOfficeDatum[] {
  const sourceAgents = agents.length > 0 ? agents : SAMPLE_AGENTS;
  return sourceAgents.map((agent, index) => {
    const agentItems = items.filter((item) => itemAgentId(item) === agent.id);
    const latest = [...agentItems].reverse().find((item) => item.kind !== 'status' || item.text.trim());
    const hasRunningTool = agentItems.some((item) => item.kind === 'tool' && item.status === 'running');
    const placeholder = agents.length === 0;
    const status: AgentOfficeStatus = runningRunByAgent[agent.id]
      ? 'running'
      : agent.id === selectedAgentId
        ? 'selected'
        : hasRunningTool || agentItems.length > 0
          ? 'working'
          : placeholder && index === 2
            ? 'running'
            : placeholder && [3, 5, 7, 8].includes(index)
              ? 'working'
              : 'idle';
    const tokenText = placeholder
      ? `${1200 + index * 230} tokens，展示数据`
      : agent.id === selectedAgentId && contextUsage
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
      placeholder,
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
  if (status === 'running') return 0xe15a35;
  if (status === 'selected') return 0x60b45b;
  if (status === 'working') return 0xd49b3a;
  return 0x4f82bd;
}

function panel(parent: Container, x: number, y: number, width: number, height: number, color = 0x202938, stroke = 0x0c1119) {
  const shadow = new Graphics();
  shadow.rect(x + 5, y + 5, width, height).fill({ color: 0x000000, alpha: 0.28 });
  parent.addChild(shadow);
  const shape = new Graphics();
  shape.rect(x, y, width, height).fill({ color }).stroke({ color: stroke, width: 4 });
  shape.rect(x + 4, y + 4, width - 8, height - 8).stroke({ color: 0x465268, width: 2, alpha: 0.9 });
  parent.addChild(shape);
  return shape;
}

function rect(parent: Container, x: number, y: number, width: number, height: number, color: number, stroke = 0x000000, alpha = 1) {
  const shape = new Graphics();
  shape.rect(x, y, width, height).fill({ color, alpha }).stroke({ color: stroke, width: 3, alpha: 0.36 });
  parent.addChild(shape);
  return shape;
}

function pixel(parent: Container, x: number, y: number, width: number, height: number, color: number, alpha = 1) {
  const shape = new Graphics();
  shape.rect(Math.round(x), Math.round(y), width, height).fill({ color, alpha });
  parent.addChild(shape);
  return shape;
}

function text(parent: Container, value: string, x: number, y: number, size = 18, color = 0x1f252d, weight: 'normal' | 'bold' = 'bold') {
  const label = new Text({
    text: value,
    style: {
      fill: color,
      fontFamily: TEXT_FONT,
      fontSize: size,
      fontWeight: weight,
    },
  });
  label.x = Math.round(x);
  label.y = Math.round(y);
  label.resolution = 2;
  parent.addChild(label);
  return label;
}

function drawPlant(parent: Container, x: number, y: number, scale = 1) {
  const plant = new Container();
  plant.x = x;
  plant.y = y;
  plant.scale.set(scale);
  rect(plant, -14, 44, 34, 34, 0xb87c44, 0x5c3b24);
  rect(plant, -20, 36, 46, 12, 0xd2a05f, 0x5c3b24);
  const leaves = [
    [-20, 22, 28, 16], [0, 12, 30, 18], [-10, 2, 24, 16],
    [14, 24, 28, 16], [-30, 34, 30, 16],
  ];
  leaves.forEach(([lx, ly, lw, lh]) => rect(plant, lx, ly, lw, lh, 0x5aa35f, 0x2f5f36));
  parent.addChild(plant);
}

function drawWindow(parent: Container, x: number, y: number) {
  rect(parent, x, y, 220, 120, 0x6da7d9, 0x33465d);
  rect(parent, x + 8, y + 8, 96, 104, 0x9ed1ed, 0x587c96);
  rect(parent, x + 116, y + 8, 96, 104, 0x8fc6e6, 0x587c96);
  rect(parent, x + 24, y + 78, 72, 28, 0x65a850, 0x3d7438);
  rect(parent, x + 130, y + 76, 64, 30, 0x77b553, 0x3d7438);
  rect(parent, x + 42, y + 48, 46, 18, 0xffffff, 0xffffff, 0.8);
  rect(parent, x + 136, y + 38, 52, 22, 0xffffff, 0xffffff, 0.8);
}

function drawSmallShelf(parent: Container, x: number, y: number) {
  rect(parent, x, y, 112, 92, 0x8f6034, 0x4e321f);
  for (let row = 0; row < 2; row += 1) {
    for (let col = 0; col < 5; col += 1) {
      rect(parent, x + 12 + col * 18, y + 14 + row * 30, 12, 22, [0x4f78a1, 0xb88943, 0x557f4a, 0xd0a94b][(row + col) % 4], 0x3b2a1f);
    }
  }
}

function drawCouch(parent: Container, x: number, y: number) {
  rect(parent, x, y + 34, 92, 52, 0x48669a, 0x2f405c);
  rect(parent, x + 8, y, 76, 46, 0x5a76ad, 0x2f405c);
  rect(parent, x - 10, y + 28, 18, 52, 0x3d5682, 0x2f405c);
  rect(parent, x + 84, y + 28, 18, 52, 0x3d5682, 0x2f405c);
  rect(parent, x + 8, y + 78, 16, 18, 0x2e2c31, 0x1d1c20);
  rect(parent, x + 70, y + 78, 16, 18, 0x2e2c31, 0x1d1c20);
}

function drawPrinter(parent: Container, x: number, y: number) {
  rect(parent, x, y + 28, 74, 60, 0xe9e9e3, 0x8b9098);
  rect(parent, x + 8, y, 58, 34, 0xf8f8f4, 0x9aa0a8);
  rect(parent, x + 12, y + 46, 50, 14, 0xb8c4c9, 0x6e7780);
  rect(parent, x + 20, y + 68, 34, 12, 0xffffff, 0x9aa0a8);
}

function drawCopyTable(parent: Container, x: number, y: number) {
  rect(parent, x, y, 92, 70, 0x9b6a3a, 0x4e321f);
  rect(parent, x + 8, y + 10, 30, 24, 0x557f4a, 0x355a31);
  rect(parent, x + 44, y + 8, 28, 28, 0x5aa35f, 0x355a31);
  rect(parent, x + 8, y + 45, 72, 12, 0xc3a071, 0x59402f);
}

function drawBackground(parent: Container) {
  rect(parent, 0, 0, SCENE_WIDTH, SCENE_HEIGHT, 0xd8d0c2, 0xa79d91);
  rect(parent, 0, 0, SCENE_WIDTH, 292, 0xdfd6c8, 0xb5aa99);
  const floor = new Graphics();
  floor.rect(0, 292, SCENE_WIDTH, SCENE_HEIGHT - 292).fill({ color: 0xd4ccbf });
  for (let x = 0; x <= SCENE_WIDTH; x += 48) floor.moveTo(x, 292).lineTo(x, SCENE_HEIGHT);
  for (let y = 292; y <= SCENE_HEIGHT; y += 48) floor.moveTo(0, y).lineTo(SCENE_WIDTH, y);
  floor.stroke({ color: 0xbeb4a8, width: 2, alpha: 0.82 });
  parent.addChild(floor);
  for (let x = 96; x < SCENE_WIDTH - 96; x += 96) {
    for (let y = 326; y < SCENE_HEIGHT - 70; y += 96) {
      pixel(parent, x + ((x + y) % 3) * 8, y + ((x + y) % 5) * 5, 6, 6, 0xc7beb2, 0.45);
      pixel(parent, x + 35, y + 22, 4, 4, 0xe3ddd4, 0.42);
    }
  }
  rect(parent, 0, 292, SCENE_WIDTH, 8, 0x9b8776, 0x705b4b);

  rect(parent, 48, 132, 82, 158, 0x333c4b, 0x1d2430);
  rect(parent, 68, 168, 42, 54, 0x8ab7d7, 0x4f657d);
  rect(parent, 0, 300, 72, 560, 0x8a6a56, 0x594536);
  for (let y = 330; y < 780; y += 70) {
    rect(parent, 18, y, 38, 8, 0x6f5446, 0x594536);
  }
  drawWindow(parent, 170, 100);
  drawWindow(parent, 390, 100);
  drawPlant(parent, 444, 182, 1.1);
  rect(parent, 456, 122, 54, 54, 0xd6c0a0, 0x6d5d4b);
  rect(parent, 468, 134, 30, 30, 0xf4efe5, 0x6d5d4b);
  pixel(parent, 482, 140, 4, 16, 0x2b313a);
  pixel(parent, 486, 152, 12, 4, 0x2b313a);
  rect(parent, 540, 122, 208, 136, 0xf4efe5, 0x6d6871);
  text(parent, '今日任务', 562, 140, 18, 0x252833);
  text(parent, '1. 需求调研', 560, 174, 16, 0x252833, 'normal');
  text(parent, '2. 方案设计', 560, 202, 16, 0x252833, 'normal');
  text(parent, '3. 开发实现', 560, 230, 16, 0x252833, 'normal');
  rect(parent, 790, 110, 90, 178, 0x344154, 0x1b2533);
  text(parent, '会议室', 798, 124, 18, 0x1d2430);
  rect(parent, 812, 154, 42, 58, 0x8ab7d7, 0x50627a);
  drawSmallShelf(parent, 930, 150);
  drawSmallShelf(parent, 1038, 150);
  rect(parent, 1110, 125, 86, 140, 0xf4efe5, 0x6d6871);
  text(parent, 'TEAM', 1132, 144, 18, 0x1f252d);
  text(parent, 'WORK', 1128, 174, 18, 0x1f252d);
  text(parent, 'DREAM', 1124, 204, 18, 0x1f252d);
  text(parent, 'WORK', 1128, 234, 18, 0x1f252d);
  rect(parent, 1210, 150, 52, 140, 0x4d9fd8, 0x2c668c);
  for (let y = 164; y < 270; y += 22) pixel(parent, 1220, y, 32, 8, 0x9ed1ed, 0.65);
  rect(parent, 1270, 140, 100, 155, 0xc23c2d, 0x6b221c);
  for (let row = 0; row < 3; row += 1) {
    for (let col = 0; col < 3; col += 1) {
      rect(parent, 1288 + col * 24, 166 + row * 28, 16, 20, 0xf7d36e, 0x67431f);
    }
  }
  rect(parent, 1405, 128, 82, 166, 0x2f3b4c, 0x1c2431);
  rect(parent, 1426, 168, 42, 54, 0x8ab7d7, 0x4f657d);
  rect(parent, 1402, 118, 88, 28, 0x3f9144, 0x255428);
  text(parent, '休息区', 1418, 122, 17, 0xffffff);
  drawPlant(parent, 1490, 210, 1.05);
  drawPlant(parent, 52, 575, 1.15);
  drawCouch(parent, 18, 672);
  drawCopyTable(parent, 1436, 650);
  drawPrinter(parent, 1450, 746);
  drawPlant(parent, 1490, 602, 1.15);
}

function progress(parent: Container, x: number, y: number, width: number, ratio: number, color: number) {
  rect(parent, x, y, width, 12, 0x344052, 0x1a2230);
  rect(parent, x, y, Math.max(6, width * Math.min(Math.max(ratio, 0), 1)), 12, color, color);
}

function drawTeamIcon(parent: Container, x: number, y: number) {
  pixel(parent, x + 14, y, 18, 14, 0xffd08a);
  pixel(parent, x + 6, y + 14, 34, 22, 0xffd08a);
  pixel(parent, x, y + 8, 12, 12, 0xffd08a);
  pixel(parent, x + 34, y + 8, 12, 12, 0xffd08a);
  pixel(parent, x + 8, y + 30, 10, 14, 0xf3ad5b);
  pixel(parent, x + 28, y + 30, 10, 14, 0xf3ad5b);
}

function drawTrophyIcon(parent: Container, x: number, y: number) {
  pixel(parent, x + 18, y + 6, 28, 28, 0xffc84d);
  pixel(parent, x + 12, y + 10, 8, 16, 0xffd56e);
  pixel(parent, x + 46, y + 10, 8, 16, 0xffd56e);
  pixel(parent, x + 26, y + 34, 12, 16, 0xffc84d);
  pixel(parent, x + 18, y + 50, 28, 8, 0xffc84d);
  pixel(parent, x + 24, y + 14, 16, 6, 0xffef9c);
}

function drawBarsIcon(parent: Container, x: number, y: number) {
  pixel(parent, x + 10, y + 42, 10, 16, 0xffd56e);
  pixel(parent, x + 26, y + 30, 10, 28, 0xffd56e);
  pixel(parent, x + 42, y + 14, 10, 44, 0xffd56e);
  pixel(parent, x + 8, y + 58, 48, 4, 0xffef9c);
}

function drawGearIcon(parent: Container, x: number, y: number) {
  pixel(parent, x + 22, y + 8, 18, 46, 0xf2f4f7);
  pixel(parent, x + 8, y + 22, 46, 18, 0xf2f4f7);
  pixel(parent, x + 14, y + 14, 34, 34, 0xf2f4f7);
  pixel(parent, x + 24, y + 24, 14, 14, 0x202938);
}

function drawMenuIcon(parent: Container, x: number, y: number, kind: number) {
  if (kind === 0) {
    pixel(parent, x + 12, y + 10, 28, 34, 0xffcf62);
    pixel(parent, x + 18, y + 4, 16, 10, 0xf4f0db);
    pixel(parent, x + 18, y + 20, 20, 4, 0x5c4430);
    pixel(parent, x + 18, y + 30, 20, 4, 0x5c4430);
    return;
  }
  if (kind === 1) {
    drawTeamIcon(parent, x + 5, y + 5);
    return;
  }
  if (kind === 2) {
    pixel(parent, x + 10, y + 8, 18, 38, 0xf1d28a);
    pixel(parent, x + 30, y + 8, 18, 38, 0xf7e2a7);
    pixel(parent, x + 14, y + 14, 10, 4, 0x5c4430);
    pixel(parent, x + 34, y + 14, 10, 4, 0x5c4430);
    return;
  }
  if (kind === 3) {
    drawBarsIcon(parent, x, y - 8);
    return;
  }
  pixel(parent, x + 16, y + 8, 28, 28, 0xdfe7f2);
  pixel(parent, x + 10, y + 22, 40, 22, 0x85b6d6);
  pixel(parent, x + 18, y + 26, 6, 6, 0x202938);
  pixel(parent, x + 36, y + 26, 6, 6, 0x202938);
  pixel(parent, x + 28, y, 4, 10, 0x85b6d6);
}

function drawHud(parent: Container, teamName: string, task: string, agentCount: number, contextUsage: ContextUsage | null, completedCount: number) {
  panel(parent, 16, 16, 276, 92);
  text(parent, 'Agent Teams', 94, 38, 23, 0xffffff);
  text(parent, `Lv. ${Math.max(1, agentCount + 3)}`, 34, 76, 17, 0xffffff);
  progress(parent, 95, 79, 72, agentCount / 12, 0x36a5ee);
  text(parent, `${agentCount * 400 + 700} / 4800`, 180, 72, 16, 0xd8dde7, 'normal');
  drawTeamIcon(parent, 34, 36);

  panel(parent, 346, 16, 850, 78);
  text(parent, '团队效率', 378, 30, 16, 0xffffff);
  text(parent, `${Math.min(99, 70 + completedCount * 5)}%`, 378, 56, 28, 0xffffff);
  const chart = new Graphics();
  chart.moveTo(455, 78).lineTo(478, 64).lineTo(496, 72).lineTo(518, 54).lineTo(540, 66).lineTo(570, 36);
  chart.stroke({ color: 0x9bdd35, width: 4 });
  parent.addChild(chart);
  rect(parent, 590, 26, 1, 56, 0x465268, 0x465268);
  text(parent, '任务进度', 615, 30, 16, 0xffffff);
  text(parent, `${Math.min(99, Math.round((completedCount / Math.max(agentCount, 1)) * 100))}%`, 670, 56, 24, 0xffffff);
  progress(parent, 620, 64, 38, completedCount / Math.max(agentCount, 1), 0x9bdd35);
  rect(parent, 794, 26, 1, 56, 0x465268, 0x465268);
  text(parent, '当前任务', 824, 30, 16, 0xffffff);
  text(parent, task, 824, 58, 18, 0xffe5ae);
  rect(parent, 1038, 26, 1, 56, 0x465268, 0x465268);
  text(parent, '团队士气', 1060, 30, 16, 0xffffff);
  text(parent, agentCount > 0 ? '高涨' : '待启动', 1100, 58, 24, 0x9bdd35);

  panel(parent, 1258, 18, 70, 70);
  drawTrophyIcon(parent, 1264, 24);
  panel(parent, 1350, 18, 70, 70);
  drawBarsIcon(parent, 1354, 24);
  panel(parent, 1442, 18, 70, 70);
  drawGearIcon(parent, 1448, 22);
}

function drawHudOverlay(parent: Container, task: string, agentCount: number, completedCount: number) {
  text(parent, 'Agent Teams', 92, 38, 23, 0xffffff);
  text(parent, `Lv. ${Math.max(1, agentCount + 3)}`, 34, 76, 17, 0xffffff);
  progress(parent, 95, 80, 72, agentCount / 12, 0x36a5ee);
  text(parent, `${agentCount * 400 + 700} / 4800`, 180, 72, 16, 0xd8dde7, 'normal');
  text(parent, '团队效率', 378, 30, 16, 0xffffff);
  text(parent, `${Math.min(99, 70 + completedCount * 5)}%`, 378, 56, 28, 0xffffff);
  text(parent, '任务进度', 615, 30, 16, 0xffffff);
  text(parent, `${Math.min(99, Math.round((completedCount / Math.max(agentCount, 1)) * 100))}%`, 670, 56, 24, 0xffffff);
  progress(parent, 620, 64, 38, completedCount / Math.max(agentCount, 1), 0x9bdd35);
  text(parent, '当前任务', 824, 30, 16, 0xffffff);
  text(parent, task, 824, 58, 18, 0xffe5ae);
  text(parent, '团队士气', 1060, 30, 16, 0xffffff);
  text(parent, agentCount > 0 ? '高涨' : '待启动', 1100, 58, 24, 0x9bdd35);
}

function drawBottomPanels(parent: Container, conversation: Conversation | null, task: string, data: AgentOfficeDatum[]) {
  panel(parent, 18, 860, 260, 84);
  text(parent, '当前项目', 36, 876, 16, 0xffffff);
  text(parent, conversation?.workspacePath?.split('/').pop() || conversation?.team?.name || '未选择项目', 36, 904, 21, 0xffffff);
  progress(parent, 38, 928, 174, data.length / 8, 0x2fa9f4);
  text(parent, `${Math.min(99, 40 + data.length * 7)}%`, 224, 918, 18, 0xffffff);

  panel(parent, 390, 878, 555, 68);
  const labels = ['任务看板', '成员管理', '知识库', '数据报表', '智能助手'];
  labels.forEach((label, index) => {
    const x = 426 + index * 108;
    drawMenuIcon(parent, x - 4, 892, index);
    text(parent, label, x - 8, 928, 15, 0xffffff);
    if (index > 0) rect(parent, x - 28, 890, 1, 44, 0x465268, 0x465268);
  });

  panel(parent, 1204, 858, 318, 92);
  text(parent, '系统通知', 1224, 876, 18, 0xffffff);
  const notices = data.slice(0, 3);
  if (notices.length === 0) {
    text(parent, `等待任务：“${task}”`, 1225, 910, 14, 0xbdd7ff, 'normal');
  } else {
    notices.forEach((datum, index) => {
      text(parent, `• ${datum.agent.name || datum.agent.id}：${datum.work}`, 1225, 906 + index * 20, 14, 0xbdd7ff, 'normal');
    });
  }
}

function drawBottomOverlay(parent: Container, conversation: Conversation | null, task: string, data: AgentOfficeDatum[]) {
  text(parent, '当前项目', 36, 876, 16, 0xffffff);
  text(parent, conversation?.workspacePath?.split('/').pop() || conversation?.team?.name || '未选择项目', 36, 904, 21, 0xffffff);
  progress(parent, 38, 928, 174, data.length / 8, 0x2fa9f4);
  text(parent, `${Math.min(99, 40 + data.length * 7)}%`, 224, 918, 18, 0xffffff);
  const labels = ['任务看板', '成员管理', '知识库', '数据报表', '智能助手'];
  labels.forEach((label, index) => {
    text(parent, label, 464 + index * 108, 928, 15, 0xffffff);
  });
  text(parent, '系统通知', 1224, 876, 18, 0xffffff);
  data.slice(0, 3).forEach((datum, index) => {
    text(parent, `• ${datum.agent.name || datum.agent.id}：${datum.work}`, 1225, 906 + index * 20, 14, 0xbdd7ff, 'normal');
  });
  if (data.length === 0) {
    text(parent, `等待任务：“${task}”`, 1225, 910, 14, 0xbdd7ff, 'normal');
  }
}

function deskSlots(count: number, mode: SceneMode) {
  const bitmapSlots = [
    [315, 425], [565, 425], [825, 425], [1085, 425], [1335, 425],
    [315, 620], [565, 620], [825, 620], [1085, 620],
    [430, 800], [735, 800], [1105, 800],
  ];
  const drawnSlots = [
    [265, 430], [520, 430], [775, 430], [1030, 430], [1285, 430],
    [265, 640], [520, 640], [775, 640], [1030, 640],
    [390, 818], [690, 818], [990, 818],
  ];
  const base = mode === 'bitmap' ? bitmapSlots : drawnSlots;
  return base.slice(0, Math.max(1, count));
}

function drawDesk(parent: Container, index: number) {
  rect(parent, -84, 10, 28, 58, 0x2f3b4c, 0x1c2531);
  rect(parent, -78, 18, 170, 70, 0xc3a071, 0x59402f);
  rect(parent, -78, 18, 170, 12, 0xd5b681, 0x6b4d34);
  rect(parent, -72, 88, 28, 42, 0x5a493d, 0x2f2824);
  rect(parent, 58, 88, 28, 42, 0x5a493d, 0x2f2824);
  rect(parent, -62, 38, 45, 44, 0xd8d4cb, 0x5d636d);
  for (let x = -56; x < -24; x += 8) pixel(parent, x, 54, 5, 3, 0xb4bac0);
  rect(parent, -46, 80, 22, 9, 0x555a62, 0x30343b);
  rect(parent, 22, 36, 20, 34, 0x304d62, 0x1f2e3a);
  rect(parent, 48, 48, 18, 22, 0xf1f0e9, 0x8f8c83);
  rect(parent, -10, 42, 14, 20, 0x557f4a, 0x355a31);
  rect(parent, 68, 24, 18, 34, [0x345b86, 0x4c565f, 0x965035][index % 3], 0x26313c);
  rect(parent, 32, 20, 18, 8, 0xffffff, 0xb4b4aa);
  rect(parent, -74, 26, 14, 18, 0x263a52, 0x172331);
  if (index % 4 === 0) {
    rect(parent, -22, 18, 20, 18, 0xf0c36a, 0x6b4d34);
  }
  if (index % 5 === 0) {
    rect(parent, 72, 62, 18, 16, 0x2f7f47, 0x1c4f2c);
  }
}

function drawSpeech(parent: Container, datum: AgentOfficeDatum) {
  rect(parent, 20, -94, 120, 54, 0xffffff, 0x665f58);
  rect(parent, 24, -42, 18, 14, 0xffffff, 0x665f58);
  text(parent, datum.agent.name || datum.agent.id, 34, -86, 15, 0x1f252d);
  text(parent, `${datum.mood}`, 34, -62, 15, 0x1f252d);
}

function drawBitmapBubbleText(parent: Container, datum: AgentOfficeDatum, index: number) {
  const bubbleOffsets = [
    [40, -88], [48, -88], [70, -84], [50, -86], [48, -88],
    [44, -82], [54, -82], [58, -82], [62, -82],
    [48, -82], [76, -82], [80, -82],
  ];
  const [x, y] = bubbleOffsets[index] || [48, -84];
  text(parent, datum.agent.name || datum.agent.id, x, y, 14, 0x1f252d);
  text(parent, datum.mood, x, y + 22, 14, 0x1f252d, 'normal');
}

function emptyActorRef(group: Container, status: AgentOfficeStatus): ActorRef {
  const head = new Graphics();
  const leftArm = new Graphics();
  const rightArm = new Graphics();
  const laptop = new Graphics();
  head.alpha = 0;
  leftArm.alpha = 0;
  rightArm.alpha = 0;
  laptop.alpha = 0;
  group.addChild(head, leftArm, rightArm, laptop);
  return { group, head, leftArm, rightArm, laptop, status };
}

function drawAgentDesk(
  root: Container,
  datum: AgentOfficeDatum,
  index: number,
  mode: SceneMode,
  selected: boolean,
  onSelectAgent: (agentId: string) => void,
  onInspectAgent: (agentId: string) => void,
  onHoverAgent: (agentId: string | null) => void,
): ActorRef {
  const [x, y] = deskSlots(index + 1, mode)[index] || [260 + (index % 4) * 260, 430 + Math.floor(index / 4) * 200];
  const group = new Container();
  group.x = x;
  group.y = y;
  group.eventMode = 'static';
  group.cursor = 'pointer';
  group.hitArea = new Rectangle(-90, -104, 230, 238);
  group.on('pointerdown', () => {
    onInspectAgent(datum.agent.id);
    if (!datum.placeholder) onSelectAgent(datum.agent.id);
  });
  group.on('pointerover', () => onHoverAgent(datum.agent.id));
  group.on('pointerout', () => onHoverAgent(null));
  if (mode === 'bitmap') {
    drawBitmapBubbleText(group, datum, index);
    if (datum.status === 'running') {
      text(group, '!!', -54, -72, 24, 0xe15a35);
    }
    if (datum.status === 'idle' && index % 3 === 0) {
      text(group, 'Zz', -62, -90, 24, 0x4f82bd);
    }
    if (datum.mood === '听音乐') {
      text(group, '♫', 70, -74, 24, 0x8659d6);
      text(group, '♪', 92, -54, 20, 0x8659d6);
    }
    if (selected) {
      const marker = new Graphics();
      marker.rect(-86, -100, 214, 210).stroke({ color: 0xffd66d, width: 4, alpha: 0.9 });
      group.addChild(marker);
    }
    root.addChild(group);
    return emptyActorRef(group, datum.status);
  }
  drawSpeech(group, datum);
  drawDesk(group, index);

  const shirt = statusColor(datum.status);
  rect(group, -46, -12, 92, 10, 0x202838, 0x131922);
  rect(group, -28, -12, 54, 50, shirt, 0x2a2422);
  const head = rect(group, -34, -62, 64, 54, 0xf0bf88, 0x7a4b2b);
  pixel(group, -24, -54, 12, 6, 0xffd1a1, 0.6);
  pixel(group, 12, -54, 10, 6, 0xffd1a1, 0.55);
  rect(group, -42, -70, 80, 20, [0x4b2f21, 0x111111, 0xb47b35, 0x6d3d28][index % 4], 0x2a1b14);
  for (let hx = -36; hx < 30; hx += 16) pixel(group, hx, -50, 10, 8, [0x4b2f21, 0x111111, 0xb47b35, 0x6d3d28][index % 4]);
  rect(group, -46, -48, 14, 24, [0x4b2f21, 0x111111, 0xb47b35, 0x6d3d28][index % 4], 0x2a1b14);
  rect(group, 28, -48, 14, 24, [0x4b2f21, 0x111111, 0xb47b35, 0x6d3d28][index % 4], 0x2a1b14);
  rect(group, -20, -38, 8, 8, 0x1a1a1a, 0x1a1a1a);
  rect(group, 8, -38, 8, 8, 0x1a1a1a, 0x1a1a1a);
  pixel(group, -28, -28, 8, 5, 0xee8f78, 0.75);
  pixel(group, 22, -28, 8, 5, 0xee8f78, 0.75);
  if (index % 3 === 1) {
    rect(group, -28, -42, 12, 18, 0x1b2531, 0x111820);
    rect(group, 18, -42, 12, 18, 0x1b2531, 0x111820);
  }
  if (datum.status === 'running') {
    rect(group, -14, -20, 28, 8, 0x9a271f, 0x4c1711);
    text(group, '!!', -54, -72, 24, 0xe15a35);
  } else if (datum.status === 'idle') {
    rect(group, -10, -21, 20, 4, 0x7a4b2b, 0x7a4b2b);
    if (index % 3 === 0) text(group, 'Zz', -62, -90, 24, 0x4f82bd);
  } else {
    rect(group, -9, -19, 22, 5, 0x7a4b2b, 0x7a4b2b);
  }
  const leftArm = rect(group, -50, 0, 22, 42, 0xf0bf88, 0x7a4b2b);
  const rightArm = rect(group, 26, 0, 22, 42, 0xf0bf88, 0x7a4b2b);
  pixel(group, -46, 36, 16, 8, 0xf7c995);
  pixel(group, 30, 36, 16, 8, 0xf7c995);
  const laptop = rect(group, -28, 32, 60, 42, 0xd8d4cb, 0x5d636d);
  text(group, '●', -1, 40, 12, 0x7f8790);
  pixel(group, -26, 69, 18, 7, 0x2e3440);
  pixel(group, 10, 69, 18, 7, 0x2e3440);
  if (datum.mood === '听音乐') {
    text(group, '♫', 70, -74, 24, 0x8659d6);
    text(group, '♪', 92, -54, 20, 0x8659d6);
  }
  if (selected) {
    const marker = new Graphics();
    marker.rect(-92, -110, 240, 250).stroke({ color: 0xffd66d, width: 5, alpha: 0.95 });
    group.addChild(marker);
  }

  root.addChild(group);
  return { group, head, leftArm, rightArm, laptop, status: datum.status };
}

function drawBitmapBackground(root: Container, texture: Texture) {
  const sprite = new Sprite(texture);
  sprite.width = SCENE_WIDTH;
  sprite.height = SCENE_HEIGHT;
  root.addChild(sprite);
  const wash = new Graphics();
  wash.rect(0, 0, SCENE_WIDTH, SCENE_HEIGHT).fill({ color: 0xf4eadb, alpha: 0.08 });
  root.addChild(wash);
}

function drawScene(root: Container, conversation: Conversation | null, data: AgentOfficeDatum[], task: string, contextUsage: ContextUsage | null, onSelectAgent: (id: string) => void, onInspectAgent: (id: string) => void, onHoverAgent: (id: string | null) => void, selectedAgentId: string, backgroundTexture: Texture | null) {
  const mode: SceneMode = backgroundTexture ? 'bitmap' : 'drawn';
  if (backgroundTexture) {
    drawBitmapBackground(root, backgroundTexture);
  } else {
    drawBackground(root);
  }
  const completedCount = data.filter((datum) => datum.status === 'working' || datum.status === 'selected').length;
  if (mode === 'bitmap') {
    drawHudOverlay(root, task, data.length, completedCount);
  } else {
    drawHud(root, conversation?.team?.name || '未指定团队', task, data.length, contextUsage, completedCount);
  }
  const actors = data.map((datum, index) =>
    drawAgentDesk(root, datum, index, mode, datum.agent.id === selectedAgentId, onSelectAgent, onInspectAgent, onHoverAgent),
  );
  if (data.length === 0) {
    text(root, '当前会话还没有团队成员', 610, 485, 26, 0x4a5360);
  }
  if (mode === 'bitmap') {
    drawBottomOverlay(root, conversation, task, data);
  } else {
    drawBottomPanels(root, conversation, task, data);
  }
  return actors;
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
  const appRef = useRef<Application | null>(null);
  const tickerRef = useRef<((ticker: Ticker) => void) | null>(null);
  const [hoveredAgentId, setHoveredAgentId] = useState<string | null>(null);
  const [inspectedAgentId, setInspectedAgentId] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const [backgroundTexture, setBackgroundTexture] = useState<Texture | null>(null);
  const agents = conversation?.participants || [];
  const data = useMemo(
    () => buildAgentData(agents, items, runningRunByAgent, selectedAgentId, contextUsage),
    [agents, contextUsage, items, runningRunByAgent, selectedAgentId],
  );
  const selectedDatum = data.find((item) => item.agent.id === selectedAgentId) || data[0] || null;
  const hoveredDatum = data.find((item) => item.agent.id === hoveredAgentId) || null;
  const inspectedDatum = data.find((item) => item.agent.id === inspectedAgentId) || null;
  const detailDatum = hoveredDatum || inspectedDatum;
  const task = currentTask(conversation, items);

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    let cancelled = false;
    let initialized = false;
    const app = new Application();
    appRef.current = app;
    setReady(false);
    app.init({
      antialias: false,
      autoDensity: true,
      backgroundColor: 0x151920,
      resizeTo: host,
      resolution: Math.min(window.devicePixelRatio || 1, 2),
    }).then(() => {
      if (cancelled) {
        app.destroy(true);
        return;
      }
      initialized = true;
      app.canvas.className = 'pixel-office-canvas';
      host.appendChild(app.canvas);
      setReady(true);
    });
    return () => {
      cancelled = true;
      if (tickerRef.current) {
        app.ticker.remove(tickerRef.current);
        tickerRef.current = null;
      }
      if (initialized) app.destroy(true);
      appRef.current = null;
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    Assets.load<Texture>(OFFICE_BACKGROUND_SRC)
      .then((texture) => {
        if (!cancelled) {
          setBackgroundTexture(texture);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setBackgroundTexture(null);
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    const app = appRef.current;
    if (!ready || !app?.renderer) return;
    if (tickerRef.current) {
      app.ticker.remove(tickerRef.current);
      tickerRef.current = null;
    }
    app.stage.removeChildren();
    const root = new Container();
    app.stage.addChild(root);
    const actors = drawScene(root, conversation, data, task, contextUsage, onSelectAgent, setInspectedAgentId, setHoveredAgentId, selectedAgentId, backgroundTexture);

    const tick = (ticker: Ticker) => {
      const scale = Math.min(app.renderer.width / SCENE_WIDTH, app.renderer.height / SCENE_HEIGHT);
      root.scale.set(scale);
      root.x = Math.floor((app.renderer.width - SCENE_WIDTH * scale) / 2);
      root.y = Math.floor((app.renderer.height - SCENE_HEIGHT * scale) / 2);
      const elapsed = performance.now();
      actors.forEach((actor, index) => {
        const wave = Math.sin(elapsed / 230 + index * 0.65);
        actor.head.y = Math.round((actor.status === 'running' ? 4 : 2) * wave);
        actor.leftArm.rotation = actor.status === 'running' ? wave * 0.22 : wave * 0.06;
        actor.rightArm.rotation = actor.status === 'idle' ? wave * 0.04 : -wave * 0.18;
        actor.laptop.alpha = actor.status === 'running' ? 0.82 + Math.sin(elapsed / 120) * 0.16 : 1;
      });
      void ticker;
    };
    tickerRef.current = tick;
    app.ticker.add(tick);
    return () => {
      if (tickerRef.current === tick) {
        app.ticker.remove(tick);
        tickerRef.current = null;
      }
    };
  }, [backgroundTexture, conversation, contextUsage, data, onSelectAgent, ready, selectedAgentId, task]);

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
