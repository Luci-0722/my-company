import { useEffect, useMemo, useRef, useState } from 'react';
import { Application, Container, Graphics, Rectangle, Text, type Ticker } from 'pixi.js';
import type { Conversation, ConversationAgent, TimelineItem } from '../types/events';
import type { ContextUsage } from './Composer';

type AgentOfficeStatus = 'running' | 'selected' | 'working' | 'idle';

type AgentOfficeDatum = {
  agent: ConversationAgent;
  status: AgentOfficeStatus;
  work: string;
  activityCount: number;
  tokenText: string;
};

type Props = {
  conversation: Conversation | null;
  items: TimelineItem[];
  runningRunByAgent: Record<string, string>;
  selectedAgentId: string;
  contextUsage: ContextUsage | null;
  onSelectAgent: (agentId: string) => void;
};

const SCENE_WIDTH = 1400;
const SCENE_HEIGHT = 760;

function itemAgentId(item: TimelineItem) {
  return 'agentId' in item ? item.agentId || '' : '';
}

function summarizeItem(item: TimelineItem) {
  if (item.kind === 'message') {
    return item.content.trim() || (item.role === 'assistant' ? '正在整理回复' : '收到新的输入');
  }
  if (item.kind === 'tool') {
    return item.status === 'running' ? `正在调用 ${item.name}` : `${item.name}：${item.resultSummary || item.status}`;
  }
  if (item.kind === 'file') {
    return `编辑 ${item.path}`;
  }
  if (item.kind === 'self-review') {
    return item.status === 'running' ? '正在自审运行过程' : '完成自审';
  }
  return item.text;
}

function compactText(value: string, maxLength = 54) {
  const singleLine = value.replace(/\s+/g, ' ').trim();
  return singleLine.length > maxLength ? `${singleLine.slice(0, maxLength)}...` : singleLine;
}

function currentTask(conversation: Conversation | null, items: TimelineItem[]) {
  const latestUser = [...items].reverse().find((item) => item.kind === 'message' && item.role === 'user');
  if (latestUser?.kind === 'message') {
    return compactText(latestUser.content, 70);
  }
  return conversation?.title?.trim() || '等待新的任务';
}

function buildAgentData(
  agents: ConversationAgent[],
  items: TimelineItem[],
  runningRunByAgent: Record<string, string>,
  selectedAgentId: string,
  contextUsage: ContextUsage | null,
): AgentOfficeDatum[] {
  return agents.map((agent) => {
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
    return {
      agent,
      status,
      work: compactText(latest ? summarizeItem(latest) : agent.description || '等待分配任务'),
      activityCount: agentItems.length,
      tokenText,
    };
  });
}

function statusLabel(status: AgentOfficeStatus) {
  if (status === 'running') return '运行中';
  if (status === 'selected') return '已选中';
  if (status === 'working') return '有进展';
  return '待命';
}

function statusColor(status: AgentOfficeStatus) {
  if (status === 'running') return 0xd84f32;
  if (status === 'selected') return 0x2f7d51;
  if (status === 'working') return 0xc28c2b;
  return 0x627084;
}

function drawRect(parent: Container, x: number, y: number, width: number, height: number, color: number, stroke = 0x000000, alpha = 1) {
  const shape = new Graphics();
  shape.rect(x, y, width, height).fill({ color, alpha }).stroke({ color: stroke, width: 3, alpha: 0.32 });
  parent.addChild(shape);
  return shape;
}

function drawText(parent: Container, text: string, x: number, y: number, size = 18, color = 0x1f252d, weight: 'normal' | 'bold' = 'bold') {
  const label = new Text({
    text,
    style: {
      fill: color,
      fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace',
      fontSize: size,
      fontWeight: weight,
    },
  });
  label.x = x;
  label.y = y;
  label.resolution = 2;
  parent.addChild(label);
  return label;
}

