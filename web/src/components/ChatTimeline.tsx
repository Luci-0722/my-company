import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';

import type { ConversationAgent, ImageAttachment, Message, PluginMention, TimelineItem } from '../types/events';
import { DEFAULT_CHAIRMAN_APPEARANCE, EXECUTIVE_ASSISTANT_APPEARANCE } from '../utils/officeAppearance';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';
import { orderTimelineItemsByTurn } from '../timelineTurnOrdering';
import { buildTimelineRenderEntries } from './chatTimelineGrouping';
import { ContextCompressionCard } from './ContextCompressionCard';
import { InlineMessageEditor } from './InlineMessageEditor';
import { MarkdownContent } from './MarkdownContent';
import { SocialImagePreviewDialog, SocialMessageAttachments, type SocialImagePreview } from './SocialAttachments';
import { TimelineActionLine } from './TimelineActionLine';
import { TimelineFileSummaryCard, type TimelineFileChangeSelection } from './TimelineFileSummary';
import { TimelineProcess } from './TimelineProcess';
import type { ParsedWorkspaceFileReference } from './MarkdownContent';

type Props = {
  items: TimelineItem[];
  agents?: ConversationAgent[];
  selectedAgentId?: string;
  chairmanAppearance?: string;
  scrollToBottomKey?: string | number | null;
  hasMoreBefore?: boolean;
  loadingBefore?: boolean;
  loadBeforeError?: string | null;
  historyTrimmed?: boolean;
  loadBeforeKey?: string | number | null;
  onLoadBefore?: () => void;
  onOpenWorkspaceFileReference?: (reference: ParsedWorkspaceFileReference) => void;
  onOpenFileChange?: (selection: TimelineFileChangeSelection) => void;
  /** 可编辑的中断用户消息（最新 cancelled 本地 human chat 消息）。 */
  editableMessage?: Message | null;
  conversationId?: string;
  onRewriteTurn?: (input: { conversationId: string; turnId: string; content: string; pluginMentions: PluginMention[]; attachments: ImageAttachment[] }) => Promise<string | null>;
  onTurnRewritten?: () => void;
  /** 重写失败时展示可关闭错误弹窗。 */
  onEditError?: (message: string) => void;
};

const BOTTOM_THRESHOLD = 16;

type HistoryScrollAnchor = {
  scrollHeight: number;
  scrollTop: number;
  loadingObserved: boolean;
};

export function scrollTopAfterHistoryPrepend(previousScrollHeight: number, previousScrollTop: number, nextScrollHeight: number) {
  return Math.max(0, previousScrollTop + nextScrollHeight - previousScrollHeight);
}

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

function MessageMarkdownContent({ content, onOpenWorkspaceFileReference }: { content: string; onOpenWorkspaceFileReference?: (reference: ParsedWorkspaceFileReference) => void }) {
  return (
    <div className="message-markdown">
      <MarkdownContent onOpenWorkspaceFileReference={onOpenWorkspaceFileReference}>{content}</MarkdownContent>
    </div>
  );
}

type MessageCopyStatus = 'idle' | 'copied' | 'failed';

