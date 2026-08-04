import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react';

import type { ConversationAgent, ImageAttachment, TimelineItem, TimelineRunStatus } from '../types/events';
import { buildTimelineRenderEntries, timelineActivitySummary, type TimelineActivity } from './chatTimelineGrouping';
import { FileChangeCard } from './FileChangeCard';
import { ContextCompressionCard } from './ContextCompressionCard';
import { MarkdownContent } from './MarkdownContent';
import { NoticeGroupCard } from './NoticeGroupCard';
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

export function formatMessageTime(createdAt: string | undefined) {
  if (!createdAt) {
    return null;
  }
  const date = new Date(createdAt);
  if (!Number.isFinite(date.getTime())) {
    return null;
  }
  return {
    label: new Intl.DateTimeFormat('zh-CN', {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    }).format(date),
    fullLabel: new Intl.DateTimeFormat('zh-CN', {
      year: 'numeric',
      month: 'long',
      day: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    }).format(date),
  };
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
  let createdAt = item.createdAt;
  let nextIndex = index + 1;
  while (canMergeAssistantMessage(item, items[nextIndex])) {
    const nextItem = items[nextIndex] as Extract<TimelineItem, { kind: 'message' }>;
    content += nextItem.content;
    thinkingContent += nextItem.thinkingContent || '';
    showingThinking = showingThinking || nextItem.showingThinking;
    createdAt = nextItem.createdAt || createdAt;
    nextIndex += 1;
  }
  return {
    content,
    thinkingContent: thinkingContent || undefined,
    showingThinking,
    createdAt,
  };
}

function runActivityStatusLabel(status: TimelineRunStatus) {
  if (status === 'failed') {
    return '执行失败';
  }
  if (status === 'cancelled') {
    return '执行已中断';
  }
  return status === 'completed' ? '已完成' : '正在执行';
}

function TimelineActivityContent({ activity }: { activity: TimelineActivity }) {
  if (activity.kind === 'thinking') {
    return (
      <div className="timeline-activity-thinking">
        <div className="timeline-activity-thinking-label">思考过程</div>
        <div className="timeline-activity-thinking-content">{activity.content}</div>
      </div>
    );
  }
  const item = activity.item;
  if (item.kind === 'tool') {
    return <ToolCallCard item={item} />;
  }
  if (item.kind === 'file') {
    return <FileChangeCard item={item} />;
  }
  if (item.kind === 'self-review') {
    return <SelfReviewCard item={item} />;
  }
  if (item.kind === 'context-compression') {
    return <ContextCompressionCard item={item} />;
  }
  return <div className={`status-line ${item.tone ?? ''}`}>{item.text}</div>;
}

