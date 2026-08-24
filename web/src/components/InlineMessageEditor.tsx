import { useEffect, useRef, useState } from 'react';

import type { ImageAttachment, Message, PluginMention } from '../types/events';
import { buildEditableContent } from '../timelineEditHelpers';

type Props = {
  /** 可编辑的本地用户消息。 */
  message: Message;
  conversationId: string;
  /** 提交重写；返回错误信息表示失败，返回空串/null 表示成功。 */
  onRewrite: (input: { conversationId: string; turnId: string; content: string; pluginMentions: PluginMention[]; attachments: ImageAttachment[] }) => Promise<string | null>;
  /** API 失败时由外层展示可关闭错误弹窗（App 的 setError）。 */
  onError?: (message: string) => void;
  /** 取消编辑。 */
  onCancel?: () => void;
  /** 成功后由外层处理刷新。 */
  onRewritten?: () => void;
};

/** Codex 风格内联编辑：替换原消息内容，保留文本/图片/插件引用，展示副作用不回滚提示。 */
export function InlineMessageEditor({ message, conversationId, onRewrite, onError, onCancel, onRewritten }: Props) {
  const [text, setText] = useState('');
  const [pluginMentions, setPluginMentions] = useState<PluginMention[]>([]);
  const [attachments, setAttachments] = useState<ImageAttachment[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [fieldError, setFieldError] = useState<string | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);

  useEffect(() => {
    const content = buildEditableContent(message);
    setText(content.text);
    setPluginMentions(content.pluginMentions);
    setAttachments(content.attachments);
    setFieldError(null);
    // 下一帧聚焦，便于直接输入
    window.setTimeout(() => {
      textareaRef.current?.focus();
      textareaRef.current?.select();
    }, 0);
  }, [message]);

  async function handleSubmit() {
    const content = text.trim();
    if (!content && attachments.length === 0) {
      setFieldError('内容或图片不能为空');
      return;
    }
    if (!message.turnId) {
      setFieldError('该消息缺少轮次信息，无法编辑');
      return;
    }
    setSubmitting(true);
    setFieldError(null);
    try {
      const failure = await onRewrite({
        conversationId,
        turnId: message.turnId,
        content,
        pluginMentions,
        attachments,
      });
      if (failure) {
        onError?.(failure);
        setSubmitting(false);
        return;
      }
      setSubmitting(false);
      onRewritten?.();
    } catch (caught) {
      onError?.(caught instanceof Error ? caught.message : '编辑失败，请稍后重试');
      setSubmitting(false);
    }
  }

  function handleKeyDown(event: React.KeyboardEvent) {
    if (event.key === 'Escape') {
      event.preventDefault();
      onCancel?.();
      return;
    }
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      void handleSubmit();
    }
  }

  return (
    <div className="message-inline-editor">
      <textarea
        aria-label="编辑消息内容"
        className="message-inline-editor-input"
        onChange={(event) => setText(event.target.value)}
        onKeyDown={handleKeyDown}
        ref={textareaRef}
        rows={Math.min(8, Math.max(2, text.split('\n').length + 1))}
        value={text}
      />
      {(attachments.length > 0 || pluginMentions.length > 0) && (
        <div className="message-inline-editor-meta">
          {attachments.map((attachment) => (
            <span className="message-inline-editor-chip" key={attachment.id || attachment.name || attachment.dataUrl}>
              图片 {attachment.name || '未命名'}
            </span>
          ))}
          {pluginMentions.map((mention) => (
            <span className="message-inline-editor-chip" key={`${mention.pluginId}-${mention.skillName || ''}`}>
              @{mention.kind === 'plugin_skill' && mention.skillName ? `${mention.pluginName}/${mention.skillName}` : mention.pluginName}
            </span>
          ))}
          <span className="message-inline-editor-note">图片与插件引用将随消息保留提交</span>
        </div>
      )}
      <div className="message-inline-editor-warning">将丢弃本轮对话记录；已经执行的文件修改和外部操作不会自动回滚</div>
      <div className="message-inline-editor-actions">
        <button
          className="message-inline-editor-cancel"
          disabled={submitting}
          onClick={onCancel}
          type="button"
        >
          取消
        </button>
        <button
          className="message-inline-editor-submit"
          disabled={submitting || (!text.trim() && attachments.length === 0)}
          onClick={() => void handleSubmit()}
          type="button"
        >
          {submitting ? '提交中…' : '重新发送'}
        </button>
      </div>
      {fieldError && (
        <div className="message-inline-editor-error" role="alert">
          <span>{fieldError}</span>
          <button aria-label="关闭错误提示" onClick={() => setFieldError(null)} type="button">×</button>
        </div>
      )}
    </div>
  );
}
