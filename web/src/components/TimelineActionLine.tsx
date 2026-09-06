import type { TimelineItem } from '../types/events';
import type { TimelineActionBatch as TimelineActionBatchModel, TimelineActionGroup, TimelineActionItem } from './chatTimelineGrouping';
import { MarkdownContent } from './MarkdownContent';
import { diffSyntaxTokens, renderUnifiedDiff } from './TeamHome.helpers';

type ToolItem = Extract<TimelineItem, { kind: 'tool' }>;
type FileItem = Extract<TimelineItem, { kind: 'file' }>;

function compact(value: unknown, limit = 72) {
  const text = String(value ?? '').replace(/\s+/g, ' ').trim();
  return text.length > limit ? `${text.slice(0, limit)}…` : text;
}

function primaryToolValue(item: ToolItem) {
  return compact(
    item.arguments.command
      ?? item.arguments.path
      ?? item.arguments.file_path
      ?? item.arguments.query
      ?? item.arguments.pattern
      ?? item.arguments.url
      ?? '',
  );
}

function toolDisplayName(item: ToolItem) {
  return compact(item.displayName || item.name);
}

function webTarget(item: ToolItem) {
  const raw = compact(item.arguments.url ?? '');
  if (!raw) return '';
  try {
    const url = new URL(raw);
    return compact(`${url.hostname}${url.pathname === '/' ? '' : url.pathname}`);
  } catch {
    return raw;
  }
}

function semanticToolTitle(tools: ToolItem[]) {
  const first = tools[0];
  if (!first) return '运行了工具';
  const running = tools.some((item) => item.status === 'running');
  const cancelled = tools.some((item) => item.status === 'cancelled');
  if (cancelled) {
    const title = `${toolDisplayName(first)}已中断`;
    return tools.length > 1 ? `${title} ${tools.length} 次` : title;
  }
  const primary = primaryToolValue(first);
  if (first.name === 'read') {
    if (tools.length > 1) return `${running ? '正在读取' : '读取了'} ${tools.length} 个文件`;
    return `${running ? '正在读取' : '读取了'}${primary ? ` ${primary}` : '文件'}`;
  }
  if (first.name === 'glob') {
    if (tools.length > 1) return `${running ? '正在查找' : '查找了'} ${tools.length} 次文件`;
    return `${running ? '正在查找文件' : '查找了文件'}${primary ? `：${primary}` : ''}`;
  }
  if (first.name === 'grep') {
    if (tools.length > 1) return `${running ? '正在搜索' : '搜索了'} ${tools.length} 次内容`;
    return `${running ? '正在搜索内容' : '搜索了内容'}${primary ? `：${primary}` : ''}`;
  }
  if (first.name === 'web_search') {
    if (tools.length > 1) return `${running ? '正在搜索' : '搜索了'} ${tools.length} 次网页`;
    return `${running ? '正在搜索网页' : '搜索了网页'}${primary ? `：${primary}` : ''}`;
  }
  if (first.name === 'web_fetch') {
    if (tools.length > 1) return `${running ? '正在读取' : '读取了'} ${tools.length} 个网页`;
    const target = webTarget(first);
    return `${running ? '正在读取网页' : '读取了网页'}${target ? `：${target}` : ''}`;
  }
  const label = toolDisplayName(first);
  const unknown = !first.displayName || first.groupId === 'other';
  const title = unknown
    ? `${running ? '正在运行' : '已运行'} ${label}`
    : running ? `正在${label}` : `已${label}`;
  return tools.length > 1 ? `${title} ${tools.length} 次` : title;
}