export function RunActivityGroup({ runId, runStatus, responseCompleted, activities, onBeforeLayoutChange }: {
  runId: string;
  runStatus: TimelineRunStatus;
  responseCompleted: boolean;
  activities: TimelineActivity[];
  onBeforeLayoutChange?: () => void;
}) {
  const contentId = useId();
  const shouldCollapse = responseCompleted && runStatus !== 'failed' && runStatus !== 'cancelled';
  const [expanded, setExpanded] = useState(!shouldCollapse);
  const previousState = useRef({ responseCompleted, runStatus });
  const summary = timelineActivitySummary(activities);

  useEffect(() => {
    const previous = previousState.current;
    const completedNow = responseCompleted
      && !previous.responseCompleted
      && runStatus !== 'failed'
      && runStatus !== 'cancelled';
    const failedNow = (runStatus === 'failed' || runStatus === 'cancelled')
      && previous.runStatus !== runStatus;
    if (completedNow) {
      onBeforeLayoutChange?.();
      setExpanded(false);
    } else if (failedNow) {
      onBeforeLayoutChange?.();
      setExpanded(true);
    }
    previousState.current = { responseCompleted, runStatus };
  }, [responseCompleted, runStatus]);

  return (
    <section className={`timeline-activity-group ${runStatus}`} data-run-id={runId}>
      <button
        aria-controls={contentId}
        aria-expanded={expanded}
        className="timeline-activity-toggle"
        onClick={() => {
          onBeforeLayoutChange?.();
          setExpanded((current) => !current);
        }}
        type="button"
      >
        <span aria-hidden="true" className={expanded ? 'timeline-activity-caret expanded' : 'timeline-activity-caret'}>›</span>
        <span className="timeline-activity-heading">
          <span className="timeline-activity-title">{runActivityStatusLabel(runStatus)} {summary.count} 项操作</span>
          <span className="timeline-activity-summary">{summary.detail}</span>
        </span>
      </button>
      {expanded && (
        <div className="timeline-activity-items" id={contentId}>
          {activities.map((activity) => <TimelineActivityContent activity={activity} key={activity.id} />)}
        </div>
      )}
    </section>
  );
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
  const timelineContentRef = useRef<HTMLDivElement | null>(null);
  const stickToBottom = useRef(true);
  const preserveBottomOnResize = useRef(false);
  const lastScrollToBottomKey = useRef<Props['scrollToBottomKey']>(scrollToBottomKey);
  const historyLoadState = useRef({ hasMoreBefore, loadingBefore, loadBeforeKey, onLoadBefore });
  const lastAutoLoadBeforeKey = useRef<Props['loadBeforeKey'] | symbol>(Symbol('尚未自动加载'));
  const [previewAttachment, setPreviewAttachment] = useState<ImageAttachment | null>(null);
  const [showJumpToBottom, setShowJumpToBottom] = useState(false);
  const renderEntries = useMemo(() => buildTimelineRenderEntries(items), [items]);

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

  useLayoutEffect(() => {
    const timeline = timelineRef.current;
    const content = timelineContentRef.current;
    if (!timeline || !content || typeof ResizeObserver === 'undefined') {
      return;
    }
    let animationFrame = 0;
    const observer = new ResizeObserver(() => {
      const shouldStayAtBottom = preserveBottomOnResize.current || stickToBottom.current;
      preserveBottomOnResize.current = false;
      window.cancelAnimationFrame(animationFrame);
      animationFrame = window.requestAnimationFrame(() => {
        if (shouldStayAtBottom) {
          timeline.scrollTop = timeline.scrollHeight;
          stickToBottom.current = true;
        }
        updateJumpToBottom(timeline);
      });
    });
    observer.observe(content);
    return () => {
      observer.disconnect();
      window.cancelAnimationFrame(animationFrame);
    };
  }, []);

  return (
    <>
      <div className="timeline-shell">
        <div className="timeline" ref={timelineRef}>
          <div className="timeline-content" ref={timelineContentRef}>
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
            {renderEntries.map((entry) => {
              if (entry.kind === 'notice-group') {
                return <NoticeGroupCard key={`notice-${entry.notices[0]?.id}`} notices={entry.notices} />;
              }
              if (entry.kind === 'activity-group') {
                return (
                  <RunActivityGroup
                    activities={entry.activities}
                    key={`activity-${entry.runId}`}
                    onBeforeLayoutChange={() => {
                      preserveBottomOnResize.current = stickToBottom.current;
                    }}
                    responseCompleted={entry.responseCompleted}
                    runId={entry.runId}
                    runStatus={entry.runStatus}
                  />
                );
              }
              const { item, itemIndex } = entry;
              if (isMergedAssistantContinuation(items, itemIndex)) {
                return null;
              }
              if (item.kind === 'message') {
                const displayMessage = item.role === 'assistant' ? mergedAssistantMessage(items, itemIndex, item) : item;
                const hasContent = displayMessage.content.trim() !== '';
                const hasAttachments = Boolean(item.attachments?.length);
                const hasCollapsedThinking = item.role === 'assistant'
                  && Boolean(displayMessage.thinkingContent)
                  && !displayMessage.showingThinking
                  && !entry.hideThinking;
                const shouldShowPlaceholder = !hasContent && !hasAttachments && !hasCollapsedThinking;
                const messageTime = formatMessageTime(displayMessage.createdAt);
                return (
                  <div className={`message ${item.role}${item.role === 'system' && agentNoticeContent(displayMessage.content) ? ' agent-notice' : ''}${messageTime ? ' has-time' : ''}`} key={item.id}>
                    <div className="message-role">{roleLabel(item.role, item.agentId, agents, selectedAgentId)}</div>
                    {item.senderKind === 'external_chairman' && (
                      <div className="message-source-badge">来自：{item.senderCompanyName}董事长 {item.senderDisplayName}</div>
                    )}
                    {item.replyAudience && (
                      <div className="message-source-badge reply">回复给：{item.replyAudience.companyName}董事长 {item.replyAudience.displayName}</div>
                    )}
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
                    {messageTime && (
                      <time
                        aria-label={`发送时间 ${messageTime.fullLabel}`}
                        className="message-time"
                        dateTime={displayMessage.createdAt}
                        title={messageTime.fullLabel}
                      >
                        {messageTime.label}
                      </time>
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
              if (item.kind === 'context-compression') {
                return <ContextCompressionCard key={item.id} item={item} />;
              }
              if (item.kind === 'notice') {
                return <NoticeGroupCard key={item.id} notices={[item]} />;
              }
              return (
                <div className={`status-line ${item.tone ?? ''}`} key={item.id}>
                  {item.text}
                </div>
              );
            })}
            {items.length === 0 && <div className="empty-thread">新建对话后，发送一条消息开始。</div>}
          </div>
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
