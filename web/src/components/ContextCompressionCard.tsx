import type { TimelineItem } from '../types/events';
import { MarkdownContent } from './MarkdownContent';

type ContextCompressionItem = Extract<TimelineItem, { kind: 'context-compression' }>;

function formatTokenCount(value: number | undefined) {
  const count = Math.max(0, Number(value) || 0);
  if (count >= 1_000_000) return `${(count / 1_000_000).toFixed(1)}m`;
  if (count >= 1_000) return `${(count / 1_000).toFixed(count >= 10_000 ? 0 : 1)}k`;
  return String(count);
}

function statusLabel(status: ContextCompressionItem['status']) {
  if (status === 'running') return '压缩中';
  if (status === 'failed') return '压缩失败';
  if (status === 'interrupted') return '已中断';
  return '已完成';
}

export function ContextCompressionCard({ item }: { item: ContextCompressionItem }) {
  const retained = item.keepRecentModelCalls || 10;
  return (
    <section aria-live="polite" className="self-review-card context-compression-card" data-status={item.status} role="status">
      <header className="self-review-header context-compression-header">
        <div>
          <div className="self-review-title">上下文压缩</div>
          <div className="context-compression-subtitle">原始聊天记录保持不变</div>
        </div>
        <span className={`self-review-status ${item.status}`}>
          {item.status === 'running' && <span aria-hidden="true" className="context-compression-spinner" />}
          {statusLabel(item.status)}
        </span>
      </header>
      {item.status === 'running' && <p className="context-compression-notice">正在调用模型整理旧上下文，请稍候…</p>}
      {item.status === 'completed' && item.changed === false && (
        <p className="context-compression-notice">当前没有需要压缩的旧上下文</p>
      )}
      {item.status === 'completed' && item.changed !== false && (
        <>
          <dl className="context-compression-metrics">
            <div><dt>覆盖消息</dt><dd>{item.summarizedMessageCount || 0} 条</dd></div>
            <div><dt>保留最近</dt><dd>{retained} 轮</dd></div>
            <div><dt>上下文</dt><dd>{formatTokenCount(item.preTokens)} → {formatTokenCount(item.postTokens)}</dd></div>
          </dl>
          {item.summary && (
            <details className="context-compression-summary">
              <summary>查看压缩摘要</summary>
              <div className="context-compression-summary-body"><MarkdownContent>{item.summary}</MarkdownContent></div>
            </details>
          )}
        </>
      )}
      {item.status === 'failed' && <p className="context-compression-notice error">摘要没有保存，请稍后重试。</p>}
      {item.status === 'interrupted' && <p className="context-compression-notice">压缩已取消，原上下文没有变化。</p>}
    </section>
  );
}
