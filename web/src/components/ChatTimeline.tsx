import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

import type { ImageAttachment, TimelineItem } from '../types/events';
import { FileChangeCard } from './FileChangeCard';
import { SelfReviewCard } from './SelfReviewCard';
import { ToolCallCard } from './ToolCallCard';

type Props = {
  items: TimelineItem[];
  scrollToBottomKey?: string | number | null;
};

const BOTTOM_THRESHOLD = 16;

function roleLabel(role: 'user' | 'assistant' | 'system') {
  if (role === 'user') {
    return '我';
  }
  if (role === 'system') {
    return '系统';
  }
  return 'Agent';
}

function isAtBottom(element: HTMLDivElement) {
  return element.scrollHeight - element.scrollTop - element.clientHeight <= BOTTOM_THRESHOLD;
}

function MarkdownContent({ content }: { content: string }) {
  return (
    <div className="message-markdown">
      <ReactMarkdown remarkPlugins={[remarkGfm]}>
        {content}
      </ReactMarkdown>
    </div>
  );
}

function isDeliveryStatus(item: TimelineItem | undefined) {
  return item?.kind === 'status' && item.tone === 'delivery';
}

function canMergeAssistantMessage(left: TimelineItem | undefined, right: TimelineItem | undefined) {
  return Boolean(
    left?.kind === 'message' &&
    right?.kind === 'message' &&
    left.role === 'assistant' &&
    right.role === 'assistant' &&
    left.runId &&
    left.runId === right.runId &&
    !left.attachments?.length &&
    !right.attachments?.length,
  );
}

function isMergedAssistantContinuation(items: TimelineItem[], index: number) {
  return canMergeAssistantMessage(items[index - 1], items[index]);
}

function mergedAssistantMessage(items: TimelineItem[], index: number, item: Extract<TimelineItem, { kind: 'message' }>) {
  let content = item.content;
  let thinkingContent = item.thinkingContent || '';
  let showingThinking = item.showingThinking;
  let nextIndex = index + 1;
  while (canMergeAssistantMessage(item, items[nextIndex])) {
    const nextItem = items[nextIndex] as Extract<TimelineItem, { kind: 'message' }>;
    content += nextItem.content;
    thinkingContent += nextItem.thinkingContent || '';
    showingThinking = showingThinking || nextItem.showingThinking;
    nextIndex += 1;
  }
  return {
    content,
    thinkingContent: thinkingContent || undefined,
    showingThinking,
  };
}

function ImagePreviewDialog({ attachment, onClose }: { attachment: ImageAttachment | null; onClose: () => void }) {
  useEffect(() => {
    if (!attachment) {
      return;
    }
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [attachment, onClose]);

  if (!attachment) {
    return null;
  }

  return (
    <div className="image-preview-backdrop" onClick={onClose} role="presentation">
      <section
        aria-label="图片预览"
        className="image-preview-dialog"
        onClick={(event) => event.stopPropagation()}
      >
        <button aria-label="关闭图片预览" className="image-preview-close" onClick={onClose} type="button">
          ×
        </button>
        <img alt={attachment.name || '图片预览'} className="image-preview-full" src={attachment.dataUrl} />
      </section>
    </div>
  );
}

export function ChatTimeline({ items, scrollToBottomKey }: Props) {
  const timelineRef = useRef<HTMLDivElement | null>(null);
  const stickToBottom = useRef(true);
  const lastScrollToBottomKey = useRef<Props['scrollToBottomKey']>(scrollToBottomKey);
  const [previewAttachment, setPreviewAttachment] = useState<ImageAttachment | null>(null);

  useLayoutEffect(() => {
    const timeline = timelineRef.current;
    if (!timeline) {
      return;
    }
    const forcedScroll = lastScrollToBottomKey.current !== scrollToBottomKey;
    lastScrollToBottomKey.current = scrollToBottomKey;
    if (!forcedScroll && !stickToBottom.current) {
      return;
    }
    timeline.scrollTop = timeline.scrollHeight;
    stickToBottom.current = true;
  }, [scrollToBottomKey, items.length]);

  useEffect(() => {
    const timeline = timelineRef.current;
    if (!timeline) {
      return;
    }
    const updateStickiness = () => {
      stickToBottom.current = isAtBottom(timeline);
    };
    timeline.addEventListener('scroll', updateStickiness, { passive: true });
    updateStickiness();
    return () => timeline.removeEventListener('scroll', updateStickiness);
  }, []);

  return (
    <>
      <div className="timeline" ref={timelineRef}>
        {items.map((item, index) => {
          const nextItem = items[index + 1];
          if (isDeliveryStatus(item) && nextItem?.kind === 'message' && nextItem.role === 'assistant') {
            return null;
          }
          if (isMergedAssistantContinuation(items, index)) {
            return null;
          }
          if (item.kind === 'message') {
            const previousItem = items[index - 1];
            const deliveryNotice = item.role === 'assistant' && previousItem?.kind === 'status' && previousItem.tone === 'delivery'
              ? previousItem.text
              : '';
            const displayMessage = item.role === 'assistant' ? mergedAssistantMessage(items, index, item) : item;
            const hasContent = displayMessage.content.trim() !== '';
            const hasAttachments = Boolean(item.attachments?.length);
            const hasCollapsedThinking = item.role === 'assistant' && Boolean(displayMessage.thinkingContent) && !displayMessage.showingThinking;
            const shouldShowPlaceholder = !hasContent && !hasAttachments && !hasCollapsedThinking;
            return (
              <div className={`message ${item.role}`} key={item.id}>
                <div className="message-role">{roleLabel(item.role)}</div>
                {deliveryNotice && <div className="message-delivery-notice">{deliveryNotice}</div>}
                {item.attachments && item.attachments.length > 0 && (
                  <div className="message-attachments">
                    {item.attachments.map((attachment, index) => (
                      <button
                        aria-label={`预览${attachment.name || `上传图片 ${index + 1}`}`}
                        className="message-image-button"
                        key={attachment.id || `${item.id}-${index}`}
                        onClick={() => setPreviewAttachment(attachment)}
                        type="button"
                      >
                        <img
                          alt={attachment.name || `上传图片 ${index + 1}`}
                          className="message-image"
                          src={attachment.dataUrl}
                        />
                      </button>
                    ))}
                  </div>
                )}
                {(hasContent || shouldShowPlaceholder) && (
                  <div className="message-content">
                    <MarkdownContent content={hasContent ? displayMessage.content : '...'} />
                  </div>
                )}
                {hasCollapsedThinking && (
                  <details className="message-thinking">
                    <summary>显示思考过程</summary>
                    <div className="message-thinking-content">{displayMessage.thinkingContent}</div>
                  </details>
                )}
              </div>
            );
          }
          if (item.kind === 'tool') {
            return <ToolCallCard key={item.id} item={item} />;
          }
          if (item.kind === 'file') {
            return <FileChangeCard key={item.id} item={item} />;
          }
          if (item.kind === 'self-review') {
            return <SelfReviewCard key={item.id} item={item} />;
          }
          return (
            <div className={`status-line ${item.tone ?? ''}`} key={item.id}>
              {item.text}
            </div>
          );
        })}
        {items.length === 0 && <div className="empty-thread">新建对话后，发送一条消息开始。</div>}
      </div>
      <ImagePreviewDialog attachment={previewAttachment} onClose={() => setPreviewAttachment(null)} />
    </>
  );
}
