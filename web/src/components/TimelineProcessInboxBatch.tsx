import { useMemo, useState } from 'react';

import type { ImageAttachment } from '../types/events';
import type { TimelineProcessMessageItem } from './chatTimelineGrouping';
import { MarkdownContent } from './MarkdownContent';
import { SocialMessageAttachments, type SocialImagePreview } from './SocialAttachments';

type Props = {
  id: string;
  items: TimelineProcessMessageItem[];
  size: number;
  onBeforeLayoutChange?: () => void;
  onPreviewAttachment?: (attachment: ImageAttachment) => void;
  onPreviewSocialAttachment?: (preview: NonNullable<SocialImagePreview>) => void;
};

function messageTime(createdAt: string | undefined) {
  if (!createdAt) return '';
  const date = new Date(createdAt);
  if (!Number.isFinite(date.getTime())) return '';
  return new Intl.DateTimeFormat('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false }).format(date);
}

// TimelineProcessInboxBatch 在处理详情中保留一次 Drain 的真实消息顺序。
export function TimelineProcessInboxBatch({
  id,
  items,
  size,
  onBeforeLayoutChange,
  onPreviewAttachment,
  onPreviewSocialAttachment,
}: Props) {
  const [expanded, setExpanded] = useState(size <= 3);
  const orderedItems = useMemo(() => [...items].sort((left, right) => (
    (left.inboxBatch?.index ?? 0) - (right.inboxBatch?.index ?? 0)
  )), [items]);
  const visibleItems = expanded || size <= 3 ? orderedItems : orderedItems.slice(-3);
  const hiddenCount = Math.max(0, size - visibleItems.length);

  return (
    <section aria-labelledby={`${id}-title`} className="timeline-process-inbox">
      <header>
        <strong id={`${id}-title`}>处理中收到 {size} 条消息</strong>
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
      {!expanded && hiddenCount > 0 && <p className="timeline-process-inbox-hidden">较早 {hiddenCount} 条已收起</p>}
      <div className="timeline-process-inbox-items">
        {visibleItems.map((item) => (
          <details key={item.id}>
            <summary>
              <span>
                <strong>{item.senderName || item.title}</strong>
                {item.channel && <small>{item.channel}</small>}
              </span>
              <span className="timeline-process-inbox-summary">{item.summary}</span>
              {messageTime(item.createdAt) && <time>{messageTime(item.createdAt)}</time>}
            </summary>
            <div className="timeline-process-inbox-content">
              {item.content && <MarkdownContent>{item.content}</MarkdownContent>}
              {item.attachments && item.attachments.length > 0 && (
                <div className="message-attachments">
                  {item.attachments.map((attachment, index) => (
                    <button
                      aria-label={`预览${attachment.name || `图片 ${index + 1}`}`}
                      className="message-image-button"
                      key={attachment.id || `${item.id}-${index}`}
                      onClick={() => onPreviewAttachment?.(attachment)}
                      type="button"
                    >
                      <img alt={attachment.name || `图片 ${index + 1}`} className="message-image" src={attachment.dataUrl} />
                    </button>
                  ))}
                </div>
              )}
              {item.socialAttachments && onPreviewSocialAttachment && (
                <SocialMessageAttachments attachments={item.socialAttachments} onPreview={onPreviewSocialAttachment} />
              )}
            </div>
          </details>
        ))}
      </div>
    </section>
  );
}
