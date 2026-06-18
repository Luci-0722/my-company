import { appendRunRetryingStatus } from './App';
import type { AgentEvent, TimelineItem } from './types/events';

const retryEvent: Extract<AgentEvent, { type: 'run.retrying' }> = {
  type: 'run.retrying',
  runId: 'run-429',
  conversationId: 'conv-1',
  message: 'openai request failed: status=429 body={"error":{"code":"1305","message":"该模型当前访问量过大，请您稍后再试"}}',
  attempt: 1,
  maxRetries: 3,
  delay: 1000,
};

const initialItems: TimelineItem[] = [
  { id: 'run-429-assistant', kind: 'message', role: 'assistant', content: '临时输出', runId: 'run-429' },
];

const once = appendRunRetryingStatus(initialItems, retryEvent, 'agent-a');
const twice = appendRunRetryingStatus(once, retryEvent, 'agent-a');
const retryItems = twice.filter((item) => item.kind === 'status' && item.id === 'run-429-retry-1');

if (retryItems.length !== 1) {
  throw new Error('重复收到同一次 run.retrying 时不应追加多张重试状态卡片');
}

if (twice.some((item) => item.kind === 'message' && item.runId === 'run-429')) {
  throw new Error('重试状态应清理同一 run 的临时 assistant 输出');
}

const retryText = retryItems[0]?.kind === 'status' ? retryItems[0].text : '';

for (const internalDetail of ['openai request failed', 'status=429', 'body=', '{"error"']) {
  if (retryText.includes(internalDetail)) {
    throw new Error(`重试状态不应暴露后端内部错误细节：${internalDetail}`);
  }
}

if (!retryText.includes('正在重试') || !retryText.includes('模型当前访问量过大')) {
  throw new Error(`重试状态应展示面向用户的中文文案，实际为：${retryText}`);
}
