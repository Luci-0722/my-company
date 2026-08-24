import { useEffect, useState } from 'react';
import {
  buildRunningTimelineProcessVisibleEntries,
  buildTimelineProcessVisibleEntries,
  type TimelineProcessGroup,
} from './chatTimelineGrouping';
import type { ImageAttachment } from '../types/events';
import { MarkdownContent } from './MarkdownContent';
import type { SocialImagePreview } from './SocialAttachments';
import { TimelineActionBatch } from './TimelineActionLine';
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

// useLiveElapsed 在 run 进行中基于开始时间实时刷新已处理时长。
function useLiveElapsed(process: TimelineProcessGroup) {
  const startedAtMs = process.startedAtMs;
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (process.status !== 'running' || startedAtMs === undefined) {
      return;
    }
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [process.status, startedAtMs]);
  if (process.status === 'running' && startedAtMs !== undefined) {
    return Math.max(0, now - startedAtMs);
  }
  return undefined;
}

function processTitle(process: TimelineProcessGroup, liveDurationMs?: number) {
  const inboxCount = process.entries.reduce((count, entry) => entry.kind === 'inbox-batch' ? count + entry.items.length : count, 0);
  const inboxSummary = inboxCount > 0 ? ` · ${inboxCount} 条新消息` : '';
  if (process.status === 'running') {
    const duration = formatDuration(liveDurationMs);
    return duration ? `正在处理 ${duration}${inboxSummary}` : `正在处理${inboxSummary}`;
  }
  if (process.status === 'failed') {
    return '处理失败';
  }
  if (process.status === 'cancelled') {
    return '处理已中断';
  }
  const duration = formatDuration(process.durationMs);
  return duration ? `已处理 ${duration}${inboxSummary}` : `已处理${inboxSummary}`;
}

function ProcessVisibleEntries({
  entries,
  latestOnlyActionTitle,
  onBeforeLayoutChange,
  onPreviewAttachment,
  onPreviewSocialAttachment,
}: {
  entries: ReturnType<typeof buildTimelineProcessVisibleEntries>;
  latestOnlyActionTitle?: boolean;
  onBeforeLayoutChange?: () => void;
  onPreviewAttachment?: (attachment: ImageAttachment) => void;
  onPreviewSocialAttachment?: (preview: NonNullable<SocialImagePreview>) => void;
}) {
  return entries.map((entry) => {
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
      <TimelineActionBatch
        batch={entry.batch}
        key={entry.batch.id}
        latestOnlyTitle={latestOnlyActionTitle}
        onBeforeLayoutChange={onBeforeLayoutChange}
      />
    );
  });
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
  const liveElapsedMs = useLiveElapsed(process);
  const thinkingEntries = process.entries.filter((entry) => entry.kind === 'thinking');
  const visibleEntries = process.status === 'running'
    ? buildRunningTimelineProcessVisibleEntries(process.entries)
    : buildTimelineProcessVisibleEntries(process.entries);
  const title = processTitle(process, liveElapsedMs);
  if (process.status !== 'running') {
    return (
      <details className={`timeline-process ${process.status} timeline-process-archive`} onToggle={onBeforeLayoutChange}>
        <summary>
          <span>{title}</span>
          <span aria-hidden="true" className="timeline-process-arrow">›</span>
        </summary>
        <div className="timeline-process-details">
          {thinkingEntries.map((entry) => (
            <div className="timeline-process-thinking" key={entry.id}>正在思考</div>
          ))}
          <ProcessVisibleEntries
            entries={visibleEntries}
            onBeforeLayoutChange={onBeforeLayoutChange}
            onPreviewAttachment={onPreviewAttachment}
            onPreviewSocialAttachment={onPreviewSocialAttachment}
          />
        </div>
      </details>
    );
  }
  return (
    <div className="timeline-process-stream running">
      {thinkingEntries.length > 0 ? (
        <details className={`timeline-process ${process.status}`} onToggle={onBeforeLayoutChange}>
          <summary>
            <span>{title}</span>
            <span aria-hidden="true" className="timeline-process-arrow">›</span>
          </summary>
          <div className="timeline-process-details">
            {thinkingEntries.map((entry) => (
              <div className="timeline-process-thinking" key={entry.id}>正在思考</div>
            ))}
          </div>
        </details>
      ) : (
        <div className={`timeline-process ${process.status}`}>
          <div className="timeline-process-summary"><span>{title}</span></div>
        </div>
      )}
      <ProcessVisibleEntries
        entries={visibleEntries}
        latestOnlyActionTitle
        onBeforeLayoutChange={onBeforeLayoutChange}
        onPreviewAttachment={onPreviewAttachment}
        onPreviewSocialAttachment={onPreviewSocialAttachment}
      />
    </div>
  );
}
