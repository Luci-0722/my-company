import { useEffect, useMemo, useState } from 'react';
import type { ConversationCreationMode } from '../api/client';
import type { TeamConfig, WorkspaceOption } from '../types/events';
import { teamUserVisible } from './settings/settingsHelpers';

type Props = {
  open: boolean;
  workspaceOptions: WorkspaceOption[];
  defaultWorkspacePath: string;
  defaultTeamName: string;
  teams: TeamConfig[];
  defaultTeamTemplateId: string;
  onCancel: () => void;
  onCreate: (workspacePath: string, creationMode: ConversationCreationMode, teamTemplateId: string, title: string) => void;
  onPickDirectory: (initialPath: string) => Promise<string | null>;
};

function pathLabel(path: string): string {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts.at(-1) || path;
}

export function NewConversationDialog({ open, workspaceOptions, defaultWorkspacePath, defaultTeamName, teams, defaultTeamTemplateId, onCancel, onCreate, onPickDirectory }: Props) {
  const [teamName, setTeamName] = useState(defaultTeamName);
  const [creationMode, setCreationMode] = useState<ConversationCreationMode>('empty');
  const [workspacePath, setWorkspacePath] = useState(defaultWorkspacePath);
  const [teamTemplateId, setTeamTemplateId] = useState(defaultTeamTemplateId);
  const [picking, setPicking] = useState(false);
  const [pickError, setPickError] = useState<string | null>(null);

  useEffect(() => {
    if (open) {
      setTeamName(defaultTeamName);
      setCreationMode('empty');
      setWorkspacePath(defaultWorkspacePath);
      const availableTeams = teams.filter(teamUserVisible);
      const initialTeamTemplateId = availableTeams.some((team) => team.id === defaultTeamTemplateId) ? defaultTeamTemplateId : availableTeams[0]?.id || '';
      setTeamTemplateId(initialTeamTemplateId);
      setPickError(null);
      setPicking(false);
    }
  }, [defaultTeamName, defaultTeamTemplateId, defaultWorkspacePath, open, teams]);

  const availableTeams = useMemo(() => teams.filter(teamUserVisible), [teams]);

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
  const defaultAvailableTeamTemplateId = availableTeams.some((team) => team.id === defaultTeamTemplateId) ? defaultTeamTemplateId : availableTeams[0]?.id || '';
  const selectedTeamTemplateId = availableTeams.some((team) => team.id === teamTemplateId.trim()) ? teamTemplateId.trim() : defaultAvailableTeamTemplateId;
  const canCreate = selectedPath.length > 0 && (creationMode === 'empty' || selectedTeamTemplateId.length > 0);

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
    <div className="modal-backdrop new-conversation-backdrop" role="presentation" onMouseDown={onCancel}>
      <form
        className="new-conversation-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="new-conversation-title"
        onMouseDown={(event) => event.stopPropagation()}
        onSubmit={(event) => {
          event.preventDefault();
          if (canCreate) {
            onCreate(selectedPath, creationMode, selectedTeamTemplateId, selectedTeamName);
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
              placeholder="例如：团队4"
              maxLength={80}
              autoFocus
            />
          </section>
          <section className="project-section">
            <div className="section-title">创建方式</div>
            <div className="conversation-creation-modes" role="radiogroup" aria-label="团队创建方式">
              <label className={creationMode === 'empty' ? 'active' : ''}>
                <input type="radio" name="conversation-creation-mode" checked={creationMode === 'empty'} onChange={() => setCreationMode('empty')} />
                <span><strong>自由组建</strong><em>自动创建负责人，再由负责人自由招聘</em></span>
              </label>
              <label className={creationMode === 'template' ? 'active' : ''}>
                <input type="radio" name="conversation-creation-mode" checked={creationMode === 'template'} onChange={() => setCreationMode('template')} />
                <span><strong>从模版创建</strong><em>按现有团队配置直接组建成员</em></span>
              </label>
            </div>
          </section>
          {creationMode === 'template' && (
            <section className="project-section">
              <label htmlFor="conversation-team">团队模版</label>
              <select
                id="conversation-team"
                value={selectedTeamTemplateId}
                onChange={(event) => setTeamTemplateId(event.target.value)}
                disabled={availableTeams.length === 0}
              >
                {availableTeams.map((team) => (
                  <option key={team.id} value={team.id}>{team.name}</option>
                ))}
                {availableTeams.length === 0 && <option value="">暂无可用团队模版</option>}
              </select>
            </section>
          )}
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