function actionTitle(action: TimelineActionGroup) {
  if (action.kind === 'file') {
    return `编辑了 ${action.items.length} 个文件`;
  }
  if (action.kind === 'outbound') {
    const messages = action.items.filter((item) => item.kind === 'process-message');
    const target = messages.length === 1 ? messages[0]?.targetName : '';
    return messages.length === 1
      ? `给${target || '对方'}发送了消息`
      : `发送了 ${messages.length} 条消息`;
  }
  if (action.kind === 'permission') {
    const item = action.items[action.items.length - 1];
    if (item?.kind !== 'permission') return '等待访问授权';
    if (item.status === 'approved') return '已获得访问授权';
    if (item.status === 'rejected') return '访问授权已拒绝';
    return '等待访问授权';
  }
  if (action.kind === 'review') {
    const running = action.items.some((item) => item.kind === 'self-review' && item.status === 'running');
    return running ? '正在进行自我检查' : '完成了自我检查';
  }
  if (action.kind === 'status' || action.kind === 'error') {
    const status = action.items.find((item) => item.kind === 'status');
    if (status?.kind === 'status') return status.text;
    const tool = action.items.find((item) => item.kind === 'tool');
    if (tool?.kind === 'tool') return `${toolDisplayName(tool)}${tool.status === 'cancelled' ? '已中断' : '失败'}`;
    return action.kind === 'error' ? '执行失败' : '运行状态已更新';
  }
  const tools = action.items.filter((item): item is ToolItem => item.kind === 'tool');
  if (action.kind === 'command') {
    const first = tools[0];
    const primary = first ? primaryToolValue(first) || toolDisplayName(first) : '';
    const running = tools.some((item) => item.status === 'running');
    const suffix = tools.length > 1 ? ` 等 ${tools.length} 个命令` : '';
    if (tools.some((item) => item.status === 'cancelled')) {
      return `${first ? toolDisplayName(first) : '命令'}已中断${suffix}`;
    }
    return `${running ? '正在运行' : '已运行'} ${primary}${suffix}`.trim();
  }
  return semanticToolTitle(tools);
}

function actionIcon(kind: TimelineActionGroup['kind']) {
  if (kind === 'file') return '✎';
  if (kind === 'outbound') return '↗';
  if (kind === 'permission') return '◇';
  if (kind === 'review') return '✓';
  if (kind === 'error') return '!';
  if (kind === 'status') return '·';
  return '⌘';
}

function actionItemIsActive(item: TimelineActionItem) {
  if (item.kind === 'tool') return item.status === 'running';
  if (item.kind === 'permission') return item.status === 'waiting';
  if (item.kind === 'self-review') return item.status === 'running';
  return false;
}

// currentTimelineAction 严格选择事件顺序中的最后一个活动调用。
// 即使批次中存在多个并行调用，主时间线也只展示这一项。
function currentTimelineAction(batch: TimelineActionBatchModel): TimelineActionGroup | undefined {
  for (let actionIndex = batch.actions.length - 1; actionIndex >= 0; actionIndex -= 1) {
    const action = batch.actions[actionIndex];
    for (let itemIndex = action.items.length - 1; itemIndex >= 0; itemIndex -= 1) {
      const item = action.items[itemIndex];
      if (actionItemIsActive(item)) {
        return {
          ...action,
          id: `${action.id}-current-${item.id}`,
          items: [item],
        };
      }
    }
  }
  return undefined;
}

function latestTimelineAction(batch: TimelineActionBatchModel): TimelineActionGroup | undefined {
  for (let actionIndex = batch.actions.length - 1; actionIndex >= 0; actionIndex -= 1) {
    const action = batch.actions[actionIndex];
    const item = action.items[action.items.length - 1];
    if (item) {
      return {
        ...action,
        id: `${action.id}-latest-${item.id}`,
        items: [item],
      };
    }
  }
  return undefined;
}

function mergedBatchActions(batch: TimelineActionBatchModel) {
  const merged: TimelineActionGroup[] = [];
  const indexes = new Map<string, number>();
  for (const action of batch.actions) {
    const mergeKey = `${action.kind}:${action.groupKey}`;
    const existingIndex = indexes.get(mergeKey);
    if (existingIndex === undefined) {
      indexes.set(mergeKey, merged.length);
      merged.push({ ...action, items: [...action.items] });
      continue;
    }
    merged[existingIndex].items.push(...action.items);
  }
  return merged;
}

