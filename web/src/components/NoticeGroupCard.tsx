import type { TimelineItem } from '../types/events';

type NoticeItem = Extract<TimelineItem, { kind: 'notice' }>;

function channelLabel(channel: string) {
  switch (channel) {
    case 'group': return '群聊通知';
    case 'company': return '公司通讯';
    case 'social_group': return '在线群聊通知';
    case 'schedule': return '定时通知';
    default: return '员工通知';
  }
}

function noticeTime(createdAt?: string) {
  if (!createdAt) return '';
  const date = new Date(createdAt);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false });
}

function statusLabel(status?: string) {
  switch (status) {
    case 'delivered': return '已送达';
    case 'failed': return '投递失败';
    case 'pending': return '待处理';
    case 'read': return '已读';
    default: return status || '';
  }
}

export function NoticeGroupCard({ notices }: { notices: NoticeItem[] }) {
  const orderedNotices = [...notices].sort((left, right) => (left.sequence ?? 0) - (right.sequence ?? 0));
  const names = [...new Set(orderedNotices.map((notice) => notice.senderName?.trim()).filter(Boolean))] as string[];
  const label = channelLabel(orderedNotices[0]?.channel || '');
  const title = orderedNotices.length === 1
    ? `${names[0] || '系统'}${orderedNotices[0]?.title ? ` ${orderedNotices[0].title}` : ''}`
    : `${orderedNotices.length} 条${label}`;
  return (
    <details className="notice-group-card">
      <summary>
        <span>{title}</span>
        {orderedNotices.length > 1 && names.length > 0 && <em>{names.slice(0, 3).join('、')}{names.length > 3 ? ` 等 ${names.length} 人` : ''}</em>}
      </summary>
      <div className="notice-group-list">
        {orderedNotices.map((notice) => (
          <article key={notice.id}>
            <header>
              <strong>{notice.senderName || '系统'}</strong>
              <span>
                {notice.status && <small>{statusLabel(notice.status)}</small>}
                <time dateTime={notice.createdAt}>{noticeTime(notice.createdAt)}</time>
              </span>
            </header>
            <div>{notice.title}</div>
            {notice.summary && <p>{notice.summary}</p>}
          </article>
        ))}
      </div>
    </details>
  );
}