function drawOffice(root: Container, task: string, teamName: string, agentCount: number) {
  drawRect(root, 0, 0, SCENE_WIDTH, SCENE_HEIGHT, 0xefe7d8, 0xb5aa99);
  const floor = new Graphics();
  floor.rect(0, 130, SCENE_WIDTH, SCENE_HEIGHT - 130).fill({ color: 0xd8d0c2 });
  for (let x = 0; x <= SCENE_WIDTH; x += 48) {
    floor.moveTo(x, 130).lineTo(x, SCENE_HEIGHT);
  }
  for (let y = 130; y <= SCENE_HEIGHT; y += 48) {
    floor.moveTo(0, y).lineTo(SCENE_WIDTH, y);
  }
  floor.stroke({ color: 0xbeb5a9, width: 2, alpha: 0.75 });
  root.addChild(floor);

  drawRect(root, 24, 22, 260, 84, 0x232b37, 0x0c1016);
  drawText(root, 'Agent Teams', 86, 42, 24, 0xffffff);
  drawText(root, `${teamName || '未指定团队'} · ${agentCount} 人`, 38, 76, 17, 0xdfe8f1);

  drawRect(root, 340, 20, 720, 76, 0x202936, 0x0c1016);
  drawText(root, '当前总任务', 372, 36, 18, 0xffffff);
  drawText(root, task, 372, 64, 19, 0xfff2d1);
  drawText(root, '团队状态', 875, 36, 18, 0xffffff);
  drawText(root, agentCount > 0 ? '协作中' : '等待配置', 875, 64, 22, 0x9fce5a);

  drawRect(root, 1120, 28, 70, 62, 0x27313f, 0x0c1016);
  drawText(root, '任务', 1136, 50, 17, 0xffda76);
  drawRect(root, 1210, 28, 70, 62, 0x27313f, 0x0c1016);
  drawText(root, '统计', 1226, 50, 17, 0xffda76);
  drawRect(root, 1300, 28, 70, 62, 0x27313f, 0x0c1016);
  drawText(root, '设置', 1316, 50, 17, 0xffda76);

  drawRect(root, 70, 156, 242, 80, 0xb88755, 0x5c3d25);
  drawText(root, '前台', 154, 196, 20, 0x2e241b);
  drawRect(root, 1080, 138, 80, 152, 0xbf332e, 0x69211e);
  drawRect(root, 1188, 144, 82, 130, 0x38524a, 0x26342f);
  drawText(root, '休息区', 1198, 166, 17, 0xffffff);
  drawRect(root, 852, 142, 126, 138, 0x8a5b32, 0x4e321f);
  drawText(root, '资料柜', 880, 208, 17, 0xffedc6);
  drawRect(root, 468, 136, 242, 124, 0xf4efe5, 0x887b6c);
  drawText(root, '今日任务', 492, 154, 18, 0x1f252d);
  drawText(root, '1. 需求调研', 492, 184, 17, 0x1f252d, 'normal');
  drawText(root, '2. 方案设计', 492, 212, 17, 0x1f252d, 'normal');
  drawText(root, '3. 开发实现', 492, 240, 17, 0x1f252d, 'normal');
}

function deskSlots(count: number) {
  const slots = [
    [210, 360], [470, 360], [730, 360], [990, 360], [270, 560],
    [560, 560], [850, 560], [1140, 560], [340, 695], [690, 695],
    [1040, 695], [1220, 390],
  ];
  return slots.slice(0, Math.max(count, 1));
}

