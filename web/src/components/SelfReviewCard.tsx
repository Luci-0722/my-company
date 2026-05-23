import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import type { TimelineItem } from '../types/events';

type Props = {
  item: Extract<TimelineItem, { kind: 'self-review' }>;
};

function statusLabel(status: Extract<TimelineItem, { kind: 'self-review' }>['status']) {
  if (status === 'running') {
    return '生成中';
  }
  if (status === 'failed') {
    return '失败';
  }
  return '已保存';
}

export function SelfReviewCard({ item }: Props) {
  return (
    <section className={`self-review-card ${item.status}`}>
      <div className="self-review-header">
        <div>
          <div className="self-review-title">自审</div>
          {item.path && <div className="self-review-path">{item.path}</div>}
        </div>
        <span className={`self-review-status ${item.status}`}>{statusLabel(item.status)}</span>
      </div>
      <div className="self-review-body">
        <ReactMarkdown remarkPlugins={[remarkGfm]}>
          {item.content || '正在生成自审结果...'}
        </ReactMarkdown>
      </div>
    </section>
  );
}
