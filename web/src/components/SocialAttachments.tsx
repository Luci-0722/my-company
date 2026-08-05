import { useEffect } from 'react';
import type { SocialAttachment } from '../api/socialClient';
import { formatSocialAttachmentSize } from './FriendsPanel.helpers';

export type PendingSocialAttachment = {
  id: string;
  file: File;
  kind: 'image' | 'file';
  previewUrl: string;
};

export type SocialImagePreview = { name: string; src: string } | null;

function attachmentStatus(attachment: SocialAttachment) {
  if (attachment.status === 'downloading') return '正在缓存图片…';
  if (attachment.status === 'failed') return '获取失败';
  if (attachment.status === 'remote') return '尚未下载';
  return '已保存到本机';
}

export function SocialMessageAttachments({ attachments, onPreview }: {
  attachments: SocialAttachment[];
  onPreview: (preview: NonNullable<SocialImagePreview>) => void;
}) {
  if (!attachments.length) return null;
  return <div className="social-message-attachments">
    {attachments.map((attachment) => attachment.kind === 'image' ? (
      <div className="social-message-image" key={attachment.id}>
        {attachment.status === 'available' ? <button type="button" onClick={() => onPreview({ name: attachment.name, src: attachment.content_url })} aria-label={`预览${attachment.name}`}>
          <img src={attachment.content_url} alt={attachment.name} loading="lazy" />
        </button> : <div className="social-attachment-unavailable" role="status"><span>图片</span><strong>{attachmentStatus(attachment)}</strong></div>}
        <footer><span title={attachment.name}>{attachment.name}</span><a href={attachment.content_url} download={attachment.name}>下载</a></footer>
      </div>
    ) : (
      <div className="social-message-file" key={attachment.id}>
        <span className="social-file-mark" aria-hidden="true">文件</span>
        <span className="social-file-copy"><strong title={attachment.name}>{attachment.name}</strong><small>{formatSocialAttachmentSize(attachment.size_bytes)} · {attachmentStatus(attachment)}</small></span>
        <a href={attachment.content_url} download={attachment.name}>{attachment.status === 'remote' ? '下载' : attachment.status === 'downloading' ? '等待' : attachment.status === 'failed' ? '重试' : '另存'}</a>
      </div>
    ))}
  </div>;
}

export function SocialPendingAttachments({ attachments, onRemove, onPreview, disabled = false }: {
  attachments: PendingSocialAttachment[];
  onRemove: (id: string) => void;
  onPreview: (preview: NonNullable<SocialImagePreview>) => void;
  disabled?: boolean;
}) {
  if (!attachments.length) return null;
  return <div className="social-pending-attachments" aria-label="待发送附件">
    {attachments.map((attachment) => <div className={`social-pending-attachment ${attachment.kind}`} key={attachment.id}>
      {attachment.kind === 'image' ? <button type="button" className="social-pending-preview" onClick={() => onPreview({ name: attachment.file.name, src: attachment.previewUrl })} aria-label={`预览${attachment.file.name}`}>
        <img src={attachment.previewUrl} alt={attachment.file.name} />
      </button> : <span className="social-file-mark" aria-hidden="true">文件</span>}
      <span className="social-file-copy"><strong title={attachment.file.name}>{attachment.file.name}</strong><small>{formatSocialAttachmentSize(attachment.file.size)}</small></span>
      <button type="button" className="social-remove-attachment" onClick={() => onRemove(attachment.id)} aria-label={`移除${attachment.file.name}`} disabled={disabled}>×</button>
    </div>)}
  </div>;
}

export function SocialImagePreviewDialog({ preview, onClose }: { preview: SocialImagePreview; onClose: () => void }) {
  useEffect(() => {
    if (!preview) return;
    const keydown = (event: KeyboardEvent) => { if (event.key === 'Escape') onClose(); };
    window.addEventListener('keydown', keydown);
    return () => window.removeEventListener('keydown', keydown);
  }, [onClose, preview]);
  if (!preview) return null;
  return <div className="social-image-preview-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) onClose(); }}>
    <section className="social-image-preview-dialog" role="dialog" aria-modal="true" aria-label={preview.name || '图片预览'}>
      <header><strong>{preview.name || '图片预览'}</strong><button type="button" onClick={onClose} aria-label="关闭图片预览">×</button></header>
      <img src={preview.src} alt={preview.name || '图片预览'} />
    </section>
  </div>;
}
