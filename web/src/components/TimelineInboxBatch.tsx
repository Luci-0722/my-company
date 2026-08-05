import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';

import type { TimelineInputItem } from './chatTimelineGrouping';

type Props = {
  id: string;
  items: TimelineInputItem[];
  size: number;
  renderItem: (item: TimelineInputItem) => ReactNode;
  onBeforeLayoutChange?: () => void;
};

function batchSourceSummary(items: TimelineInputItem[]) {
  const sources = items.map((item) => item.sourceLabel || '外部消息');
  return [...new Set(sources.filter(Boolean))].slice(0, 3).join(' · ');
}

// TimelineInboxBatch 把一次 drain 的输入收敛成一个可展开批次，不改变消息真实顺序。
export function TimelineInboxBatch({ id, items, size, renderItem, onBeforeLayoutChange }: Props) {
  const [expanded, setExpanded] = useState(size <= 3);
  const previousSize = useRef(size);
  const orderedItems = useMemo(() => [...items].sort((left, right) => (
    (left.inboxBatch?.index ?? 0) - (right.inboxBatch?.index ?? 0)
  )), [items]);

  useEffect(() => {
    if (previousSize.current <= 3 && size > 3) {
      setExpanded(false);
    }
    previousSize.current = size;
  }, [size]);

  const visibleItems = expanded || size <= 3 ? orderedItems : orderedItems.slice(-3);
  const hiddenCount = Math.max(0, size - visibleItems.length);
  const sourceSummary = batchSourceSummary(orderedItems);

  return (
    <section aria-labelledby={`${id}-title`} className={`timeline-inbox-batch${expanded ? ' expanded' : ''}`}>
      <header>
        <div>
          <strong id={`${id}-title`}>本次收到 {size} 条消息</strong>
          {sourceSummary && <span>{sourceSummary}</span>}
        </div>
        {size > 3 && (
          <button
            aria-expanded={expanded}
            onClick={() => {
              onBeforeLayoutChange?.();
              setExpanded((current) => !current);
            }}
            type="button"
          >
            {expanded ? '收起' : `查看全部 ${size} 条`}
          </button>
        )}
      </header>
      {!expanded && hiddenCount > 0 && <p className="timeline-inbox-hidden">已收起较早的 {hiddenCount} 条消息</p>}
      <div className="timeline-inbox-items">{visibleItems.map((item) => <div key={item.id}>{renderItem(item)}</div>)}</div>
    </section>
  );
}
