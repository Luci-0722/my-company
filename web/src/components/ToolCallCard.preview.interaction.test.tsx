import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

import { ToolCallDetails } from './ToolCallCard';
import type { TimelineItem } from '../types/events';

const item: Extract<TimelineItem, { kind: 'tool' }> = {
  id: 'tool-1',
  kind: 'tool',
  runId: 'run-1',
  toolCallId: 'tool-1',
  name: 'capture_camera',
  status: 'completed',
  arguments: {},
  resultSummary: '已通过摄像头抓拍当前画面，尺寸 1080x1920，图片已交给模型分析。',
  previewImageUrl: 'data:image/png;base64,preview',
};

const markup = renderToStaticMarkup(<ToolCallDetails item={item} />);

if (!markup.includes('预览')) {
  throw new Error('展开后的工具详情应显示预览标题');
}

if (!markup.includes('data:image/png;base64,preview')) {
  throw new Error('展开后的工具详情应渲染本机感知图片');
}

if (!markup.includes('工具结果预览')) {
  throw new Error('工具图片需要可访问的 alt 文案');
}
