import { useEffect, useMemo, useState } from 'react';
import type { PermissionGrantScope, PermissionRecord, PermissionResource } from '../types/events';

type Props = {
  open: boolean;
  pendingCount: number;
  pending: PermissionRecord[];
  handled: PermissionRecord[];
  loading: boolean;
  onClose: () => void;
  onRefresh: () => Promise<void>;
  onApprove: (permissionId: string, scope: PermissionGrantScope) => Promise<void>;
  onReject: (permissionId: string) => Promise<void>;
};

function permissionStatusLabel(status: PermissionRecord['status']) {
  switch (status) {
    case 'approved': return '已允许';
    case 'rejected': return '已拒绝';
    case 'cancelled': return '已失效';
    default: return '待审批';
  }
}

function permissionTime(value?: string) {
  if (!value) return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleString('zh-CN', { hour12: false });
}

function permissionSource(record: PermissionRecord) {
  const name = record.context.agentName || '未知员工';
  const title = record.context.employeeTitle || '';
  const team = record.context.teamName || record.context.conversationTitle || '未命名团队';
  return { name, title, team };
}

function permissionArguments(record: PermissionRecord) {
  const entries = Object.entries(record.request.toolCall.arguments || {});
  if (entries.length === 0) return '';
  return JSON.stringify(record.request.toolCall.arguments, null, 2);
}

function permissionResourceLabel(resource: PermissionResource) {
  if (resource.kind === 'filesystem') {
    const operation = resource.access === 'write' ? '写入' : '读取';
    return `${operation}${resource.recursive ? '目录' : '路径'}：${resource.path || '未知路径'}`;
  }
  if (resource.kind === 'network') return `访问网络：${resource.domain || '未知域名'}`;
  return `执行工具：${resource.tool || '未知工具'}`;
}

function PermissionCard({
  record,
  busy,
  onApprove,
  onReject,
}: {
  record: PermissionRecord;
  busy: boolean;
  onApprove?: (scope: PermissionGrantScope) => void;
  onReject?: () => void;
}) {
  const source = permissionSource(record);
  const argumentsText = permissionArguments(record);
  const handled = record.status !== 'pending';
  return (
    <article className={`approval-record status-${record.status}`}>
      <header>
        <div>
          <strong>{record.request.toolCall.name}</strong>
          <span>{record.request.toolSpec.description || '此工具需要审批后才能执行。'}</span>
        </div>
        <em>{permissionStatusLabel(record.status)}</em>
      </header>
      <dl>
        <div><dt>申请人</dt><dd>{source.name}{source.title ? ` · ${source.title}` : ''}</dd></div>
        <div><dt>团队</dt><dd>{source.team}</dd></div>
        {record.context.projectName && <div><dt>项目</dt><dd>{record.context.projectName}</dd></div>}
        <div><dt>申请时间</dt><dd>{permissionTime(record.request.createdAt)}</dd></div>
        {handled && <div><dt>处理时间</dt><dd>{permissionTime(record.resolvedAt)}</dd></div>}
        {record.reason && <div><dt>处理说明</dt><dd>{record.reason}</dd></div>}
        {record.grantedScope && <div><dt>授权范围</dt><dd>{record.grantedScope === 'run' ? '当前 Run' : '仅本次'}</dd></div>}
      </dl>
      {record.request.justification && <p className="approval-justification">申请说明：{record.request.justification}</p>}
      {Boolean(record.request.resources?.length) && (
        <div className="approval-resource-group">
          <strong>申请权限</strong>
          <ul className="approval-resources">
            {record.request.resources?.map((resource, index) => <li key={`${resource.kind}-${index}`}>{permissionResourceLabel(resource)}</li>)}
          </ul>
        </div>
      )}
      {argumentsText && (
        <details>
          <summary>查看工具参数</summary>
          <pre>{argumentsText}</pre>
        </details>
      )}
      {!handled && (
        <footer>
          <button type="button" className="approval-reject" onClick={onReject} disabled={busy}>拒绝</button>
          <button type="button" className="approval-approve" onClick={() => onApprove?.('once')} disabled={busy}>
            {busy ? '处理中…' : '仅本次允许'}
          </button>
          <button type="button" className="approval-approve approval-approve-run" onClick={() => onApprove?.('run')} disabled={busy}>
            当前 Run 允许
          </button>
        </footer>
      )}
    </article>
  );
}

export function ApprovalCenter({ open, pendingCount, pending, handled, loading, onClose, onRefresh, onApprove, onReject }: Props) {
  const [tab, setTab] = useState<'pending' | 'handled'>('pending');
  const [busyId, setBusyId] = useState('');
  const items = useMemo(() => tab === 'pending' ? pending : handled, [handled, pending, tab]);

  useEffect(() => {
    if (!open) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && !busyId) onClose();
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [busyId, onClose, open]);

  if (!open) return null;

  async function resolve(record: PermissionRecord, action: 'approve' | 'reject', scope: PermissionGrantScope = 'once') {
    setBusyId(record.request.id);
    try {
      if (action === 'approve') await onApprove(record.request.id, scope);
      else await onReject(record.request.id);
    } finally {
      setBusyId('');
    }
  }

  return (
    <div
      className="approval-center-backdrop"
      role="presentation"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget && !busyId) onClose();
      }}
    >
      <aside className="approval-center" aria-label="审批中心" aria-modal="true" role="dialog">
        <header className="approval-center-header">
          <div>
            <h2>审批中心</h2>
            <span>{pendingCount > 0 ? `${pendingCount} 项等待处理` : '当前没有待审批申请'}</span>
          </div>
          <div>
            <button type="button" onClick={() => onRefresh()} disabled={loading || Boolean(busyId)}>刷新</button>
            <button type="button" aria-label="关闭审批中心" onClick={onClose} disabled={Boolean(busyId)}>×</button>
          </div>
        </header>
        <nav className="approval-center-tabs" aria-label="审批记录分类">
          <button type="button" className={tab === 'pending' ? 'active' : ''} onClick={() => setTab('pending')}>
            待审批 <span>{pendingCount}</span>
          </button>
          <button type="button" className={tab === 'handled' ? 'active' : ''} onClick={() => setTab('handled')}>已处理</button>
        </nav>
        <section className="approval-center-list" aria-live="polite">
          {loading && items.length === 0 && <p className="approval-center-empty">正在读取审批记录…</p>}
          {!loading && items.length === 0 && (
            <p className="approval-center-empty">{tab === 'pending' ? '暂时没有需要处理的权限申请。' : '还没有已处理记录。'}</p>
          )}
          {items.map((record) => (
            <PermissionCard
              key={record.request.id}
              record={record}
              busy={busyId === record.request.id}
              onApprove={(scope) => resolve(record, 'approve', scope)}
              onReject={() => resolve(record, 'reject')}
            />
          ))}
        </section>
      </aside>
    </div>
  );
}
