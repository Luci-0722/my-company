// 贪吃蛇核心逻辑（纯状态机，不依赖 UI）。
// 渲染层只需读取 GameState 并调用 step/setDirection 驱动游戏。

export type Direction = 'up' | 'down' | 'left' | 'right';

export type Point = {
  x: number;
  y: number;
};

export type GameStatus = 'ready' | 'running' | 'paused' | 'over';

export type GameConfig = {
  /** 棋盘宽度（格子数） */
  cols: number;
  /** 棋盘高度（格子数） */
  rows: number;
  /** 初始蛇长 */
  initialLength?: number;
  /** 随机数生成器（可注入以便测试） */
  random?: () => number;
};

export type GameState = {
  config: GameConfig;
  /** 蛇身，索引 0 为蛇头 */
  snake: Point[];
  /** 当前移动方向 */
  direction: Direction;
  /** 下一个移动方向（避免一帧内反向） */
  nextDirection: Direction;
  /** 食物位置 */
  food: Point;
  /** 得分（吃到食物数量） */
  score: number;
  /** 游戏状态 */
  status: GameStatus;
};

const OPPOSITE: Record<Direction, Direction> = {
  up: 'down',
  down: 'up',
  left: 'right',
  right: 'left',
};

const DELTA: Record<Direction, Point> = {
  up: { x: 0, y: -1 },
  down: { x: 0, y: 1 },
  left: { x: -1, y: 0 },
  right: { x: 1, y: 0 },
};

function defaultRandom(): number {
  return Math.random();
}

/** 创建初始游戏状态。 */
export function createGame(config: GameConfig): GameState {
  const cols = Math.max(3, Math.floor(config.cols));
  const rows = Math.max(3, Math.floor(config.rows));
  const initialLength = Math.max(1, Math.min(cols * rows, config.initialLength ?? 3));
  const startX = Math.floor(cols / 2);
  const startY = Math.floor(rows / 2);
  // 初始蛇头朝右，蛇身向左排列；不超出棋盘左边界
  const snake: Point[] = [];
  for (let i = 0; i < initialLength; i += 1) {
    if (startX - i < 0) {
      break;
    }
    snake.push({ x: startX - i, y: startY });
  }
  const state: GameState = {
    config: { cols, rows, initialLength, random: config.random ?? defaultRandom },
    snake,
    direction: 'right',
    nextDirection: 'right',
    food: { x: 0, y: 0 },
    score: 0,
    status: 'ready',
  };
  // 初始棋盘蛇长必然小于格数，食物一定存在；fallback 仅用于类型收窄
  state.food = spawnFood(state) ?? { x: -1, y: -1 };
  return state;
}

function pointKey(point: Point): string {
  return `${point.x},${point.y}`;
}

function pointInSnake(snake: Point[], point: Point): boolean {
  const key = pointKey(point);
  return snake.some((segment) => pointKey(segment) === key);
}

/** 在空闲格子上生成食物；棋盘满时返回 null。 */
export function spawnFood(state: GameState): Point | null {
  const { cols, rows, random } = state.config;
  const occupied = new Set(state.snake.map(pointKey));
  const free: Point[] = [];
  for (let y = 0; y < rows; y += 1) {
    for (let x = 0; x < cols; x += 1) {
      const point = { x, y };
      if (!occupied.has(pointKey(point))) {
        free.push(point);
      }
    }
  }
  if (free.length === 0) {
    return null;
  }
  const rand = state.config.random ?? defaultRandom;
  const index = Math.min(free.length - 1, Math.floor(rand() * free.length));
  return free[index];
}

/** 尝试设置移动方向；不允许直接反向。 */
export function setDirection(state: GameState, direction: Direction): GameState {
  if (direction === OPPOSITE[state.direction]) {
    return state;
  }
  return { ...state, nextDirection: direction };
}

/** 移动一步，返回新的游戏状态。 */
export function step(state: GameState): GameState {
  if (state.status === 'over') {
    return state;
  }
  const running = state.status === 'running' ? state : { ...state, status: 'running' as GameStatus };
  const direction = running.nextDirection;
  const delta = DELTA[direction];
  const head = running.snake[0];
  const nextHead: Point = { x: head.x + delta.x, y: head.y + delta.y };
  const { cols, rows } = running.config;

  // 撞墙检测
  if (nextHead.x < 0 || nextHead.y < 0 || nextHead.x >= cols || nextHead.y >= rows) {
    return { ...running, status: 'over' };
  }

  const willEat = nextHead.x === running.food.x && nextHead.y === running.food.y;
  // 撞自己检测：吃食物时蛇尾会移动，尾部格子可进入；不吃时尾部格子也会移开，因此检查时排除尾巴
  const bodyToCheck = willEat ? running.snake : running.snake.slice(0, -1);
  if (pointInSnake(bodyToCheck, nextHead)) {
    return { ...running, status: 'over' };
  }

  const nextSnake = [nextHead, ...running.snake];
  if (!willEat) {
    nextSnake.pop();
  }

  const next: GameState = {
    ...running,
    snake: nextSnake,
    direction,
    score: willEat ? running.score + 1 : running.score,
  };

  if (willEat) {
    const food = spawnFood(next);
    if (food === null) {
      // 棋盘填满，玩家胜利
      return { ...next, status: 'over' };
    }
    next.food = food;
  }
  return next;
}

/** 暂停 / 恢复。 */
export function togglePause(state: GameState): GameState {
  if (state.status === 'running') {
    return { ...state, status: 'paused' };
  }
  if (state.status === 'paused') {
    return { ...state, status: 'running' };
  }
  return state;
}

/** 重新开始。 */
export function resetGame(config: GameConfig): GameState {
  return createGame(config);
}

/** 便捷函数：蛇头位置。 */
export function snakeHead(state: GameState): Point {
  return state.snake[0];
}
