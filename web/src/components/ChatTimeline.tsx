import { useEffect, useLayoutEffect, useRef, useState } from 'react';

import type { ConversationAgent, ImageAttachment, TimelineItem } from '../types/events';
import { FileChangeCard } from './FileChangeCard';
import { MarkdownContent } from './MarkdownContent';
import { SelfReviewCard } from './SelfReviewCard';
import { ToolCallCard } from './ToolCallCard';

type Props = {
  items: TimelineItem[];
  agents?: ConversationAgent[];
  selectedAgentId?: string;
  scrollToBottomKey?: string | number | null;
  hasMoreBefore?: boolean;
  loadingBefore?: boolean;
  loadBeforeError?: string | null;
  historyTrimmed?: boolean;
  loadBeforeKey?: string | number | null;
  onLoadBefore?: () => void;
};

const BOTTOM_THRESHOLD = 16;

function agentLabel(agent: ConversationAgent | undefined) {
  return agent?.name?.trim() || agent?.id || '';
}

function roleLabel(role: 'user' | 'assistant' | 'system', agentId: string | undefined, agents: ConversationAgent[], selectedAgentId: string | undefined) {
  if (role === 'user') {
    return '我';
  }
  if (role === 'system') {
    return '系统';
  }
  return agentLabel(agents.find((agent) => agent.id === agentId))
    || agentLabel(agents.find((agent) => agent.id === selectedAgentId))
    || '员工';
}

function isAtBottom(element: HTMLDivElement) {
  return element.scrollHeight - element.scrollTop - element.clientHeight <= BOTTOM_THRESHOLD;
}

function MessageMarkdownContent({ content }: { content: string }) {
  return (
    <div className="message-markdown">
      <MarkdownContent>{content}</MarkdownContent>
    </div>
  );
}

function agentNoticeContent(content: string) {
  const trimmed = content.trim();
  const directMatch = trimmed.match(/^收到来自\s+"([^"]+)"\s+的消息。(?:\s+|\n+)([\s\S]*)$/);
  if (directMatch) {
    return {
      source: directMatch[1],
      title: '发来一条消息',
      detail: '等待读取完整内容',
      instruction: directMatch[2].trim(),
    };
  }
  const groupMatch = trimmed.match(/^群聊收到来自\s+"([^"]+)"\s+的消息。(?:\s+|\n+)([\s\S]*)$/);
  if (groupMatch) {
    return {
      source: groupMatch[1],
      title: '在群聊发来一条消息',
      detail: '等待读取完整内容',
      instruction: groupMatch[2].trim(),
    };
  }
  return null;
}

function AgentNotice({ content }: { content: string }) {
  const notice = agentNoticeContent(content);
  if (!notice) {
    return <MessageMarkdownContent content={content} />;
  }
  return (
    <div className="system-notice-content">
      <div className="system-notice-main">
        <span className="system-notice-source">{notice.source}</span>
        {' '}
        {notice.title}
      </div>
      <div className="system-notice-detail">{notice.detail}</div>
      {notice.instruction && <div className="system-notice-tool">{notice.instruction}</div>}
    </div>
  );
}

