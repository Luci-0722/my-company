import { useEffect, useState } from 'react';
import { loadAgentSettings, updateConversationTeam } from '../api/client';
import type { AgentConfig, Conversation, TeamAgentConfig } from '../types/events';

type Props = {
  conversation: Conversation | null;
};

function agentName(type: string, agents: AgentConfig[]) {
  return agents.find((a) => a.id === type)?.name || type;
}

function availableAgents(agentTypes: TeamAgentConfig[], agents: AgentConfig[]) {
  return agents.filter((a) => a.enabled && !agentTypes.some((t) => t.type === a.id));
}

export function PositionsTab({ conversation }: Props) {
  const [agentTypes, setAgentTypes] = useState<TeamAgentConfig[]>([]);
  const [allAgents, setAllAgents] = useState<AgentConfig[]>([]);
  const [dirty, setDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [adding, setAdding] = useState(false);
  const [addType, setAddType] = useState('');
  const [addMaxCount, setAddMaxCount] = useState(0);
  const [addAutoJoin, setAddAutoJoin] = useState(false);

  useEffect(() => {
    if (!conversation) return;
    setAgentTypes(conversation.team?.agentTypes || []);
    setDirty(false);
  }, [conversation]);

  useEffect(() => {
    let cancelled = false;
    loadAgentSettings()
      .then((settings) => { if (!cancelled) setAllAgents(settings.items); })
      .catch(() => undefined);
    return () => { cancelled = true; };
  }, []);

  function update(index: number, patch: Partial<TeamAgentConfig>) {
    setAgentTypes((current) => current.map((item, i) => i === index ? { ...item, ...patch } : item));
    setDirty(true);
    setError('');
    setMessage('');
  }

  function remove(index: number) {
    const item = agentTypes[index];
    if (!item) return;
    const count = conversation?.participants?.filter((p) => p.type === item.type).length || 0;
    if (count > 0 && !window.confirm(`岗位「${agentName(item.type, allAgents)}」当前有 ${count} 名员工，确定移除后不能再招聘新的。`)) {
      return;
    }
    setAgentTypes((current) => current.filter((_, i) => i !== index));
    setDirty(true);
    setError('');
    setMessage('');
  }

  function confirmAdd() {
    if (!addType) return;
    setAgentTypes((current) => [...current, { type: addType, maxCount: addMaxCount || undefined, autoJoin: addAutoJoin }]);
    setDirty(true);
    setAddType('');
    setAddMaxCount(0);
    setAddAutoJoin(false);
    setAdding(false);
    setError('');
    setMessage('');
  }

  async function save() {
    if (!conversation || saving) return;
    setSaving(true);
    setError('');
    setMessage('');
    try {
      await updateConversationTeam(conversation.id, agentTypes);
      setDirty(false);
      setMessage('岗位配置已保存');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setSaving(false);
    }
  }

  if (!conversation) return null;

  const available = availableAgents(agentTypes, allAgents);

  return (
    <section className="team-panel team-positions-panel">
      <div className="team-positions-header">
        <strong>岗位管理</strong>
        {available.length > 0 && (
          <button type="button" className="secondary-button" onClick={() => setAdding(true)} disabled={adding}>
            添加岗位
          </button>
        )}
      </div>

      {agentTypes.length === 0 && <div className="team-empty-state">这个团队还没有配置岗位。</div>}

      {agentTypes.length > 0 && (
        <div className="team-positions-table">
          <div className="team-positions-row team-positions-head">
            <span>岗位名称</span>
            <span>人数上限</span>
            <span>自动招聘</span>
            <span>操作</span>
          </div>
          {agentTypes.map((item, index) => (
            <div className="team-positions-row" key={item.type}>
              <span className="team-positions-name">{agentName(item.type, allAgents)}</span>
              <span>
                <input
                  type="number"
                  min="0"
                  step="1"
                  value={item.maxCount ?? 0}
                  onChange={(e) => update(index, { maxCount: Math.max(0, Number.parseInt(e.target.value, 10) || 0) || undefined })}
                  aria-label={`${agentName(item.type, allAgents)} 人数上限`}
                />
              </span>
              <span>
                <input
                  type="checkbox"
                  checked={!!item.autoJoin}
                  onChange={(e) => update(index, { autoJoin: e.target.checked })}
                  aria-label={`${agentName(item.type, allAgents)} 自动招聘`}
                />
              </span>
              <span>
                <button type="button" className="secondary-button" onClick={() => remove(index)} disabled={agentTypes.length <= 1}>
                  移除
                </button>
              </span>
            </div>
          ))}
        </div>
      )}

      {adding && (
        <div className="team-positions-add-form">
          <select value={addType} onChange={(e) => setAddType(e.target.value)} aria-label="选择岗位">
            <option value="">选择岗位</option>
            {available.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </select>
          <label>
            <span>人数上限</span>
            <input type="number" min="0" step="1" value={addMaxCount} onChange={(e) => setAddMaxCount(Math.max(0, Number.parseInt(e.target.value, 10) || 0))} />
          </label>
          <label>
            <span>自动招聘</span>
            <input type="checkbox" checked={addAutoJoin} onChange={(e) => setAddAutoJoin(e.target.checked)} />
          </label>
          <button type="button" className="primary-button" onClick={confirmAdd} disabled={!addType}>确认添加</button>
          <button type="button" className="secondary-button" onClick={() => setAdding(false)}>取消</button>
        </div>
      )}

      {error && <div className="team-positions-message error">{error}</div>}
      {message && <div className="team-positions-message success">{message}</div>}

      <div className="team-positions-actions">
        <button type="button" className="primary-button" onClick={save} disabled={!dirty || saving}>
          {saving ? '保存中...' : '保存修改'}
        </button>
      </div>
    </section>
  );
}