function MessageCopyButton({ content }: { content: string }) {
  const [status, setStatus] = useState<MessageCopyStatus>('idle');
  const resetTimerRef = useRef<number | null>(null);

  useEffect(() => () => {
    if (resetTimerRef.current !== null) {
      window.clearTimeout(resetTimerRef.current);
    }
  }, []);

  async function copyMessage() {
    if (resetTimerRef.current !== null) {
      window.clearTimeout(resetTimerRef.current);
    }
    try {
      await navigator.clipboard.writeText(content);
      setStatus('copied');
    } catch {
      setStatus('failed');
    }
    resetTimerRef.current = window.setTimeout(() => {
      setStatus('idle');
      resetTimerRef.current = null;
    }, 1600);
  }

  const label = status === 'copied' ? '已复制' : status === 'failed' ? '复制失败' : '复制';
  return (
    <button
      aria-label={status === 'copied' ? 'AI 消息已复制' : status === 'failed' ? '重试复制 AI 消息' : '复制 AI 消息'}
      className={`message-copy-button ${status}`}
      onClick={copyMessage}
      title={label}
      type="button"
    >
      <svg aria-hidden="true" focusable="false" viewBox="0 0 20 20">
        {status === 'copied'
          ? <path d="m4.5 10 3.3 3.3 7.7-7.8" />
          : <><rect height="10" rx="1.5" width="9" x="7" y="6" /><path d="M5 13H4a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h7a1 1 0 0 1 1 1v1" /></>}
      </svg>
      <span aria-live="polite">{label}</span>
    </button>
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

function TimelineMessageBubble({
  item,
  agents,
  selectedAgentId,
  onPreviewAttachment,
  onPreviewSocialAttachment,
  onOpenWorkspaceFileReference,
  editableMessage,
  conversationId,
  onRewriteTurn,
  onTurnRewritten,
  onEditError,
}: {
  item: Extract<TimelineItem, { kind: 'message' }>;
  agents: ConversationAgent[];
  selectedAgentId?: string;
  onPreviewAttachment: (attachment: ImageAttachment) => void;
  onPreviewSocialAttachment: (preview: NonNullable<SocialImagePreview>) => void;
  onOpenWorkspaceFileReference?: (reference: ParsedWorkspaceFileReference) => void;
  editableMessage?: Message | null;
  conversationId?: string;
  onRewriteTurn?: (input: { conversationId: string; turnId: string; content: string; pluginMentions: PluginMention[]; attachments: ImageAttachment[] }) => Promise<string | null>;
  onTurnRewritten?: () => void;
  onEditError?: (message: string) => void;
}) {
  const messageTime = formatMessageTime(item.createdAt);
  const [editing, setEditing] = useState(false);
  const canEdit = Boolean(
    editableMessage
    && item.kind === 'message'
    && item.role === 'user'
    && item.id === editableMessage.id
    && conversationId
    && onRewriteTurn,
  );
  return (
    <div className={`message ${item.role}${item.externalInput ? ' external-input' : ''}${messageTime ? ' has-time' : ''}${editing ? ' is-editing' : ''}`}>
      <div className="message-role">
        {item.externalInput && <span aria-hidden="true" className="message-source-icon">↗</span>}
        {item.sourceLabel || roleLabel(item.role, item.agentId, agents, selectedAgentId)}
        {item.sourceDetail && <span className="message-source-detail">{item.sourceDetail}</span>}
      </div>
      {item.senderKind === 'external_chairman' && (
        <div className="message-source-badge">来自：{item.senderCompanyName}董事长 {item.senderDisplayName}</div>
      )}
      {item.replyAudience && (
        <div className="message-source-badge reply">回复给：{item.replyAudience.companyName}董事长 {item.replyAudience.displayName}</div>
      )}
      {editing && editableMessage ? (
        <InlineMessageEditor
          conversationId={conversationId as string}
          message={editableMessage}
          onCancel={() => setEditing(false)}
          onError={onEditError}
          onRewrite={onRewriteTurn as (input: { conversationId: string; turnId: string; content: string; pluginMentions: PluginMention[]; attachments: ImageAttachment[] }) => Promise<string | null>}
          onRewritten={onTurnRewritten}
        />
      ) : (
        <>
          {item.attachments && item.attachments.length > 0 && (
            <div className="message-attachments">
              {item.attachments.map((attachment, index) => (
                <button
                  aria-label={`预览${attachment.name || `上传图片 ${index + 1}`}`}
                  className="message-image-button"
                  key={attachment.id || `${item.id}-${index}`}
                  onClick={() => onPreviewAttachment(attachment)}
                  type="button"
                >
                  <img alt={attachment.name || `上传图片 ${index + 1}`} className="message-image" src={attachment.dataUrl} />
                </button>
              ))}
            </div>
          )}
          {item.socialAttachments && (
            <SocialMessageAttachments attachments={item.socialAttachments} onPreview={onPreviewSocialAttachment} />
          )}
          {item.content && <div className="message-content"><MessageMarkdownContent content={item.content} onOpenWorkspaceFileReference={onOpenWorkspaceFileReference} /></div>}
          {item.role === 'assistant' && item.content && (
            <div className="message-actions">
              <MessageCopyButton content={item.content} />
            </div>
          )}
          {canEdit && (
            <div className="message-edit-area">
              <button
                aria-label="重新发送这条消息"
                className="message-edit-button"
                onClick={() => setEditing(true)}
                title="重新发送这条消息（仅本地已中断消息可编辑）"
                type="button"
              >
                <svg aria-hidden="true" focusable="false" viewBox="0 0 20 20">
                  <path d="M13.6 2.9a1.6 1.6 0 0 1 2.3 0l1.2 1.2a1.6 1.6 0 0 1 0 2.3l-8.6 8.6-3.4.9.9-3.4 8.6-8.6Z" />
                </svg>
                <span>重新发送</span>
              </button>
            </div>
          )}
        </>
      )}
      {messageTime && (
        <time aria-label={`发送时间 ${messageTime.fullLabel}`} className="message-time" dateTime={item.createdAt} title={messageTime.fullLabel}>
          {messageTime.label}
        </time>
      )}
    </div>
  );
}

function TimelineGroupMessage({
  item,
  agents,
  chairmanAppearance,
  onPreviewAttachment,
  onOpenWorkspaceFileReference,
}: {
  item: Extract<TimelineItem, { kind: 'group-message' }>;
  agents: ConversationAgent[];
  chairmanAppearance: string;
  onPreviewAttachment: (attachment: ImageAttachment) => void;
  onOpenWorkspaceFileReference?: (reference: ParsedWorkspaceFileReference) => void;
}) {
  const senderAgent = agents.find((agent) => agent.id === item.senderAgentId);
  const appearance = item.senderAppearance?.trim()
    || (item.direction === 'outgoing' ? chairmanAppearance : senderAgent?.appearance || EXECUTIVE_ASSISTANT_APPEARANCE);
  const messageTime = formatMessageTime(item.createdAt);
  return (
    <article className={`friend-message ${item.direction} timeline-group-message`}>
      <span aria-hidden="true" className="friend-message-avatar"><img alt="" src={officeCharacterPortraitPath(appearance)} /></span>
      <div className="friend-message-content">
        <div className="friend-message-author">{item.senderName}</div>
        <div className="friend-message-bubble"><MessageMarkdownContent content={item.content} onOpenWorkspaceFileReference={onOpenWorkspaceFileReference} /></div>
        {item.attachments && item.attachments.length > 0 && (
          <div className="message-attachments">
            {item.attachments.map((attachment, index) => (
              <button aria-label={`预览${attachment.name || `上传图片 ${index + 1}`}`} className="message-image-button" key={attachment.id || `${item.id}-${index}`} onClick={() => onPreviewAttachment(attachment)} type="button">
                <img alt={attachment.name || `上传图片 ${index + 1}`} className="message-image" src={attachment.dataUrl} />
              </button>
            ))}
          </div>
        )}
        {messageTime && <footer><time title={messageTime.fullLabel}>{messageTime.label}</time></footer>}
      </div>
    </article>
  );
}

export function ChatTimeline({ items, agents = [], selectedAgentId, chairmanAppearance = DEFAULT_CHAIRMAN_APPEARANCE, scrollToBottomKey, hasMoreBefore = false, loadingBefore = false, loadBeforeError = null, historyTrimmed = false, loadBeforeKey = null, onLoadBefore, onOpenWorkspaceFileReference, onOpenFileChange, editableMessage = null, conversationId, onRewriteTurn, onTurnRewritten, onEditError }: Props) {
  const timelineRef = useRef<HTMLDivElement | null>(null);
  const timelineContentRef = useRef<HTMLDivElement | null>(null);
  const stickToBottom = useRef(true);
  const preserveBottomOnResize = useRef(false);
  const historyScrollAnchor = useRef<HistoryScrollAnchor | null>(null);
  const lastScrollToBottomKey = useRef<Props['scrollToBottomKey']>(scrollToBottomKey);
  const historyLoadState = useRef({ hasMoreBefore, historyTrimmed, loadingBefore, loadBeforeKey, onLoadBefore });
  const lastAutoLoadBeforeKey = useRef<Props['loadBeforeKey'] | symbol>(Symbol('尚未自动加载'));
  const [previewAttachment, setPreviewAttachment] = useState<ImageAttachment | null>(null);
  const [socialImagePreview, setSocialImagePreview] = useState<SocialImagePreview>(null);
  const [showJumpToBottom, setShowJumpToBottom] = useState(false);
  const orderedItems = useMemo(() => orderTimelineItemsByTurn(items), [items]);
  const renderEntries = useMemo(() => buildTimelineRenderEntries(orderedItems), [orderedItems]);

  historyLoadState.current = { hasMoreBefore, historyTrimmed, loadingBefore, loadBeforeKey, onLoadBefore };

  function requestEarlierHistory() {
    const timeline = timelineRef.current;
    const history = historyLoadState.current;
    if (!timeline || history.loadingBefore || (!history.hasMoreBefore && !history.historyTrimmed) || !history.onLoadBefore) {
      return;
    }
    historyScrollAnchor.current = {
      scrollHeight: timeline.scrollHeight,
      scrollTop: timeline.scrollTop,
      loadingObserved: false,
    };
    stickToBottom.current = false;
    history.onLoadBefore();
  }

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
        && (history.hasMoreBefore || history.historyTrimmed)
        && !history.loadingBefore
        && history.onLoadBefore
        && lastAutoLoadBeforeKey.current !== history.loadBeforeKey
      ) {
        lastAutoLoadBeforeKey.current = history.loadBeforeKey;
        requestEarlierHistory();
      }
    };
    timeline.addEventListener('scroll', updateStickiness, { passive: true });
    updateJumpToBottom(timeline);
    return () => timeline.removeEventListener('scroll', updateStickiness);
  }, []);

  useLayoutEffect(() => {
    const timeline = timelineRef.current;
    const anchor = historyScrollAnchor.current;
    if (!timeline || !anchor) {
      return;
    }
    if (loadingBefore) {
      anchor.loadingObserved = true;
      return;
    }
    if (!anchor.loadingObserved) {
      return;
    }
    timeline.scrollTop = scrollTopAfterHistoryPrepend(anchor.scrollHeight, anchor.scrollTop, timeline.scrollHeight);
    historyScrollAnchor.current = null;
    stickToBottom.current = false;
    updateJumpToBottom(timeline);
  }, [hasMoreBefore, historyTrimmed, items.length, loadBeforeError, loadBeforeKey, loadingBefore]);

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
                  disabled={loadingBefore || (!hasMoreBefore && !historyTrimmed)}
                  onClick={requestEarlierHistory}
                  type="button"
                >
                  {loadingBefore ? '正在加载更早记录...' : hasMoreBefore || historyTrimmed ? '加载更早记录' : '暂无更早记录'}
                </button>
              </div>
            )}
            {renderEntries.map((entry) => {
              if (entry.kind === 'action') {
                return (
                  <TimelineActionLine
                    action={entry.action}
                    key={entry.action.id}
                    onBeforeLayoutChange={() => {
                      preserveBottomOnResize.current = stickToBottom.current;
                    }}
                  />
                );
              }
              if (entry.kind === 'process') {
                return (
                  <TimelineProcess
                    key={entry.process.id}
                    process={entry.process}
                    onBeforeLayoutChange={() => {
                      preserveBottomOnResize.current = stickToBottom.current;
                    }}
                    onPreviewAttachment={setPreviewAttachment}
                    onPreviewSocialAttachment={setSocialImagePreview}
                  />
                );
              }
              if (entry.kind === 'file-summary') {
                return (
                  <TimelineFileSummaryCard
                    key={entry.summary.id}
                    summary={entry.summary}
                    onOpenFileChange={onOpenFileChange}
                    onBeforeLayoutChange={() => {
                      preserveBottomOnResize.current = stickToBottom.current;
                    }}
                  />
                );
              }
              if (entry.kind === 'group-message') {
                return <TimelineGroupMessage agents={agents} chairmanAppearance={chairmanAppearance} item={entry.item} key={entry.item.id} onOpenWorkspaceFileReference={onOpenWorkspaceFileReference} onPreviewAttachment={setPreviewAttachment} />;
              }
              if (entry.kind === 'context-compression') {
                return <ContextCompressionCard item={entry.item} key={entry.item.id} />;
              }
              const { item } = entry;
              if (item.kind === 'message') {
                return (
                  <TimelineMessageBubble
                    agents={agents}
                    conversationId={conversationId}
                    editableMessage={editableMessage}
                    item={item}
                    key={item.id}
                    onEditError={onEditError}
                    onPreviewAttachment={setPreviewAttachment}
                    onPreviewSocialAttachment={setSocialImagePreview}
                    onOpenWorkspaceFileReference={onOpenWorkspaceFileReference}
                    onRewriteTurn={onRewriteTurn}
                    onTurnRewritten={onTurnRewritten}
                    selectedAgentId={selectedAgentId}
                  />
                );
              }
              return null;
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
      <SocialImagePreviewDialog preview={socialImagePreview} onClose={() => setSocialImagePreview(null)} />
    </>
  );
}
