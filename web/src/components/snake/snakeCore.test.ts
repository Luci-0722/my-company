// @ts-nocheck
// 贪吃蛇核心逻辑单元测试（node 断言风格，与项目现有测试一致）
import { createGame, resetGame, setDirection, snakeHead, spawnFood, step, togglePause } from './snakeCore.ts';

let failures = 0;

function check(condition: boolean, message: string) {
  if (!condition) {
    failures += 1;
    throw new Error(`FAIL: ${message}`);
  }
}

function fixedConfig(overrides = {}) {
  return {
    cols: 10,
    rows: 10,
    initialLength: 3,
    random: () => 0,
    ...overrides,
  };
}

function stateWithSnake(snake, direction = 'right') {
  const state = createGame(fixedConfig({ cols: 5, rows: 5, initialLength: snake.length }));
  state.snake = snake;
  state.direction = direction;
  state.nextDirection = direction;
  return state;
}

// 1. createGame：初始蛇、食物、得分
{
  const state = createGame(fixedConfig());
  check(state.snake.length === 3, '初始蛇长应为 3');
  check(state.score === 0, '初始得分应为 0');
  check(state.status === 'ready', '初始状态应为 ready');
  check(state.food !== undefined, '初始食物应存在');
  check(state.snake[0].x === 5 && state.snake[0].y === 5, '蛇头应居中');
  check(!(state.food.x === state.snake[0].x && state.food.y === state.snake[0].y), '食物不应在蛇头上');
}

// 2. setDirection：允许非反向，拒绝反向
{
  const state = createGame(fixedConfig());
  const next = setDirection(state, 'up');
  check(next.nextDirection === 'up', '应允许设置向上');
  const back = setDirection(state, 'left');
  check(back.nextDirection === 'right', '向右时不能直接向左');
}

// 3. step：蛇向右移动一格
{
  const state = createGame(fixedConfig());
  const before = snakeHead(state);
  const next = step(state);
  check(snakeHead(next).x === before.x + 1 && snakeHead(next).y === before.y, '蛇应向右移动一格');
  check(next.snake.length === 3, '未吃食物时蛇长不变');
}

// 4. 撞墙游戏结束
{
  const state = stateWithSnake([{ x: 9, y: 5 }, { x: 8, y: 5 }, { x: 7, y: 5 }]);
  state.food = { x: 1, y: 1 };
  const next = step(state);
  check(next.status === 'over', '撞墙应结束游戏');
}

// 5. 撞自己游戏结束
{
  const wrapState = stateWithSnake([
    { x: 2, y: 1 },
    { x: 3, y: 1 },
    { x: 3, y: 2 },
    { x: 2, y: 2 },
    { x: 1, y: 2 },
  ], 'down');
  wrapState.food = { x: 4, y: 4 };
  // 头 (2,1) 向下到 (2,2)，蛇身有 (2,2)
  const next = step(wrapState);
  check(next.status === 'over', '撞到蛇身应结束游戏');
}

// 6. 吃到食物：蛇身增长、得分增加
{
  const state = stateWithSnake([{ x: 1, y: 1 }, { x: 0, y: 1 }], 'right');
  state.food = { x: 2, y: 1 };
  const next = step(state);
  check(next.score === 1, '吃到食物得分 +1');
  check(next.snake.length === 3, '吃到食物蛇身 +1');
  check(snakeHead(next).x === 2 && snakeHead(next).y === 1, '蛇头应到达食物位置');
}

// 7. spawnFood：食物不在蛇身上；棋盘满时返回 null
{
  const state = createGame(fixedConfig());
  const food = spawnFood(state);
  check(food !== null, '应有空闲格子生成食物');
  const onSnake = state.snake.some((segment) => segment.x === food.x && segment.y === food.y);
  check(!onSnake, '食物不应生成在蛇身上');

  const fullState = createGame(fixedConfig({ cols: 3, rows: 3, initialLength: 3 }));
  fullState.snake = [
    { x: 0, y: 0 }, { x: 1, y: 0 }, { x: 2, y: 0 },
    { x: 2, y: 1 }, { x: 1, y: 1 }, { x: 0, y: 1 },
    { x: 0, y: 2 }, { x: 1, y: 2 }, { x: 2, y: 2 },
  ];
  const food2 = spawnFood(fullState);
  check(food2 === null, '棋盘满时食物应为 null');
}

// 8. togglePause：暂停/恢复
{
  const state = createGame(fixedConfig());
  const running = step(state);
  check(running.status === 'running', '首次 step 后应运行');
  const paused = togglePause(running);
  check(paused.status === 'paused', '应能暂停');
  const resumed = togglePause(paused);
  check(resumed.status === 'running', '应能恢复');
}

// 9. resetGame：返回全新状态
{
  const state = createGame(fixedConfig());
  const moved = step(state);
  check(moved.score === 0, '移动后得分仍为 0');
  const reset = resetGame(fixedConfig());
  check(reset.snake.length === 3, '重置后蛇长恢复');
  check(reset.score === 0, '重置后得分为 0');
}

if (failures > 0) {
  console.error(`贪吃蛇核心逻辑测试失败：${failures} 项`);
  process.exit(1);
}
console.log('贪吃蛇核心逻辑测试全部通过 ✅');
