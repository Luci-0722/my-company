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
import { EMPLOYEE_PERSONALITY_MAX_LENGTH } from '../utils/employeePersonality';
import { systemToolStatusLabel, toolAllowedForRole, toolAvailable, toolConfigurableForRole, toolRequiredForRole } from '../utils/systemToolPolicy';

type Props = {
  open: boolean;
  conversation: Conversation | null;
  onCancel: () => void;
  onCreated: (result: { employee: Employee; participant: ConversationAgent; conversation: Conversation }) => void;
};

type CreationSource = 'template' | 'custom';
type CapabilityDialog = 'tools' | 'skills' | 'mcp';

const REASONING_OPTIONS = [
  { value: '', label: '使用模型默认值' },
  { value: 'low', label: '低' },
  { value: 'medium', label: '中' },
  { value: 'high', label: '高' },
  { value: 'xhigh', label: '很高' },
];

function emptyRuntimeConfig(): EmployeeRuntimeConfig {
  return { systemPrompt: '', promptSources: [], toolbox: { toolGroups: [], tools: [], disabledTools: [], skills: [], disabledMcpServers: [] }, modelName: '', reasoningEffort: '' };
}

function effectiveNames(configured: string[], available: string[]) {
  return configured.includes('*') ? available : configured;
}

function toolboxToolSelected(toolbox: EmployeeRuntimeConfig['toolbox'], tool: ToolOption) {
  if (!toolAvailable(tool)) return false;
  if ((toolbox.disabledTools || []).includes(tool.name)) return false;
  if ((toolbox.tools || []).includes('*') || (toolbox.tools || []).includes(tool.name)) return true;
  return Boolean(tool.groupId && (toolbox.toolGroups || []).includes(tool.groupId));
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
  const [personality, setPersonality] = useState('');
  const [runtimeConfig, setRuntimeConfig] = useState<EmployeeRuntimeConfig>(emptyRuntimeConfig);
  const [role, setRole] = useState<'team_leader' | 'employee'>('employee');
  const [capabilityDialog, setCapabilityDialog] = useState<CapabilityDialog | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  const conversationId = conversation?.id || '';
  const visibleTemplates = useMemo(() => templates.filter(teamAgentTemplateVisible), [templates]);
  const configurableToolNames = useMemo(() => toolOptions
    .filter((item) => toolConfigurableForRole(item, role))
    .map((item) => item.name), [role, toolOptions]);
  const availableSkillNames = useMemo(() => skillOptions.map((item) => item.name), [skillOptions]);
  const availableMcpServers = useMemo(() => mcpServers.filter((item) => item.enabled), [mcpServers]);
  const availableMcpNames = useMemo(() => availableMcpServers.map((item) => item.name), [availableMcpServers]);
  const toolGroups = useMemo(() => {
    const groups: Array<{ id: string; name: string; description: string; tools: ToolOption[] }> = [];
    const groupIndexes = new Map<string, number>();
    toolOptions.forEach((tool) => {
      const id = tool.groupId || 'other';
      if (!groupIndexes.has(id)) {
        groupIndexes.set(id, groups.length);
        groups.push({
          id,
          name: tool.groupName || '其他工具',
          description: tool.groupDescription || '',
          tools: [],
        });
      }
      groups[groupIndexes.get(id)!].tools.push(tool);
    });
    return groups;
  }, [toolOptions]);
  const selectedTools = useMemo(() => new Set(toolOptions
    .filter((tool) => toolRequiredForRole(tool, role) || (toolConfigurableForRole(tool, role) && toolboxToolSelected(runtimeConfig.toolbox, tool)))
    .map((tool) => tool.name)), [role, runtimeConfig.toolbox, toolOptions]);
  const selectedSkills = useMemo(() => new Set(effectiveNames(runtimeConfig.toolbox.skills || [], availableSkillNames)), [availableSkillNames, runtimeConfig.toolbox.skills]);
  const selectedMcpServers = useMemo(() => new Set(availableMcpNames.filter((name) => !(runtimeConfig.toolbox.disabledMcpServers || []).includes(name))), [availableMcpNames, runtimeConfig.toolbox.disabledMcpServers]);
  const appearanceOptions = useMemo(() => employeeAppearanceValuesForGender(role, templateId, gender), [gender, role, templateId]);

  useEffect(() => {
    if (!open || !conversationId) return;
    let cancelled = false;
    setLoading(true);
    setError('');
    setCapabilityDialog(null);
    Promise.all([loadAgentSettings(), listAllModelOptions(), listToolOptions(), listSkills(conversation?.workspacePath), loadMcpSettings()])
      .then(async ([agentSettings, models, tools, skills, mcp]) => {
        if (cancelled) return;
        const nextTemplates = (agentSettings.items || []).filter(teamAgentTemplateVisible);
        const nextTemplateId = nextTemplates[0]?.id || '';
        setTemplates(agentSettings.items || []);
        setToolOptions(tools || []);
        setSkillOptions([...new Map((skills || [])
          .filter((item) => !item.disableModelInvocation)
          .map((item) => [item.name, item])).values()]);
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
      setPersonality(draft.personality || '');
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
    if (!option || !toolConfigurableForRole(option, role)) return;
    setRuntimeConfig((current) => {
      const disabledTools = new Set(current.toolbox.disabledTools || []);
      const tools = current.toolbox.tools.includes('*') ? [...configurableToolNames] : [...current.toolbox.tools];
      let nextTools = tools;
      if (toolboxToolSelected(current.toolbox, option)) {
        nextTools = tools.filter((tool) => tool !== name);
        disabledTools.add(name);
      } else {
        disabledTools.delete(name);
        if (!tools.includes(name)) nextTools = [...tools, name];
      }
      return {
        ...current,
        toolbox: {
          ...current.toolbox,
          tools: nextTools,
          disabledTools: [...disabledTools],
        },
      };
    });
  }

  function toggleToolGroup(groupId: string, enabled: boolean) {
    setRuntimeConfig((current) => {
      const toolGroupIds = new Set(current.toolbox.toolGroups || []);
      const disabledTools = new Set(current.toolbox.disabledTools || []);
      const group = toolGroups.find((item) => item.id === groupId);
      if (!group) return current;
      const configurableTools = group.tools.filter((tool) => toolConfigurableForRole(tool, role));
      if (configurableTools.length === 0) return current;
      if (enabled) {
        toolGroupIds.add(groupId);
        configurableTools.forEach((tool) => disabledTools.delete(tool.name));
      } else {
        toolGroupIds.delete(groupId);
        configurableTools.forEach((tool) => disabledTools.add(tool.name));
      }
      return {
        ...current,
        toolbox: {
          ...current.toolbox,
          toolGroups: [...toolGroupIds],
          disabledTools: [...disabledTools],
        },
      };
    });
  }

  function renderToolSections() {
    return ([true, false] as const).map((systemManaged) => {
      const groups = toolGroups
        .map((group) => ({
          ...group,
          tools: group.tools.filter((tool) => Boolean(tool.systemManaged) === systemManaged),
        }))
        .filter((group) => group.tools.length > 0);
      if (groups.length === 0) return null;
      const sectionTitle = systemManaged ? '系统能力' : '工作工具';
      const sectionDescription = systemManaged
        ? '系统根据员工身份和公司功能开关自动分配，不能在这里修改。'
        : '这些工具只对新员工生效，可以按需调整。';
      return (
        <section className={`toolbox-capability-section${systemManaged ? ' system' : ''}`} aria-label={sectionTitle} key={sectionTitle}>
          <header className="toolbox-capability-section-header">
            <strong>{sectionTitle}</strong>
            <span>{sectionDescription}</span>
          </header>
          {groups.map((group) => {
            const configurableTools = group.tools.filter((tool) => toolConfigurableForRole(tool, role));
            const systemTools = group.tools.filter((tool) => toolAvailable(tool) && toolAllowedForRole(tool, role));
            const groupChecked = (systemManaged ? systemTools : configurableTools).length > 0
              && (systemManaged ? systemTools : configurableTools).every((tool) => selectedTools.has(tool.name));
            return (
              <section className="employee-capability-group employee-create-tool-group" key={`${sectionTitle}-${group.id}`}>
                <label className="employee-capability-group-header">
                  <input type="checkbox" checked={groupChecked} disabled={systemManaged || configurableTools.length === 0} onChange={(event) => toggleToolGroup(group.id, event.target.checked)} />
                  <span><strong>{group.name}</strong><em>{group.description}</em></span>
                </label>
                <div className="employee-capability-group-options">
                  {group.tools.map((tool) => {
                    const selected = selectedTools.has(tool.name);
                    const configurable = toolConfigurableForRole(tool, role);
                    return (
                      <label className={`${selected ? 'employee-create-capability-option active' : 'employee-create-capability-option'}${!configurable ? ' locked' : ''}`} key={tool.name}>
                        <input type="checkbox" checked={selected} disabled={!configurable} onChange={() => toggleTool(tool.name)} />
                        <span><strong>{tool.displayName || tool.name}</strong><em>{tool.description}</em></span>
                        {tool.systemManaged && <b>{systemToolStatusLabel(tool, role)}</b>}
                      </label>
                    );
                  })}
                </div>
              </section>
            );
          })}
        </section>
      );
    });
  }

  function toggleCapability(kind: 'skills' | 'mcpServers', name: string) {
    setRuntimeConfig((current) => {
      if (kind === 'skills') {
        const selected = new Set(effectiveNames(current.toolbox.skills || [], availableSkillNames));
        if (selected.has(name)) selected.delete(name); else selected.add(name);
        return { ...current, toolbox: { ...current.toolbox, skills: [...selected] } };
      }
      const disabled = new Set(current.toolbox.disabledMcpServers || []);
      if (disabled.has(name)) disabled.delete(name); else disabled.add(name);
      return { ...current, toolbox: { ...current.toolbox, disabledMcpServers: [...disabled] } };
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
      personality: personality.trim(),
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
              <div className="wide employee-create-personality">
                <span>性格（可选）</span>
                <textarea
                  value={personality}
                  onChange={(event) => setPersonality(event.target.value)}
                  rows={4}
                  maxLength={EMPLOYEE_PERSONALITY_MAX_LENGTH}
                  placeholder="例如：冷静专业，习惯先给结论，再整理风险和下一步。"
                />
                <em>{personality.length}/{EMPLOYEE_PERSONALITY_MAX_LENGTH}</em>
              </div>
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
                <div className="employee-create-section-header"><strong>能力配置</strong></div>
                <div className="employee-create-capability-summaries">
                  <button type="button" onClick={() => setCapabilityDialog('tools')}>
                    <span><strong>Tools</strong><em>按工具组配置员工可用工具</em></span>
                    <b>{selectedTools.size}/{toolOptions.length}</b>
                    <i>配置</i>
                  </button>
                  <button type="button" onClick={() => setCapabilityDialog('skills')}>
                    <span><strong>Skills</strong><em>选择员工可以调用的技能</em></span>
                    <b>{selectedSkills.size}/{skillOptions.length}</b>
                    <i>配置</i>
                  </button>
                  <button type="button" onClick={() => setCapabilityDialog('mcp')}>
                    <span><strong>MCP</strong><em>选择已启用的 MCP 服务</em></span>
                    <b>{selectedMcpServers.size}/{availableMcpNames.length}</b>
                    <i>配置</i>
                  </button>
                </div>
              </section>
            </>
          )}
        </div>
        <footer className="dialog-actions"><button className="secondary-button" type="button" onClick={onCancel} disabled={saving}>取消</button><button className="primary-button" type="button" onClick={submit} disabled={loading || saving}>{saving ? '创建中...' : role === 'team_leader' ? '创建主管' : '添加员工'}</button></footer>
      </section>
      {capabilityDialog && (
        <div className="modal-backdrop employee-create-capability-backdrop" role="presentation" onMouseDown={(event) => {
          if (event.target === event.currentTarget) setCapabilityDialog(null);
        }}>
          <section className="employee-create-capability-dialog" role="dialog" aria-modal="true" aria-labelledby="employee-create-capability-title" onMouseDown={(event) => event.stopPropagation()}>
            <header className="dialog-header">
              <div>
                <h2 id="employee-create-capability-title">配置 {capabilityDialog === 'tools' ? 'Tools' : capabilityDialog === 'skills' ? 'Skills' : 'MCP'}</h2>
                <span>{name || title || '新员工'}</span>
              </div>
              <button className="dialog-close" type="button" onClick={() => setCapabilityDialog(null)} aria-label="关闭">×</button>
            </header>
            <div className="employee-create-capability-dialog-body">
              {capabilityDialog === 'tools' && (
                <div className="employee-create-tool-groups">
                  {renderToolSections()}
                  {toolGroups.length === 0 && <div className="empty-projects">暂无可配置 Tools。</div>}
                </div>
              )}
              {capabilityDialog === 'skills' && (
                <div className="employee-create-capability-options">
                  {skillOptions.map((item) => {
                    const selected = selectedSkills.has(item.name);
                    return (
                      <label className={selected ? 'employee-create-capability-option active' : 'employee-create-capability-option'} key={item.name}>
                        <input type="checkbox" checked={selected} onChange={() => toggleCapability('skills', item.name)} />
                        <span><strong>{item.label || item.name}</strong><em>{item.description || item.sourceLabel}</em></span>
                      </label>
                    );
                  })}
                  {skillOptions.length === 0 && <div className="empty-projects">暂无可配置 Skills。</div>}
                </div>
              )}
              {capabilityDialog === 'mcp' && (
                <div className="employee-create-capability-options">
                  {availableMcpServers.map((item) => {
                    const selected = selectedMcpServers.has(item.name);
                    return (
                      <label className={selected ? 'employee-create-capability-option active' : 'employee-create-capability-option'} key={item.name}>
                        <input type="checkbox" checked={selected} onChange={() => toggleCapability('mcpServers', item.name)} />
                        <span><strong>{item.name}</strong><em>{item.type === 'stdio' ? '本地进程' : item.type.toUpperCase()}</em></span>
                      </label>
                    );
                  })}
                  {availableMcpServers.length === 0 && <div className="empty-projects">暂无已启用的 MCP 服务。</div>}
                </div>
              )}
            </div>
            <footer className="dialog-actions">
              <button className="primary-button" type="button" onClick={() => setCapabilityDialog(null)}>完成</button>
            </footer>
          </section>
        </div>
      )}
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
