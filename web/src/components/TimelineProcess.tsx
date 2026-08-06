import type { TimelineProcessGroup } from './chatTimelineGrouping';
import type { ImageAttachment } from '../types/events';
import { MarkdownContent } from './MarkdownContent';
import type { SocialImagePreview } from './SocialAttachments';
import { TimelineActionLine } from './TimelineActionLine';
import { TimelineProcessInboxBatch } from './TimelineProcessInboxBatch';

function formatDuration(durationMs: number | undefined) {
  if (durationMs === undefined) {
    return '';
  }
  const totalSeconds = Math.max(1, Math.round(durationMs / 1000));
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  if (hours > 0) {
    return `${hours}h ${minutes}m`;
  }
  if (minutes > 0) {
    return `${minutes}m ${seconds}s`;
  }
  return `${seconds}s`;
}

function processTitle(process: TimelineProcessGroup) {
  const duration = formatDuration(process.durationMs);
  const inboxCount = process.entries.reduce((count, entry) => entry.kind === 'inbox-batch' ? count + entry.items.length : count, 0);
  const inboxSummary = inboxCount > 0 ? ` · ${inboxCount} 条新消息` : '';
  if (process.status === 'running') {
    return `正在处理${inboxSummary}`;
  }
  if (process.status === 'failed') {
    return '处理失败';
  }
  if (process.status === 'cancelled') {
    return '处理已中断';
  }
  return duration ? `已处理 ${duration}${inboxSummary}` : `已处理${inboxSummary}`;
}

export function TimelineProcess({
  process,
  onBeforeLayoutChange,
  onPreviewAttachment,
  onPreviewSocialAttachment,
}: {
  process: TimelineProcessGroup;
  onBeforeLayoutChange?: () => void;
  onPreviewAttachment?: (attachment: ImageAttachment) => void;
  onPreviewSocialAttachment?: (preview: NonNullable<SocialImagePreview>) => void;
}) {
  const expanded = process.status === 'running' || process.status === 'failed' || process.status === 'cancelled';
  return (
    <details
      className={`timeline-process ${process.status}`}
      onToggle={onBeforeLayoutChange}
      open={expanded || undefined}
    >
      <summary>
        <span>{processTitle(process)}</span>
        <span aria-hidden="true" className="timeline-process-arrow">›</span>
      </summary>
      <div className="timeline-process-details">
        {process.entries.map((entry) => {
          if (entry.kind === 'thinking') {
            return <div className="timeline-process-thinking" key={entry.id}>正在思考</div>;
          }
          if (entry.kind === 'commentary') {
            return (
              <div className="timeline-process-commentary" key={entry.item.id}>
                <MarkdownContent>{entry.item.content}</MarkdownContent>
              </div>
            );
          }
          if (entry.kind === 'inbox-batch') {
            return (
              <TimelineProcessInboxBatch
                id={entry.id}
                items={entry.items}
                key={entry.id}
                onBeforeLayoutChange={onBeforeLayoutChange}
                onPreviewAttachment={onPreviewAttachment}
                onPreviewSocialAttachment={onPreviewSocialAttachment}
                size={entry.size}
              />
            );
          }
          return (
            <TimelineActionLine
              action={entry.action}
              key={entry.action.id}
              onBeforeLayoutChange={onBeforeLayoutChange}
            />
          );
        })}
      </div>
    </details>
  );
}
