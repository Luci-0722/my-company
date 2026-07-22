import { useEffect, useMemo, useState } from 'react';
import {
  createConversationEmployee,
  listAllModelOptions,
  listSkills,
  listToolOptions,
  loadAgentSettings,
  loadConversationEmployeeDraft,
  loadMcpSettings,
  type CreateConversationEmployeeInput,
} from '../api/client';
import type { AgentConfig, Conversation, ConversationAgent, Employee, EmployeeRuntimeConfig, McpServerSettings, SkillOption, ToolOption } from '../types/events';
import { employeeModelOptionValue } from './EmployeeManagementPanel.helpers';
import { employeeAppearanceValuesForGender } from '../utils/officeAppearance';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';
import { employeeCreationFailureMessage, teamAgentTemplateVisible } from '../utils/teamEmployeeUx';

type Props = {
  open: boolean;
  conversation: Conversation | null;
  onCancel: () => void;
  onCreated: (result: { employee: Employee; participant: ConversationAgent; conversation: Conversation }) => void;
};

type CreationSource = 'template' | 'custom';

const REASONING_OPTIONS = [
  { value: '', label: '使用模型默认值' },
  { value: 'low', label: '低' },
  { value: 'medium', label: '中' },
  { value: 'high', label: '高' },
  { value: 'xhigh', label: '很高' },
];

function emptyRuntimeConfig(): EmployeeRuntimeConfig {
  return { systemPrompt: '', promptSources: [], toolbox: { toolGroups: [], tools: [], disabledTools: [], skills: [], mcpServers: [] }, modelName: '', reasoningEffort: '' };
}

function effectiveNames(configured: string[], available: string[]) {
  return configured.includes('*') ? available : configured;
}

