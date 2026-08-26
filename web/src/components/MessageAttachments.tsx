import type { ImageAttachment, MessageAttachment } from '../types/events';

function formatAttachmentSize(bytes: number) {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(bytes < 10 * 1024 ? 1 : 0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(bytes < 10 * 1024 * 1024 ? 1 : 0)} MB`;
}

function parentPath(path: string) {
  const normalized = path.replace(/[\\/]+$/, '');
  const separator = Math.max(normalized.lastIndexOf('/'), normalized.lastIndexOf('\\'));
  return separator > 0 ? normalized.slice(0, separator) : normalized;
}

// MessageAttachments 统一展示历史消息、群消息和处理队列中的图片与本地文件引用。
export function MessageAttachments({ attachments, idPrefix, onPreview }: {
  attachments: MessageAttachment[];
  idPrefix: string;
  onPreview?: (attachment: ImageAttachment) => void;
}) {
  if (attachments.length === 0) return null;
  return (
    <div className="message-attachments">
      {attachments.map((attachment, index) => attachment.type === 'image' ? (
        <button
          aria-label={`预览${attachment.name || `上传图片 ${index + 1}`}`}
          className="message-image-button"
          key={attachment.id || `${idPrefix}-image-${index}`}
          onClick={() => onPreview?.(attachment)}
          type="button"
        >
          <img alt={attachment.name || `上传图片 ${index + 1}`} className="message-image" src={attachment.dataUrl} />
        </button>
      ) : (
        <div className="message-local-file" key={attachment.id || `${idPrefix}-${attachment.path}`} title={attachment.path}>
          <span aria-hidden="true" className="message-local-file-icon" />
          <span className="message-local-file-copy">
            <strong>{attachment.name}</strong>
            <small>{formatAttachmentSize(attachment.sizeBytes)} · {parentPath(attachment.path)}</small>
          </span>
        </div>
      ))}
    </div>
  );
}