function timelineActionBatchTitle(batch: TimelineActionBatchModel, latestOnly = false) {
  const current = currentTimelineAction(batch);
  if (current) return actionTitle(current);
  if (latestOnly) {
    const latest = latestTimelineAction(batch);
    if (latest) return actionTitle(latest);
  }
  return compact(mergedBatchActions(batch).map(actionTitle).join('、'), 140) || '已完成工具调用';
}

function timelineActionBatchIcon(batch: TimelineActionBatchModel, latestOnly = false) {
  const current = currentTimelineAction(batch);
  if (current) return actionIcon(current.kind);
  if (latestOnly) {
    const latest = latestTimelineAction(batch);
    if (latest) return actionIcon(latest.kind);
  }
  const kinds = new Set(batch.actions.map((action) => action.kind));
  return kinds.size === 1 && batch.actions[0] ? actionIcon(batch.actions[0].kind) : '⌘';
}

function diffStats(diff?: string) {
  if (!diff) return { added: 0, removed: 0 };
  return diff.split('\n').reduce((stats, line) => {
    if (line.startsWith('+') && !line.startsWith('+++')) stats.added += 1;
    if (line.startsWith('-') && !line.startsWith('---')) stats.removed += 1;
    return stats;
  }, { added: 0, removed: 0 });
}

function ToolDetail({ item }: { item: ToolItem }) {
  const internalKeys = new Set(['toolCallId', 'tool_call_id', 'runId', 'run_id', 'conversationId', 'conversation_id', 'agentId', 'agent_id']);
  const entries = Object.entries(item.arguments).filter(([key, value]) => !internalKeys.has(key) && value !== '' && value !== undefined && value !== null);
  const displayName = toolDisplayName(item);
  return (
    <div className="timeline-action-detail-item">
      <div className="timeline-action-detail-heading">{displayName}</div>
      {entries.length > 0 && (
        <dl className="timeline-action-arguments">
          {entries.map(([key, value]) => (
            <div key={key}>
              <dt>{key}</dt>
              <dd>{typeof value === 'object' ? JSON.stringify(value, null, 2) : String(value)}</dd>
            </div>
          ))}
        </dl>
      )}
      {item.resultSummary && <pre className="timeline-action-result">{item.resultSummary}</pre>}
      {item.previewImageUrl && <img alt={`${displayName}结果预览`} className="timeline-action-image" src={item.previewImageUrl} />}
    </div>
  );
}

export function TimelineFileDetail({ item }: { item: FileItem }) {
  const stats = diffStats(item.diff);
  const renderedDiff = renderUnifiedDiff(item.diff);
  return (
    <div className="timeline-action-detail-item">
      <div className="timeline-file-heading">
        <code>{item.path}</code>
        {(stats.added > 0 || stats.removed > 0) && <span><b>+{stats.added}</b> <i>-{stats.removed}</i></span>}
      </div>
      {item.summary && <div>{item.summary}</div>}
      {item.diff && (
        <div className="timeline-action-diff" role="table" aria-label={`${item.path} 代码差异`}>
          {renderedDiff.map((row, index) => {
            if (row.kind === 'gap') {
              return (
                <div className="timeline-diff-gap" role="row" key={`${item.id}-gap-${index}`}>
                  <span aria-hidden="true" />
                  <span>{row.count} 行未修改</span>
                </div>
              );
            }
            const tokens = diffSyntaxTokens(row.content, item.path);
            return (
              <div
                className={`timeline-diff-row timeline-diff-${row.change}`}
                role="row"
                aria-label={`${row.change === 'add' ? '新增' : row.change === 'del' ? '删除' : '未修改'}，旧行 ${row.oldLineNumber ?? '无'}，新行 ${row.newLineNumber ?? '无'}`}
                key={`${item.id}-diff-${index}`}
              >
                <span className="timeline-diff-old-line" role="cell">{row.oldLineNumber ?? ''}</span>
                <span className="timeline-diff-new-line" role="cell">{row.newLineNumber ?? ''}</span>
                <span className="timeline-diff-marker" aria-hidden="true">{row.change === 'add' ? '+' : row.change === 'del' ? '−' : ' '}</span>
                <code role="cell">
                  {tokens.map((token, tokenIndex) => (
                    <span className={`timeline-diff-token timeline-diff-token-${token.kind}`} key={`${item.id}-token-${index}-${tokenIndex}`}>{token.text || ' '}</span>
                  ))}
                </code>
              </div>
            );
          })}
          {renderedDiff.length === 0 && <div className="timeline-diff-empty">没有可渲染的代码差异</div>}
        </div>
      )}
    </div>
  );
}

