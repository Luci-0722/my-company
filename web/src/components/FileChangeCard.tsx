import type { TimelineItem } from '../types/events';

type Props = {
  item: Extract<TimelineItem, { kind: 'file' }>;
};

function diffStats(diff?: string) {
  if (!diff) {
    return { added: 0, removed: 0 };
  }
  return diff.split('\n').reduce(
    (stats, line) => {
      if (line.startsWith('+') && !line.startsWith('+++')) {
        stats.added += 1;
      }
      if (line.startsWith('-') && !line.startsWith('---')) {
        stats.removed += 1;
      }
      return stats;
    },
    { added: 0, removed: 0 },
  );
}

function diffLineClass(line: string) {
  if (line.startsWith('+') && !line.startsWith('+++')) {
    return 'diff-add';
  }
  if (line.startsWith('-') && !line.startsWith('---')) {
    return 'diff-del';
  }
  if (line.startsWith('@@')) {
    return 'diff-hunk';
  }
  if (line.startsWith('diff --git') || line.startsWith('index ') || line.startsWith('---') || line.startsWith('+++')) {
    return 'diff-meta';
  }
  return 'diff-context';
}

export function FileChangeCard({ item }: Props) {
  const stats = diffStats(item.diff);
  const lines = item.diff?.split('\n') ?? [];

  return (
    <div className="file-card">
      <div className="file-card-header">
        <div>
          <div className="file-card-title">已编辑文件</div>
          <div className="file-path">{item.path}</div>
        </div>
        <div className="diff-stat">
          <span className="diff-added">+{stats.added}</span>
          <span className="diff-removed">-{stats.removed}</span>
        </div>
      </div>
      <div className="file-summary">{item.summary}</div>
      {item.diff && (
        <details className="file-diff-panel" open>
          <summary>查看 diff</summary>
          <div className="diff-view" role="table" aria-label={`${item.path} diff`}>
            {lines.map((line, index) => (
              <div className={`diff-row ${diffLineClass(line)}`} role="row" key={`${index}-${line}`}>
                <span className="diff-line-number" role="cell">{index + 1}</span>
                <code role="cell">{line || ' '}</code>
              </div>
            ))}
          </div>
        </details>
      )}
    </div>
  );
}