export function CreateEmployeeDialog({ open, conversation, onCancel, onCreated }: Props) {
  const [source, setSource] = useState<CreationSource>('template');
  const [templates, setTemplates] = useState<AgentConfig[]>([]);
  const [templateId, setTemplateId] = useState('');
  const [toolOptions, setToolOptions] = useState<ToolOption[]>([]);
  const [skillOptions, setSkillOptions] = useState<SkillOption[]>([]);
  const [mcpServers, setMcpServers] = useState<McpServerSettings[]>([]);
  const [modelOptions, setModelOptions] = useState<string[]>([]);
  const [name, setName] = useState('');
  const [gender, setGender] = useState<'male' | 'female'>('male');
  const [appearance, setAppearance] = useState('');
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [runtimeConfig, setRuntimeConfig] = useState<EmployeeRuntimeConfig>(emptyRuntimeConfig);
  const [role, setRole] = useState<'team_leader' | 'employee'>('employee');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const conversationId = conversation?.id || '';
  const visibleTemplates = useMemo(() => templates.filter(teamAgentTemplateVisible), [templates]);
  const availableToolNames = useMemo(() => toolOptions.map((item) => item.name), [toolOptions]);
  const availableSkillNames = useMemo(() => skillOptions.map((item) => item.name), [skillOptions]);
  const availableMcpNames = useMemo(() => mcpServers.filter((item) => item.enabled).map((item) => item.name), [mcpServers]);
  const selectedTools = useMemo(() => new Set(effectiveNames(runtimeConfig.toolbox.tools || [], availableToolNames)), [availableToolNames, runtimeConfig.toolbox.tools]);
  const selectedSkills = useMemo(() => new Set(effectiveNames(runtimeConfig.toolbox.skills || [], availableSkillNames)), [availableSkillNames, runtimeConfig.toolbox.skills]);
  const selectedMcpServers = useMemo(() => new Set(effectiveNames(runtimeConfig.toolbox.mcpServers || [], availableMcpNames)), [availableMcpNames, runtimeConfig.toolbox.mcpServers]);
  const appearanceOptions = useMemo(() => employeeAppearanceValuesForGender(role, templateId, gender), [gender, role, templateId]);

  useEffect(() => {
    if (!open || !conversationId) return;
    let cancelled = false;
    setLoading(true);
    setError('');
    Promise.all([loadAgentSettings(), listAllModelOptions(), listToolOptions(), listSkills(conversation?.workspacePath), loadMcpSettings()])
      .then(async ([agentSettings, models, tools, skills, mcp]) => {
        if (cancelled) return;
        const nextTemplates = (agentSettings.items || []).filter(teamAgentTemplateVisible);
        const nextTemplateId = nextTemplates[0]?.id || '';
        setTemplates(agentSettings.items || []);
        setToolOptions(tools || []);
        setSkillOptions((skills || []).filter((item) => !item.disableModelInvocation));
        setMcpServers(mcp.servers || []);
        setModelOptions([...new Set((models || []).map(employeeModelOptionValue).filter(Boolean))]);
        setSource(nextTemplateId ? 'template' : 'custom');
        setTemplateId(nextTemplateId);
        const draft = await loadConversationEmployeeDraft(conversationId, nextTemplateId);
        if (cancelled) return;
        applyDraft(draft, true);
      })
      .catch((caught) => {
        if (!cancelled) setError(employeeCreationFailureMessage(caught, '员工配置暂时无法加载，请稍后再试。'));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => { cancelled = true; };
  }, [conversation?.workspacePath, conversationId, open]);

  function applyDraft(draft: Awaited<ReturnType<typeof loadConversationEmployeeDraft>>, includeConfig: boolean) {
    setName(draft.name);
    setGender(draft.gender);
    setAppearance(draft.appearance);
    setRole(draft.role);
    if (includeConfig) {
      setTitle(draft.title);
      setDescription(draft.description);
      setRuntimeConfig(draft.runtimeConfig);
    }
  }

  async function loadDraft(nextSource: CreationSource, nextTemplateId = templateId, includeConfig = true) {
    if (!conversationId) return;
    setLoading(true);
    setError('');
    try {
      const draft = await loadConversationEmployeeDraft(conversationId, nextSource === 'template' ? nextTemplateId : '');
      applyDraft(draft, includeConfig);
    } catch (caught) {
      setError(employeeCreationFailureMessage(caught, '员工配置暂时无法加载，请稍后再试。'));
    } finally {
      setLoading(false);
    }
  }

  function changeGender(nextGender: 'male' | 'female') {
    setGender(nextGender);
    const nextAppearances = employeeAppearanceValuesForGender(role, templateId, nextGender);
    setAppearance(nextAppearances[0] || '');
  }

  function toggleTool(name: string) {
    const option = toolOptions.find((item) => item.name === name);
    const locked = option?.required || (role === 'team_leader' && name === 'recruit_employee');
    if (locked) return;
    setRuntimeConfig((current) => {
      const selected = new Set(effectiveNames(current.toolbox.tools || [], availableToolNames));
      if (selected.has(name)) selected.delete(name); else selected.add(name);
      return { ...current, toolbox: { ...current.toolbox, toolGroups: [], disabledTools: [], tools: [...selected] } };
    });
  }

  function toggleCapability(kind: 'skills' | 'mcpServers', name: string) {
    const available = kind === 'skills' ? availableSkillNames : availableMcpNames;
    setRuntimeConfig((current) => {
      const selected = new Set(effectiveNames(current.toolbox[kind] || [], available));
      if (selected.has(name)) selected.delete(name); else selected.add(name);
      return { ...current, toolbox: { ...current.toolbox, [kind]: [...selected] } };
    });
  }

  async function submit() {
    if (!conversationId || saving) return;
    const input: CreateConversationEmployeeInput = {
      source,
      templateId: source === 'template' ? templateId : undefined,
      name: name.trim(),
      gender,
      appearance,
      title: title.trim(),
      description: description.trim(),
      runtimeConfig: source === 'custom' ? runtimeConfig : undefined,
    };
    if (!input.name || !input.title || !input.appearance || (source === 'template' && !templateId) || (source === 'custom' && !runtimeConfig.systemPrompt.trim())) {
      setError('请完整填写员工姓名、岗位、形象和系统提示词。');
      return;
    }
    setSaving(true);
    setError('');
    try {
      onCreated(await createConversationEmployee(conversationId, input));
    } catch (caught) {
      setError(employeeCreationFailureMessage(caught));
    } finally {
      setSaving(false);
    }
  }

  if (!open || !conversation) return null;

  return (
    <div className="modal-backdrop employee-create-backdrop" role="presentation" onMouseDown={(event) => {
      if (event.target === event.currentTarget && !saving) onCancel();
    }}>
      <section className="employee-create-dialog" role="dialog" aria-modal="true" aria-labelledby="employee-create-title" onMouseDown={(event) => event.stopPropagation()}>
        <header className="dialog-header">
          <div><h2 id="employee-create-title">添加员工</h2><span>{conversation.team?.name || conversation.title}</span></div>
          <button className="dialog-close" type="button" onClick={onCancel} aria-label="关闭" disabled={saving}>×</button>
        </header>
        <div className="employee-create-body">
          <div className="employee-create-source" role="radiogroup" aria-label="员工创建方式">
            <label className={source === 'template' ? 'active' : ''}>
              <input type="radio" name="employee-creation-source" checked={source === 'template'} disabled={visibleTemplates.length === 0} onChange={() => { setSource('template'); loadDraft('template', templateId, true); }} />
              <span><strong>岗位模版</strong><em>复制现有岗位配置，入职后独立</em></span>
            </label>
            <label className={source === 'custom' ? 'active' : ''}>
              <input type="radio" name="employee-creation-source" checked={source === 'custom'} onChange={() => { setSource('custom'); loadDraft('custom', '', true); }} />
              <span><strong>自定义员工</strong><em>直接设置岗位、模型和完整能力</em></span>
            </label>
          </div>

          {source === 'template' && (
            <label className="employee-create-field">
              <span>岗位模版</span>
              <select value={templateId} onChange={(event) => { const value = event.target.value; setTemplateId(value); loadDraft('template', value, true); }} disabled={loading}>
                {visibleTemplates.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
              </select>
            </label>
          )}

          <section className="employee-create-section">
            <div className="employee-create-section-header"><strong>员工档案</strong><button type="button" onClick={() => loadDraft(source, templateId, false)} disabled={loading}>换一组</button></div>
            <div className="employee-create-profile-grid">
              <img src={officeCharacterPortraitPath(appearance)} alt="员工形象预览" />
              <label><span>姓名</span><input value={name} onChange={(event) => setName(event.target.value)} maxLength={40} /></label>
              <label><span>性别</span><select value={gender} onChange={(event) => changeGender(event.target.value as 'male' | 'female')}><option value="male">男</option><option value="female">女</option></select></label>
              <label><span>形象</span><select value={appearance} onChange={(event) => setAppearance(event.target.value)}>{appearanceOptions.map((item, index) => <option key={item} value={item}>形象 {index + 1}</option>)}</select></label>
              <label className="wide"><span>岗位</span><input value={title} onChange={(event) => setTitle(event.target.value)} maxLength={60} /></label>
              <label className="wide"><span>工作说明</span><textarea value={description} onChange={(event) => setDescription(event.target.value)} rows={3} /></label>
            </div>
            {role === 'team_leader' && <p className="employee-create-role-note">这是团队第一名员工，创建后自动成为主管，并获得招聘和团队通讯能力。</p>}
          </section>

          {source === 'template' ? (
            <section className="employee-create-section employee-template-summary">
              <div className="employee-create-section-header"><strong>将复制到员工的独立配置</strong></div>
              <dl>
                <div><dt>模型</dt><dd>{runtimeConfig.modelName || '使用公司默认模型'}</dd></div>
                <div><dt>推理强度</dt><dd>{runtimeConfig.reasoningEffort || '默认'}</dd></div>
                <div><dt>Tools</dt><dd>{selectedTools.size} 项</dd></div>
                <div><dt>Skills</dt><dd>{selectedSkills.size} 项</dd></div>
                <div><dt>MCP</dt><dd>{selectedMcpServers.size} 项</dd></div>
              </dl>
              <pre>{runtimeConfig.systemPrompt}</pre>
            </section>
          ) : (
            <>
              <section className="employee-create-section">
                <div className="employee-create-section-header"><strong>模型与提示词</strong></div>
                <div className="employee-create-config-grid">
                  <label><span>模型</span><select value={runtimeConfig.modelName || ''} onChange={(event) => setRuntimeConfig((current) => ({ ...current, modelName: event.target.value }))}><option value="">使用公司默认模型</option>{modelOptions.map((item) => <option key={item} value={item}>{item}</option>)}</select></label>
                  <label><span>推理强度</span><select value={runtimeConfig.reasoningEffort || ''} onChange={(event) => setRuntimeConfig((current) => ({ ...current, reasoningEffort: event.target.value }))}>{REASONING_OPTIONS.map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}</select></label>
                  <label className="wide"><span>系统提示词</span><textarea value={runtimeConfig.systemPrompt} onChange={(event) => setRuntimeConfig((current) => ({ ...current, systemPrompt: event.target.value }))} rows={8} /></label>
                </div>
              </section>
              <section className="employee-create-section">
                <div className="employee-create-section-header"><strong>Tools</strong><span>{selectedTools.size}/{toolOptions.length}</span></div>
                <div className="employee-create-capabilities">
                  {toolOptions.map((item) => {
                    const locked = Boolean(item.required || (role === 'team_leader' && item.name === 'recruit_employee'));
                    return <label key={item.name}><input type="checkbox" checked={locked || selectedTools.has(item.name)} disabled={locked} onChange={() => toggleTool(item.name)} /><span><strong>{item.displayName || item.name}</strong><em>{item.description}</em></span>{locked && <b>必备</b>}</label>;
                  })}
                </div>
              </section>
              <section className="employee-create-section employee-create-split">
                <div><div className="employee-create-section-header"><strong>Skills</strong><span>{selectedSkills.size}/{skillOptions.length}</span></div><div className="employee-create-simple-list">{skillOptions.map((item) => <label key={item.name}><input type="checkbox" checked={selectedSkills.has(item.name)} onChange={() => toggleCapability('skills', item.name)} /><span>{item.label}</span></label>)}</div></div>
                <div><div className="employee-create-section-header"><strong>MCP</strong><span>{selectedMcpServers.size}/{availableMcpNames.length}</span></div><div className="employee-create-simple-list">{mcpServers.filter((item) => item.enabled).map((item) => <label key={item.name}><input type="checkbox" checked={selectedMcpServers.has(item.name)} onChange={() => toggleCapability('mcpServers', item.name)} /><span>{item.name}</span></label>)}</div></div>
              </section>
            </>
          )}
        </div>
        <footer className="dialog-actions"><button className="secondary-button" type="button" onClick={onCancel} disabled={saving}>取消</button><button className="primary-button" type="button" onClick={submit} disabled={loading || saving}>{saving ? '创建中...' : role === 'team_leader' ? '创建主管' : '添加员工'}</button></footer>
      </section>
      {error && (
        <div className="modal-backdrop employee-create-error-backdrop" role="presentation" onMouseDown={() => setError('')}>
          <section className="team-error-dialog employee-create-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="employee-create-error-title" onMouseDown={(event) => event.stopPropagation()}>
            <div className="dialog-header">
              <h2 id="employee-create-error-title">无法添加员工</h2>
              <button className="dialog-close" type="button" onClick={() => setError('')} aria-label="关闭">×</button>
            </div>
            <div className="dialog-body team-error-dialog-body"><p>{error}</p></div>
            <div className="dialog-actions"><button className="team-error-confirm-button" type="button" onClick={() => setError('')}>知道了</button></div>
          </section>
        </div>
      )}
    </div>
  );
}