function canMergeAssistantMessage(left: TimelineItem | undefined, right: TimelineItem | undefined) {
  return Boolean(
    left?.kind === 'message' &&
    right?.kind === 'message' &&
    left.role === 'assistant' &&
    right.role === 'assistant' &&
    !left.id.startsWith('group-message-') &&
    !right.id.startsWith('group-message-') &&
    left.runId &&
    left.runId === right.runId &&
    left.agentId === right.agentId &&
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

export function ChatTimeline({ items, agents = [], selectedAgentId, scrollToBottomKey, hasMoreBefore = false, loadingBefore = false, loadBeforeError = null, historyTrimmed = false, loadBeforeKey = null, onLoadBefore }: Props) {
  const timelineRef = useRef<HTMLDivElement | null>(null);
  const stickToBottom = useRef(true);
  const lastScrollToBottomKey = useRef<Props['scrollToBottomKey']>(scrollToBottomKey);
  const historyLoadState = useRef({ hasMoreBefore, loadingBefore, loadBeforeKey, onLoadBefore });
  const lastAutoLoadBeforeKey = useRef<Props['loadBeforeKey'] | symbol>(Symbol('尚未自动加载'));
  const [previewAttachment, setPreviewAttachment] = useState<ImageAttachment | null>(null);
  const [showJumpToBottom, setShowJumpToBottom] = useState(false);

  historyLoadState.current = { hasMoreBefore, loadingBefore, loadBeforeKey, onLoadBefore };

  function updateJumpToBottom(timeline: HTMLDivElement) {
    const hasScrollableHistory = timeline.scrollHeight - timeline.clientHeight > BOTTOM_THRESHOLD;
    const atBottom = isAtBottom(timeline);
    stickToBottom.current = atBottom;
    const shouldShow = hasScrollableHistory && !atBottom;
    setShowJumpToBottom((current) => current === shouldShow ? current : shouldShow);
  }

  function jumpToBottom() {
    const timeline = timelineRef.current;
    if (!timeline) {
      return;
    }
    timeline.scrollTo({ top: timeline.scrollHeight, behavior: 'smooth' });
    stickToBottom.current = true;
    setShowJumpToBottom(false);
  }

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
    updateJumpToBottom(timeline);
  }, [scrollToBottomKey, items.length]);

  useEffect(() => {
    const timeline = timelineRef.current;
    if (!timeline) {
      return;
    }
    const updateStickiness = () => {
      updateJumpToBottom(timeline);
      const history = historyLoadState.current;
      if (
        timeline.scrollTop <= BOTTOM_THRESHOLD
        && history.hasMoreBefore
        && !history.loadingBefore
        && history.onLoadBefore
        && lastAutoLoadBeforeKey.current !== history.loadBeforeKey
      ) {
        lastAutoLoadBeforeKey.current = history.loadBeforeKey;
        history.onLoadBefore();
      }
    };
    timeline.addEventListener('scroll', updateStickiness, { passive: true });
    updateJumpToBottom(timeline);
    return () => timeline.removeEventListener('scroll', updateStickiness);
  }, []);

  return (
    <>
      <div className="timeline-shell">
        <div className="timeline" ref={timelineRef}>
          {(hasMoreBefore || historyTrimmed || loadBeforeError) && (
            <div className="timeline-history-control">
              {loadBeforeError && <div className="timeline-history-error">{loadBeforeError}</div>}
              {historyTrimmed && !loadBeforeError && <div className="timeline-history-note">已隐藏更早记录，可继续向上加载。</div>}
              <button
                className="timeline-history-button"
                disabled={loadingBefore || !hasMoreBefore}
                onClick={onLoadBefore}
                type="button"
              >
                {loadingBefore ? '正在加载更早记录...' : hasMoreBefore ? '加载更早记录' : '暂无更早记录'}
              </button>
            </div>
          )}
          {items.map((item, index) => {
            if (isMergedAssistantContinuation(items, index)) {
              return null;
            }
            if (item.kind === 'message') {
              const displayMessage = item.role === 'assistant' ? mergedAssistantMessage(items, index, item) : item;
              const hasContent = displayMessage.content.trim() !== '';
              const hasAttachments = Boolean(item.attachments?.length);
              const hasCollapsedThinking = item.role === 'assistant' && Boolean(displayMessage.thinkingContent) && !displayMessage.showingThinking;
              const shouldShowPlaceholder = !hasContent && !hasAttachments && !hasCollapsedThinking;
              return (
                <div className={`message ${item.role}${item.role === 'system' && agentNoticeContent(displayMessage.content) ? ' agent-notice' : ''}`} key={item.id}>
                  <div className="message-role">{roleLabel(item.role, item.agentId, agents, selectedAgentId)}</div>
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
                      {item.role === 'system'
                        ? <AgentNotice content={hasContent ? displayMessage.content : '...'} />
                        : <MessageMarkdownContent content={hasContent ? displayMessage.content : '...'} />}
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
        {showJumpToBottom && (
          <button
            aria-label="滑到聊天底部"
            className="timeline-jump-bottom"
            onClick={jumpToBottom}
            title="滑到聊天底部"
            type="button"
          >
            <span aria-hidden="true" />
          </button>
        )}
      </div>
      <ImagePreviewDialog attachment={previewAttachment} onClose={() => setPreviewAttachment(null)} />
    </>
  );
}
