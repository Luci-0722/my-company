import { useEffect, useMemo, useState } from 'react';
import type { WorkspaceOption } from '../types/events';

type Props = {
  open: boolean;
  workspaceOptions: WorkspaceOption[];
  defaultWorkspacePath: string;
  onCancel: () => void;
  onCreate: (workspacePath: string) => void;
  onPickDirectory: (initialPath: string) => Promise<string | null>;
};

function pathLabel(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts.at(-1) || path;
}

export function NewConversationDialog({ open, workspaceOptions, defaultWorkspacePath, onCancel, onCreate, onPickDirectory }: Props) {
  const [workspacePath, setWorkspacePath] = useState(defaultWorkspacePath);
  const [picking, setPicking] = useState(false);
  const [pickError, setPickError] = useState<string | null>(null);

  useEffect(() => {
    if (open) {
      setWorkspacePath(defaultWorkspacePath);
      setPickError(null);
      setPicking(false);
    }
  }, [defaultWorkspacePath, open]);

  const normalizedOptions = useMemo(() => {
    const seen = new Set<string>();
    return workspaceOptions.filter((workspace) => {
      if (!workspace.path || seen.has(workspace.path)) {
        return false;
      }
      seen.add(workspace.path);
      return true;
    });
  }, [workspaceOptions]);

  if (!open) {
    return null;
  }

  const selectedPath = workspacePath.trim();
  const canCreate = selectedPath.length > 0;

  async function chooseDirectory() {
    setPicking(true);
    setPickError(null);
    try {
      const selected = await onPickDirectory(selectedPath || defaultWorkspacePath);
      if (selected) {
        setWorkspacePath(selected);
      }
    } catch (error) {
      setPickError(error instanceof Error ? error.message : String(error));
    } finally {
      setPicking(false);
    }
  }

  return (
    <div className="modal-backdrop" role="presentation" onMouseDown={onCancel}>
      <form
        className="new-conversation-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="new-conversation-title"
        onMouseDown={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          if (canCreate) {
            onCreate(selectedPath);
          }
        }}
      >
        <div className="dialog-header">
          <h2 id="new-conversation-title">新建会话</h2>
          <button className="dialog-close" type="button" onClick={onCancel} aria-label="关闭">
            ×
          </button>
        </div>
        <div className="dialog-body">
          <section className="project-section">
            <label htmlFor="workspace-path">项目路径</label>
            <div className="workspace-picker">
              <input
                id="workspace-path"
                value={workspacePath}
                onChange={(event) => setWorkspacePath(event.target.value)}
                placeholder="/Users/name/Projects/example"
                spellCheck={false}
                autoFocus
              />
              <button className="secondary-button" type="button" onClick={chooseDirectory} disabled={picking}>
                {picking ? '选择中' : '选择目录'}
              </button>
            </div>
            {pickError && <div className="dialog-error">{pickError}</div>}
          </section>
          <section className="project-section">
            <div className="section-title">已有项目</div>
            <div className="project-list">
              {normalizedOptions.map((workspace) => (
                <button
                  className={workspace.path === selectedPath ? 'project-option active' : 'project-option'}
                  key={workspace.path}
                  type="button"
                  onClick={() => setWorkspacePath(workspace.path)}
                >
                  <strong>{pathLabel(workspace.path)}</strong>
                  <span>{workspace.path}</span>
                </button>
              ))}
              {normalizedOptions.length === 0 && <div className="empty-projects">暂无已有项目。</div>}
            </div>
          </section>
        </div>
        <div className="dialog-actions">
          <button className="secondary-button" type="button" onClick={onCancel}>
            取消
          </button>
          <button className="primary-button" type="submit" disabled={!canCreate}>
            创建会话
          </button>
        </div>
      </form>
    </div>
  );
}
