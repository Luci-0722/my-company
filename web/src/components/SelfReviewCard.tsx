import type { TimelineItem } from '../types/events';
import { MarkdownContent } from './MarkdownContent';

type Props = {
  item: Extract<TimelineItem, { kind: 'self-review' }>;
};

function statusLabel(status: Extract<TimelineItem, { kind: 'self-review' }>['status']) {
  if (status === 'running') {
    return 'Running';
  }
  if (status === 'failed') {
    return 'Failed';
  }
  if (status === 'interrupted') {
    return 'Interrupted';
  }
  return 'Saved';
}

export function SelfReviewCard({ item }: Props) {
  return (
    <section className={`self-review-card ${item.status}`}>
      <div className="self-review-header">
        <div>
          <div className="self-review-title">Self Review</div>
          {item.path && <div className="self-review-path">{item.path}</div>}
        </div>
        <span className={`self-review-status ${item.status}`}>{statusLabel(item.status)}</span>
      </div>
      <div className="self-review-body">
        <MarkdownContent>{item.content || 'Generating self review...'}</MarkdownContent>
      </div>
    </section>
  );
}