function drawAgentDesk(
  root: Container,
  datum: AgentOfficeDatum,
  index: number,
  selected: boolean,
  onSelectAgent: (agentId: string) => void,
  onHoverAgent: (agentId: string | null) => void,
) {
  const [x, y] = deskSlots(index + 1)[index] || [180 + (index % 4) * 270, 360 + Math.floor(index / 4) * 190];
  const group = new Container();
  group.x = x;
  group.y = y;
  group.eventMode = 'static';
  group.cursor = 'pointer';
  group.hitArea = new Rectangle(-72, -92, 172, 140);
  group.on('pointerdown', () => onSelectAgent(datum.agent.id));
  group.on('pointerover', () => onHoverAgent(datum.agent.id));
  group.on('pointerout', () => onHoverAgent(null));

  const color = statusColor(datum.status);
  drawRect(group, -72, 18, 164, 62, 0xb99568, 0x503927);
  drawRect(group, -52, 38, 52, 36, 0xd7d2c8, 0x5f6268);
  drawRect(group, -36, 72, 22, 10, 0x555a62, 0x30343b);
  drawRect(group, -66, 78, 20, 34, 0x4e443b, 0x2e2925);
  drawRect(group, 62, 78, 20, 34, 0x4e443b, 0x2e2925);
  drawRect(group, 18, 34, 22, 32, 0x36495e, 0x1f2936);

  const body = drawRect(group, -28, -12, 50, 48, color, 0x232323);
  const head = drawRect(group, -34, -58, 62, 52, 0xf0bf88, 0x7a4b2b);
  drawRect(group, -38, -64, 70, 18, 0x4b2f21, 0x2a1b14);
  drawRect(group, -44, -42, 12, 22, 0x4b2f21, 0x2a1b14);
  drawRect(group, 28, -42, 12, 22, 0x4b2f21, 0x2a1b14);
  drawRect(group, -18, -35, 8, 8, datum.status === 'running' ? 0x111111 : 0x25303a, 0x111111);
  drawRect(group, 8, -35, 8, 8, datum.status === 'running' ? 0x111111 : 0x25303a, 0x111111);
  if (datum.status === 'running') {
    drawRect(group, -13, -18, 24, 7, 0x8d2b20, 0x4c1711);
  } else if (datum.status === 'idle') {
    drawRect(group, -10, -20, 18, 5, 0x7a4b2b, 0x7a4b2b);
  } else {
    drawRect(group, -8, -18, 20, 6, 0x7a4b2b, 0x7a4b2b);
  }
  const arm = drawRect(group, 22, 2, 18, 34, 0xf0bf88, 0x7a4b2b);
  drawRect(group, -52, -96, 160, 60, 0xffffff, 0x6e6a62);
  drawText(group, datum.agent.name || datum.agent.id, -40, -80, 16, 0x1f252d);
  drawText(group, statusLabel(datum.status), -40, -58, 14, color);
  drawText(group, compactText(datum.work, 18), -40, -40, 11, 0x3f4852, 'normal');
  if (selected) {
    const marker = new Graphics();
    marker.rect(-80, -98, 180, 220).stroke({ color: 0x2f7d51, width: 5, alpha: 0.9 });
    group.addChild(marker);
  }

  root.addChild(group);
  return { group, head, body, arm, status: datum.status };
}

