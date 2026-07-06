import { applyToolImagePreview } from './timelineToolPreview';
import type { AgentEvent, TimelineItem } from './types/events';

const initialItems: TimelineItem[] = [
  {
    id: 'tool-1',
    kind: 'tool',
    runId: 'run-1',
    toolCallId: 'tool-1',
    name: 'capture_screen',
    status: 'completed',
    arguments: {},
    resultSummary: '已截取当前屏幕，尺寸 1440x900，图片已交给模型分析。',
    agentId: 'agent-1',
  },
];

const imageEvent: Extract<AgentEvent, { type: 'tool.image' }> = {
  type: 'tool.image',
  runId: 'run-1',
  conversationId: 'conv-1',
  toolCallId: 'tool-1',
  name: 'capture_screen',
  imageUrl: 'data:image/png;base64,preview',
  agentId: 'agent-1',
};

const withPreview = applyToolImagePreview(initialItems, imageEvent);
const previewItem = withPreview[0];

if (previewItem?.kind !== 'tool' || previewItem.previewImageUrl !== imageEvent.imageUrl) {
  throw new Error('tool.image 应按 toolCallId 挂到对应工具卡片');
}

if (initialItems[0]?.kind === 'tool' && initialItems[0].previewImageUrl) {
  throw new Error('applyToolImagePreview 不应修改原 timeline item');
}

const unrelated = applyToolImagePreview(initialItems, {
  ...imageEvent,
  toolCallId: 'missing-tool',
});

if (unrelated !== initialItems) {
  throw new Error('找不到对应工具卡片时应保持原数组引用不变');
}