function ActionItemDetail({ item }: { item: TimelineActionItem }) {
  if (item.kind === 'tool') return <ToolDetail item={item} />;
  if (item.kind === 'file') return <TimelineFileDetail item={item} />;
  if (item.kind === 'process-message') {
    return (
      <div className="timeline-action-detail-item">
        <div className="timeline-action-detail-heading">{[item.channel, item.targetName].filter(Boolean).join(' · ')}</div>
        <MarkdownContent>{item.content || item.summary}</MarkdownContent>
      </div>
    );
  }
  if (item.kind === 'permission') {
    return (
      <div className="timeline-action-detail-item">
        <div className="timeline-action-detail-heading">{item.toolDisplayName || item.toolName}</div>
        {item.reason && <div>{item.reason}</div>}
      </div>
    );
  }
  if (item.kind === 'self-review') {
    return <div className="timeline-action-detail-item"><MarkdownContent>{item.content}</MarkdownContent></div>;
  }
  if (item.kind === 'context-compression') {
    return <div className="timeline-action-detail-item">{item.summary || '上下文压缩失败'}</div>;
  }
  if (item.kind === 'run-boundary') {
    return null;
  }
  return <div className="timeline-action-detail-item">{item.text}</div>;
}

function ActionDetails({ actions }: { actions: TimelineActionGroup[] }) {
  return (
    <div className="timeline-action-details">
      {actions.flatMap((action) => action.items).map((item) => (
        <ActionItemDetail item={item} key={item.id} />
      ))}
    </div>
  );
}

export function TimelineActionLine({ action, onBeforeLayoutChange }: { action: TimelineActionGroup; onBeforeLayoutChange?: () => void }) {
  const failed = action.kind === 'error';
  return (
    <details className={`timeline-action ${failed ? 'error' : ''}`} onToggle={onBeforeLayoutChange}>
      <summary>
        <span aria-hidden="true" className="timeline-action-icon">{actionIcon(action.kind)}</span>
        <span>{actionTitle(action)}</span>
      </summary>
      <ActionDetails actions={[action]} />
    </details>
  );
}

export function TimelineActionBatch({
  batch,
  latestOnlyTitle = false,
  onBeforeLayoutChange,
}: {
  batch: TimelineActionBatchModel;
  latestOnlyTitle?: boolean;
  onBeforeLayoutChange?: () => void;
}) {
  const failed = !currentTimelineAction(batch) && batch.actions.some((action) => action.kind === 'error');
  return (
    <details className={`timeline-action timeline-action-batch ${failed ? 'error' : ''}`} onToggle={onBeforeLayoutChange}>
      <summary>
        <span aria-hidden="true" className="timeline-action-icon">{timelineActionBatchIcon(batch, latestOnlyTitle)}</span>
        <span>{timelineActionBatchTitle(batch, latestOnlyTitle)}</span>
      </summary>
      <div className="timeline-action-batch-items">
        {batch.actions.map((action) => (
          <TimelineActionLine action={action} key={action.id} onBeforeLayoutChange={onBeforeLayoutChange} />
        ))}
      </div>
    </details>
  );
}