export function PixelOfficeScene({
  conversation,
  items,
  runningRunByAgent,
  selectedAgentId,
  contextUsage,
  onSelectAgent,
}: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const appRef = useRef<Application | null>(null);
  const tickerRef = useRef<((ticker: Ticker) => void) | null>(null);
  const [hoveredAgentId, setHoveredAgentId] = useState<string | null>(null);
  const [ready, setReady] = useState(false);
  const agents = conversation?.participants || [];
  const data = useMemo(
    () => buildAgentData(agents, items, runningRunByAgent, selectedAgentId, contextUsage),
    [agents, contextUsage, items, runningRunByAgent, selectedAgentId],
  );
  const selectedDatum = data.find((item) => item.agent.id === selectedAgentId) || data[0] || null;
  const hoveredDatum = data.find((item) => item.agent.id === hoveredAgentId) || null;
  const task = currentTask(conversation, items);

  useEffect(() => {
    const host = hostRef.current;
    if (!host) {
      return;
    }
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
      if (initialized) {
        app.destroy(true);
      }
      appRef.current = null;
    };
  }, []);

  useEffect(() => {
    const app = appRef.current;
    if (!ready || !app?.renderer) {
      return;
    }
    if (tickerRef.current) {
      app.ticker.remove(tickerRef.current);
      tickerRef.current = null;
    }
    app.stage.removeChildren();
    const root = new Container();
    app.stage.addChild(root);
    drawOffice(root, task, conversation?.team?.name || '', data.length);
    const actors = data.map((datum, index) =>
      drawAgentDesk(root, datum, index, datum.agent.id === selectedAgentId, onSelectAgent, setHoveredAgentId),
    );
    const emptyText = data.length === 0 ? drawText(root, '当前会话还没有团队成员', 520, 390, 26, 0x36404c) : null;

    const tick = (ticker: Ticker) => {
      const scale = Math.min(app.renderer.width / SCENE_WIDTH, app.renderer.height / SCENE_HEIGHT);
      root.scale.set(scale);
      root.x = Math.floor((app.renderer.width - SCENE_WIDTH * scale) / 2);
      root.y = Math.floor((app.renderer.height - SCENE_HEIGHT * scale) / 2);
      const elapsed = performance.now() / 240;
      actors.forEach((actor, index) => {
        const wave = Math.sin(elapsed + index * 0.7);
        actor.head.y = actor.status === 'idle' ? Math.round(wave * 1.5) : Math.round(wave * 3);
        actor.arm.rotation = actor.status === 'running' ? wave * 0.18 : wave * 0.05;
        actor.body.alpha = actor.status === 'running' ? 0.92 + Math.sin(performance.now() / 130) * 0.08 : 1;
      });
      if (emptyText) {
        emptyText.alpha = 0.72 + Math.sin(performance.now() / 500) * 0.12;
      }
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
  }, [conversation?.team?.name, data, onSelectAgent, ready, selectedAgentId, task]);

  return (
    <section className="pixel-office-view" aria-label="像素办公室团队场景">
      <div className="pixel-office-stage" ref={hostRef} />
      <aside className="pixel-office-panel">
        <div className="pixel-office-panel-title">当前总任务</div>
        <p>{task}</p>
        <div className="pixel-office-panel-title">员工任务</div>
        <div className="pixel-agent-task-list">
          {data.length > 0 ? data.map((datum) => (
            <button
              className={datum.agent.id === selectedAgentId ? 'active' : ''}
              key={datum.agent.id}
              type="button"
              onClick={() => onSelectAgent(datum.agent.id)}
            >
              <strong>{datum.agent.name || datum.agent.id}</strong>
              <span>{datum.work}</span>
            </button>
          )) : (
            <p>暂无员工任务。</p>
          )}
        </div>
        <div className="pixel-office-panel-title">选中员工</div>
        {selectedDatum ? (
          <div className="pixel-agent-detail">
            <strong>{selectedDatum.agent.name || selectedDatum.agent.id}</strong>
            <span>{statusLabel(selectedDatum.status)}</span>
            <p>{selectedDatum.work}</p>
            <dl>
              <div>
                <dt>Agent ID</dt>
                <dd>{selectedDatum.agent.id}</dd>
              </div>
              <div>
                <dt>活动数量</dt>
                <dd>{selectedDatum.activityCount}</dd>
              </div>
              <div>
                <dt>Token</dt>
                <dd>{selectedDatum.tokenText}</dd>
              </div>
            </dl>
          </div>
        ) : (
          <p>当前会话还没有可显示的团队成员。</p>
        )}
      </aside>
      {hoveredDatum && (
        <div className="pixel-office-hover">
          <strong>{hoveredDatum.agent.name || hoveredDatum.agent.id}</strong>
          <span>{statusLabel(hoveredDatum.status)}</span>
          <p>{hoveredDatum.work}</p>
          <em>{hoveredDatum.tokenText}</em>
        </div>
      )}
    </section>
  );
}
