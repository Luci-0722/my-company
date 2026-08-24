import { useState } from 'react';

import type { TimelineFileItem, TimelineFileSummary as TimelineFileSummaryModel } from './chatTimelineGrouping';

type FileSummaryRow = {
  path: string;
  added: number;
  removed: number;
};

export type TimelineFileChangeSelection = {
  summaryId: string;
  runId: string;
  files: TimelineFileItem[];
  selectedPath: string;
};

function diffStats(diff?: string) {
  if (!diff) return { added: 0, removed: 0 };
  return diff.split('\n').reduce((stats, line) => {
    if (line.startsWith('+') && !line.startsWith('+++')) stats.added += 1;
    if (line.startsWith('-') && !line.startsWith('---')) stats.removed += 1;
    return stats;
  }, { added: 0, removed: 0 });
}

function summarizeFiles(files: TimelineFileItem[]) {
  const rows: FileSummaryRow[] = [];
  const rowsByPath = new Map<string, FileSummaryRow>();
  for (const file of files) {
    const stats = diffStats(file.diff);
    const existing = rowsByPath.get(file.path);
    if (existing) {
      existing.added += stats.added;
      existing.removed += stats.removed;
      continue;
    }
    const row = { path: file.path, ...stats };
    rowsByPath.set(file.path, row);
    rows.push(row);
  }
  return rows;
}

export function TimelineFileSummaryCard({
  summary,
  onBeforeLayoutChange,
  onOpenFileChange,
}: {
  summary: TimelineFileSummaryModel;
  onBeforeLayoutChange?: () => void;
  onOpenFileChange?: (selection: TimelineFileChangeSelection) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const rows = summarizeFiles(summary.files);
  const visibleRows = expanded ? rows : rows.slice(0, 3);
  const hiddenCount = rows.length - visibleRows.length;
  const totals = rows.reduce((result, row) => ({
    added: result.added + row.added,
    removed: result.removed + row.removed,
  }), { added: 0, removed: 0 });

  return (
    <section aria-label="本轮文件修改" className="timeline-file-summary-card">
      <header>
        <span aria-hidden="true" className="timeline-file-summary-icon">✎</span>
        <div>
          <strong>已编辑 {rows.length} 个文件</strong>
          {(totals.added > 0 || totals.removed > 0) && (
            <span className="timeline-file-summary-total">
              <b>+{totals.added}</b>
              <i>-{totals.removed}</i>
            </span>
          )}
        </div>
      </header>
      <div className="timeline-file-summary-list">
        {visibleRows.map((row) => (
          <button
            aria-label={`查看 ${row.path} 的变更`}
            className="timeline-file-summary-row"
            key={row.path}
            onClick={() => {
              onBeforeLayoutChange?.();
              onOpenFileChange?.({
                summaryId: summary.id,
                runId: summary.runId,
                files: summary.files,
                selectedPath: row.path,
              });
            }}
            type="button"
          >
            <code>{row.path}</code>
            {(row.added > 0 || row.removed > 0) && (
              <span>
                <b>+{row.added}</b>
                <i>-{row.removed}</i>
              </span>
            )}
          </button>
        ))}
      </div>
      {rows.length > 3 && (
        <button
          aria-expanded={expanded}
          className="timeline-file-summary-toggle"
          onClick={() => {
            onBeforeLayoutChange?.();
            setExpanded((current) => !current);
          }}
          type="button"
        >
          {expanded ? '收起文件列表' : `再显示 ${hiddenCount} 个文件`}
          <span aria-hidden="true">⌄</span>
        </button>
      )}
    </section>
  );
}
