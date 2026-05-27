import { useEffect, useMemo, useState } from 'react';
import type { TeamConfig, WorkspaceOption } from '../types/events';

type Props = {
  open: boolean;
  workspaceOptions: WorkspaceOption[];
  defaultWorkspacePath: string;
  teams: TeamConfig[];
  defaultTeamId: string;
  onCancel: () => void;
  onCreate: (workspacePath: string, teamId: string, title: string) => void;
  onPickDirectory: (initialPath: string) => Promise<string | null>;
};

function pathLabel(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts.at(-1) || path;
}

export function NewConversationDialog({ open, workspaceOptions, defaultWorkspacePath, teams, defaultTeamId, onCancel, onCreate, onPickDirectory }: Props) {
  const [teamName, setTeamName] = useState('');
  const [workspacePath, setWorkspacePath] = useState(defaultWorkspacePath);
  const [teamId, setTeamId] = useState(defaultTeamId);
  const [picking, setPicking] = useState(false);
  const [pickError, setPickError] = useState<string | null>(null);

  useEffect(() => {
    if (open) {
      setTeamName('');
      setWorkspacePath(defaultWorkspacePath);
      setTeamId(defaultTeamId || teams[0]?.id || '');
      setPickError(null);
      setPicking(false);
    }
  }, [defaultTeamId, defaultWorkspacePath, open, teams]);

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
  const selectedTeamName = teamName.trim();
  const selectedTeamId = teamId.trim() || defaultTeamId || teams[0]?.id || '';
  const canCreate = selectedPath.length > 0 && selectedTeamId.length > 0;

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
            onCreate(selectedPath, selectedTeamId, selectedTeamName);
          }
        }}
      >
        <div className="dialog-header">
          <h2 id="new-conversation-title">创建团队</h2>
          <button className="dialog-close" type="button" onClick={onCancel} aria-label="关闭">
            ×
          </button>
        </div>
        <div className="dialog-body">
          <section className="project-section">
            <label htmlFor="conversation-title">团队名称</label>
            <input
              id="conversation-title"
              value={teamName}
              onChange={(event) => setTeamName(event.target.value)}
              placeholder="例如：AI 产品开发团队"
              maxLength={80}
              autoFocus
            />
          </section>
          <section className="project-section">
            <label htmlFor="conversation-team">团队模版</label>
            <select
              id="conversation-team"
              value={selectedTeamId}
              onChange={(event) => setTeamId(event.target.value)}
            >
              {teams.map((team) => (
                <option key={team.id} value={team.id}>{team.name}</option>
              ))}
            </select>
          </section>
          <section className="project-section">
            <label htmlFor="workspace-path">项目路径</label>
            <div className="workspace-picker">
              <input
                id="workspace-path"
                value={workspacePath}
                onChange={(event) => setWorkspacePath(event.target.value)}
                placeholder="/Users/name/Projects/example"
                spellCheck={false}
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
            创建团队
          </button>
        </div>
      </form>
    </div>
  );
}
