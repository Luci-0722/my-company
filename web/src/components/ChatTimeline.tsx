import { useEffect, useLayoutEffect, useRef } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

import type { TimelineItem } from '../types/events';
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

export function ChatTimeline({ items, scrollToBottomKey }: Props) {
  const timelineRef = useRef<HTMLDivElement | null>(null);
  const stickToBottom = useRef(true);
  const lastScrollToBottomKey = useRef<Props['scrollToBottomKey']>(scrollToBottomKey);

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
    <div className="timeline" ref={timelineRef}>
      {items.map((item) => {
        if (item.kind === 'message') {
          return (
            <div className={`message ${item.role}`} key={item.id}>
              <div className="message-role">{roleLabel(item.role)}</div>
              {item.attachments && item.attachments.length > 0 && (
                <div className="message-attachments">
                  {item.attachments.map((attachment, index) => (
                    <img
                      alt={attachment.name || `上传图片 ${index + 1}`}
                      className="message-image"
                      key={attachment.id || `${item.id}-${index}`}
                      src={attachment.dataUrl}
                    />
                  ))}
                </div>
              )}
              {(item.content || !item.attachments?.length) && (
                <div className="message-content">
                  <MarkdownContent content={item.content || '...'} />
                </div>
              )}
              {item.role === 'assistant' && item.thinkingContent && !item.showingThinking && (
                <details className="message-thinking">
                  <summary>显示思考过程</summary>
                  <div className="message-thinking-content">{item.thinkingContent}</div>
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
  );
}
