import React, { useState } from 'react';
import type { TimelineItem } from '../types/events';

type Props = {
  item: Extract<TimelineItem, { kind: 'tool' }>;
};

function toolStatusLabel(status: 'running' | 'completed' | 'failed' | 'cancelled') {
  if (status === 'running') {
    return '运行中';
  }
  if (status === 'cancelled') {
    return '已中断';
  }
  return status === 'failed' ? '失败' : '已完成';
}

export function ToolCallCard({ item }: Props) {
  const [expanded, setExpanded] = useState(false);
  const primaryValue =
    item.name === 'read'
      ? String(item.arguments.path ?? item.arguments.file_path ?? '')
      : item.name === 'write' || item.name === 'edit'
        ? String(item.arguments.path ?? item.arguments.file_path ?? '')
        : item.name === 'bash'
          ? String(item.arguments.command ?? '')
          : '';
  const resultLabel =
    item.status === 'failed'
      ? '执行失败'
      : item.status === 'cancelled'
        ? '已中断'
        : item.resultSummary
          ? '结果已生成'
          : item.status === 'running'
            ? '运行中'
            : '已完成';

  return (
    <div className="tool-card">
      <div className="tool-header">
        <button className="tool-toggle" type="button" onClick={() => setExpanded((current) => !current)}>
          <span className={expanded ? 'tool-caret expanded' : 'tool-caret'}>›</span>
          <span className="tool-title">
            <span className="tool-name">{item.name}</span>
            {primaryValue && <span className="tool-subtitle">{primaryValue}</span>}
          </span>
        </button>
        <div className="tool-meta">
          <span>{resultLabel}</span>
          <span className={`tool-status ${item.status}`}>{toolStatusLabel(item.status)}</span>
        </div>
      </div>
      {expanded && <ToolCallDetails item={item} />}
    </div>
  );
}

export function ToolCallDetails({ item }: Props) {
  return (
    <div className="tool-details">
      <div className="tool-section-title">参数</div>
      <pre className="tool-args">{JSON.stringify(item.arguments, null, 2)}</pre>
      {item.resultSummary && (
        <>
          <div className="tool-section-title">结果</div>
          <pre className="tool-result">{item.resultSummary}</pre>
        </>
      )}
      {item.previewImageUrl && (
        <>
          <div className="tool-section-title">预览</div>
          <img alt={`${item.name} 工具结果预览`} className="tool-preview-image" src={item.previewImageUrl} />
        </>
      )}
    </div>
  );
}
