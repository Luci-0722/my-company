import { useEffect, useMemo, useRef, useState } from 'react';

import {
  listAllModelOptions,
  loadLongMemoryAgentSession,
  loadLongMemoryOverview,
  readLongMemoryFile,
  saveLongMemoryModels,
  searchLongMemory,
  startLongMemoryExtraction,
  type LongMemoryAgentSession,
  type LongMemoryAgentSessionEvent,
  type LongMemoryFile,
  type LongMemoryOverview,
  type LongMemorySearchMatch,
  type LongMemoryModelSettings,
} from '../../api/client';
import type { ModelOption } from '../../types/events';
import { MarkdownContent } from '../MarkdownContent';

type MemoryView = 'map' | 'memory' | 'summary' | 'skills' | 'files';
type MemorySection = 'overview' | 'content' | 'agent' | 'models';
type ProjectFilter = 'all' | 'boss' | string;

export type MemoryTaskGroup = {
  title: string;
  scope: string;
  appliesTo: string;
  content: string;
};

export type MemorySkillEntry = {
  name: string;
  manifestPath: string;
  files: LongMemoryFile[];
};

type Props = {
  enabled: boolean;
  extractModelName: string;
  consolidationModelName: string;
  saving: boolean;
  disabled: boolean;
  onEnabledChange: (enabled: boolean) => void;
  onModelsSaved: (settings: LongMemoryModelSettings) => void;
};

export function parseMemoryTaskGroups(content: string): MemoryTaskGroup[] {
  const matches = Array.from(content.matchAll(/^# Task Group:\s*(.+)$/gm));
  return matches.map((match, index) => {
    const start = match.index || 0;
    const end = matches[index + 1]?.index ?? content.length;
    const block = content.slice(start, end).trim();
    const scope = /^scope:\s*(.+)$/m.exec(block)?.[1]?.trim() || 'project';
    const appliesTo = /^applies_to:\s*(.+)$/m.exec(block)?.[1]?.trim() || '';
    return { title: match[1].trim(), scope, appliesTo, content: block };
  });
}

export function groupMemorySkills(files: LongMemoryFile[]): MemorySkillEntry[] {
  const grouped = new Map<string, LongMemoryFile[]>();
  for (const file of files) {
    const match = /^skills\/([^/]+)\/(.+)$/.exec(file.path);
    if (!match) continue;
    const current = grouped.get(match[1]) || [];
    current.push(file);
    grouped.set(match[1], current);
  }
  return Array.from(grouped.entries())
    .filter(([, skillFiles]) => skillFiles.some((file) => file.path.endsWith('/SKILL.md')))
    .map(([name, skillFiles]) => ({
      name,
      manifestPath: `skills/${name}/SKILL.md`,
      files: skillFiles.sort((left, right) => left.path.localeCompare(right.path)),
    }))
    .sort((left, right) => left.name.localeCompare(right.name));
}

export function memorySkillBody(content: string) {
  return content.replace(/^---\r?\n[\s\S]*?\r?\n---\r?\n?/, '').trim();
}

function phase2StatusLabel(status: string) {
  switch (status) {
    case 'running': return '正在整理';
    case 'retry_wait': return '等待重试';
    case 'failed': return '整理失败';
    case 'published':
    case 'completed': return '已发布';
    default: return '空闲';
  }
}

function formatDate(value?: string) {
  if (!value) return '尚未发布';
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  if (parsed.getFullYear() < 2000) return '尚未发布';
  return new Intl.DateTimeFormat('zh-CN', {
    month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false,
  }).format(parsed);
}

function hasPublishedDate(value?: string) {
  if (!value) return false;
  const parsed = new Date(value);
  return !Number.isNaN(parsed.getTime()) && parsed.getFullYear() >= 2000;
}

function memoryFailureText(value?: string) {
  const text = value?.trim() || '';
  if (text.includes('模型流式响应超时') || text.includes('context deadline exceeded')) {
    return '模型服务响应超时，本次整理没有完成。';
  }
  if (text.includes('缺少真人证据')) {
    return '整理出的董事长偏好缺少真人来源，系统没有发布该版本。';
  }
  if (text.includes('memory_summary.md')) {
    return '整理结果的摘要格式没有通过校验，系统没有发布该版本。';
  }
  if (text.includes('MEMORY.md')) {
    return '整理结果的记忆文件没有通过校验，系统没有发布该版本。';
  }
  return '本次整理没有完成，请稍后重新开始整理。';
}

function shortGeneration(value?: string) {
  if (!value) return '—';
  return value.length > 22 ? `${value.slice(0, 12)}…${value.slice(-7)}` : value;
}

function readableBytes(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  return `${(bytes / 1024).toFixed(bytes < 10 * 1024 ? 1 : 0)} KB`;
}

function agentStatusLabel(status: string) {
  switch (status) {
    case 'running': return '正在运行';
    case 'completed': return '已经完成';
    case 'completed_with_warnings': return '完成，有可选项未采用';
    case 'failed_validation': return '结果校验失败';
    case 'failed': return '运行失败';
    default: return status || '未知状态';
  }
}

function agentEventLabel(event: LongMemoryAgentSessionEvent) {
  switch (event.type) {
    case 'agent.started': return '开始整理';
    case 'system.message': return '系统指令';
    case 'user.message': return '本轮整理任务';
    case 'assistant.message': return '整理 Agent';
    case 'tool.started': return `调用工具 · ${event.toolName || '未知工具'}`;
    case 'tool.completed': return `工具结果 · ${event.toolName || '未知工具'}`;
    case 'context.compacted': return '压缩上下文';
    case 'validation.warning': return '可选 Skill 未采用';
    case 'validation.failed': return '核心结果校验失败';
    case 'agent.completed': return '整理结束';
    case 'agent.failed': return '整理失败';
    default: return event.type;
  }
}

function agentEventContent(event: LongMemoryAgentSessionEvent) {
  if (event.type === 'tool.started' && event.arguments && Object.keys(event.arguments).length > 0) {
    return JSON.stringify(event.arguments, null, 2);
  }
  if (event.text?.trim()) return event.text.trim();
  if (event.type === 'assistant.message') return '模型返回了工具调用。';
  if (event.type === 'context.compacted') return '旧的模型调用和工具结果已被压缩，随后继续整理。';
  if (event.type === 'agent.started') return '整理 Agent 已进入临时记忆工作区。';
  return '';
}

function agentEventDisclosureLabel(event: LongMemoryAgentSessionEvent) {
  switch (event.type) {
    case 'system.message': return '查看完整系统指令';
    case 'user.message': return '查看完整任务输入';
    case 'tool.started': return '查看工具参数';
    case 'tool.completed': return '查看工具返回内容';
    default: return '';
  }
}

function formatAgentTime(value?: string, withDate = false) {
  if (!value) return '—';
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return new Intl.DateTimeFormat('zh-CN', withDate
    ? { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false }
    : { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false }).format(parsed);
}

function taskGroupKey(group: MemoryTaskGroup) {
  return `${group.scope}\u0000${group.appliesTo}\u0000${group.title}`;
}

export function LongMemoryPanel({ enabled, extractModelName, consolidationModelName, saving, disabled, onEnabledChange, onModelsSaved }: Props) {
  const [overview, setOverview] = useState<LongMemoryOverview | null>(null);
  const [files, setFiles] = useState<LongMemoryFile[]>([]);
  const [memory, setMemory] = useState('');
  const [summary, setSummary] = useState('');
  const [section, setSection] = useState<MemorySection>('overview');
  const [view, setView] = useState<MemoryView>('map');
  const [projectFilter, setProjectFilter] = useState<ProjectFilter>('all');
  const [selectedTask, setSelectedTask] = useState('');
  const [selectedFile, setSelectedFile] = useState('MEMORY.md');
  const [selectedFileContent, setSelectedFileContent] = useState('');
  const [showSource, setShowSource] = useState(false);
  const [showFullMemorySource, setShowFullMemorySource] = useState(false);
  const [selectedSkillPath, setSelectedSkillPath] = useState('');
  const [selectedSkillContent, setSelectedSkillContent] = useState('');
  const [showSkillSource, setShowSkillSource] = useState(false);
  const [skillLoading, setSkillLoading] = useState(false);
  const [loading, setLoading] = useState(true);
  const [fileLoading, setFileLoading] = useState(false);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [searching, setSearching] = useState(false);
  const [startingExtraction, setStartingExtraction] = useState(false);
  const [matches, setMatches] = useState<LongMemorySearchMatch[]>([]);
  const [modelOptions, setModelOptions] = useState<ModelOption[]>([]);
  const [modelSaving, setModelSaving] = useState<'extract' | 'consolidation' | ''>('');
  const [agentSessionLoading, setAgentSessionLoading] = useState(false);
  const [agentSession, setAgentSession] = useState<LongMemoryAgentSession | null>(null);
  const agentEventListRef = useRef<HTMLDivElement>(null);
  const memoryTaskRunning = Boolean(overview?.extractionRunning || overview?.phase2Status === 'running');

  async function loadMemory() {
    setLoading(true);
    setError('');
    try {
      const payload = await loadLongMemoryOverview();
      const nextFiles = payload.files || [];
      setOverview(payload.overview);
      setFiles(nextFiles);
      if (!payload.overview.activeGeneration) {
        setMemory('');
        setSummary('');
        setSelectedFileContent('');
        setSelectedSkillPath('');
        setSelectedSkillContent('');
        return;
      }
      const [nextMemory, nextSummary] = await Promise.all([
        readLongMemoryFile('MEMORY.md'),
        readLongMemoryFile('memory_summary.md'),
      ]);
      setMemory(nextMemory);
      setSummary(nextSummary);
      setSelectedFile('MEMORY.md');
      setSelectedFileContent(nextMemory);
      setSelectedSkillPath('');
      setSelectedSkillContent('');
    } catch (loadError) {
      setError(loadError instanceof Error ? loadError.message : '长期记忆加载失败');
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadMemory();
    void listAllModelOptions().then(setModelOptions).catch(() => setModelOptions([]));
    // 页面首次进入时读取当前 generation；后续只由用户主动刷新。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function loadAgentSession(silent = false) {
    if (!silent) setAgentSessionLoading(true);
    try {
      setAgentSession(await loadLongMemoryAgentSession());
    } catch (loadError) {
      if (!silent) setError(loadError instanceof Error ? loadError.message : '整理 Agent 会话加载失败');
    } finally {
      if (!silent) setAgentSessionLoading(false);
    }
  }

  useEffect(() => {
    if (section !== 'agent') return;
    void loadAgentSession();
    const timer = window.setInterval(() => void loadAgentSession(true), agentSession?.status === 'running' || memoryTaskRunning ? 2000 : 5000);
    return () => window.clearInterval(timer);
    // 整理 Agent 页签打开期间持续刷新，运行中使用更短间隔。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [section, agentSession?.status, memoryTaskRunning]);

  useEffect(() => {
    if (section !== 'agent' || !agentEventListRef.current) return;
    agentEventListRef.current.scrollTop = agentEventListRef.current.scrollHeight;
  }, [section, agentSession?.events?.length]);

  useEffect(() => {
    setOverview((current) => current ? { ...current, enabled } : current);
  }, [enabled]);

  useEffect(() => {
    if (!memoryTaskRunning) return;
    let stopped = false;
    const timer = window.setInterval(() => {
      void loadLongMemoryOverview().then((payload) => {
        if (stopped) return;
        setOverview(payload.overview);
        setFiles(payload.files || []);
        if (!payload.overview.extractionRunning && payload.overview.phase2Status !== 'running') {
          window.clearInterval(timer);
          void loadMemory();
        }
      }).catch(() => {
        // 轮询失败不覆盖任务本身的状态，用户仍可手动刷新。
      });
    }, 5000);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
    // 仅在主动整理开始或结束时建立、销毁轮询。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [memoryTaskRunning]);

  const taskGroups = useMemo(() => parseMemoryTaskGroups(memory), [memory]);
  const memorySkills = useMemo(() => groupMemorySkills(files), [files]);
  const projects = useMemo(() => Array.from(new Set(taskGroups
    .filter((group) => group.scope !== 'boss_preference' && group.appliesTo)
    .map((group) => group.appliesTo))).sort(), [taskGroups]);
  const visibleTaskGroups = useMemo(() => taskGroups.filter((group) => {
    if (projectFilter === 'all') return true;
    if (projectFilter === 'boss') return group.scope === 'boss_preference';
    return group.appliesTo === projectFilter;
  }), [projectFilter, taskGroups]);
  const activeTask = visibleTaskGroups.find((group) => taskGroupKey(group) === selectedTask) || visibleTaskGroups[0];
  const activeSkill = memorySkills.find((skill) => skill.manifestPath === selectedSkillPath) || memorySkills[0];

  async function openFile(path: string, lineStart?: number) {
    setView('files');
    setSelectedFile(path);
    setShowSource(Boolean(lineStart));
    setFileLoading(true);
    setError('');
    try {
      const content = path === 'MEMORY.md' ? memory : path === 'memory_summary.md' ? summary : await readLongMemoryFile(path);
      setSelectedFileContent(content);
    } catch (readError) {
      setError(readError instanceof Error ? readError.message : '记忆文件读取失败');
    } finally {
      setFileLoading(false);
    }
  }

  async function openSkill(path: string) {
    setSelectedSkillPath(path);
    setSkillLoading(true);
    setError('');
    try {
      setSelectedSkillContent(await readLongMemoryFile(path));
    } catch (readError) {
      setError(readError instanceof Error ? readError.message : '记忆 Skill 读取失败');
      setSelectedSkillContent('');
    } finally {
      setSkillLoading(false);
    }
  }

  function handleMemoryViewChange(nextView: MemoryView) {
    setView(nextView);
    if (nextView !== 'skills' || memorySkills.length === 0) return;
    const nextPath = memorySkills.some((skill) => skill.manifestPath === selectedSkillPath)
      ? selectedSkillPath
      : memorySkills[0].manifestPath;
    if (nextPath !== selectedSkillPath || !selectedSkillContent) {
      void openSkill(nextPath);
    }
  }

  async function handleSearch() {
    const keyword = query.trim();
    if (!keyword) {
      setMatches([]);
      return;
    }
    setSearching(true);
    setError('');
    try {
      setMatches(await searchLongMemory(keyword));
    } catch (searchError) {
      setError(searchError instanceof Error ? searchError.message : '长期记忆搜索失败');
    } finally {
      setSearching(false);
    }
  }

  async function handleStartExtraction() {
    setStartingExtraction(true);
    setError('');
    try {
      await startLongMemoryExtraction();
      setOverview((current) => current ? { ...current, extractionRunning: true } : current);
      setSection('agent');
    } catch (startError) {
      setError(startError instanceof Error ? startError.message : '长期记忆整理启动失败');
    } finally {
      setStartingExtraction(false);
    }
  }

  async function handleModelChange(kind: 'extract' | 'consolidation', modelName: string) {
    setModelSaving(kind);
    setError('');
    try {
      const settings = await saveLongMemoryModels(kind === 'extract'
        ? { extractModelName: modelName }
        : { consolidationModelName: modelName });
      onModelsSaved(settings);
    } catch (saveError) {
      setError(saveError instanceof Error ? saveError.message : '长期记忆模型保存失败');
    } finally {
      setModelSaving('');
    }
  }

  const extractionRunning = startingExtraction || memoryTaskRunning;

  return (
    <div className="settings-section long-memory-section" data-autosave-scope="ignore">
      <header className="long-memory-heading">
        <div>
          <h3 className="settings-section-title">长期记忆</h3>
          <p className="settings-section-desc">全公司共享的知识地图。可以查看现有结果，也可以立即整理一批尚未提炼的消息。</p>
        </div>
        <div className="long-memory-actions">
          <button className="primary-button" type="button" onClick={() => void handleStartExtraction()} disabled={disabled || loading || !enabled || extractionRunning} title={!enabled ? '请先开启长期记忆服务' : undefined}>
            {startingExtraction ? '启动中…' : memoryTaskRunning ? '正在整理…' : '开始整理'}
          </button>
          <button className="secondary-button" type="button" onClick={() => void loadMemory()} disabled={loading}>
            {loading ? '读取中…' : '刷新状态'}
          </button>
        </div>
      </header>

      <nav className="long-memory-section-tabs" role="tablist" aria-label="长期记忆页面">
        {([['overview', '运行概览'], ['content', '记忆内容'], ['agent', '整理 Agent'], ['models', '模型设置']] as const).map(([value, label]) => (
          <button key={value} className={section === value ? 'active' : ''} type="button" role="tab" aria-selected={section === value} onClick={() => setSection(value)}>
            {label}
            {value === 'agent' && memoryTaskRunning && <span aria-label="正在整理" />}
          </button>
        ))}
      </nav>

      {error && <div className="long-memory-notice error" role="alert"><span>{error}</span><button type="button" onClick={() => setError('')}>关闭</button></div>}

      {section === 'overview' && (
        <div className="long-memory-section-panel" role="tabpanel">
          <section className="long-memory-control" aria-label="长期记忆开关">
            <div>
              <strong>长期记忆服务</strong>
              <span>开启后，会话空闲 6 小时将自动提炼项目知识和董事长偏好。关闭只会停止提炼与召回，不删除已有文件。</span>
            </div>
            <label className="settings-checkbox-line">
              <input type="checkbox" checked={enabled} onChange={(event) => onEnabledChange(event.target.checked)} disabled={disabled} />
              {saving ? '保存中…' : enabled ? '已开启' : '已关闭'}
            </label>
          </section>

          {overview?.extractionRunning && (
            <div className="long-memory-notice pending" role="status">
              <span><strong>正在主动整理。</strong> 系统正在提炼一批待处理消息并尝试生成新的长期记忆版本。</span>
              <button type="button" onClick={() => setSection('agent')}>查看进度</button>
            </div>
          )}

          {!overview?.extractionRunning && overview?.phase2Status === 'failed' && overview.lastError && (
            <div className="long-memory-notice error" role="alert">
              <span>
                <strong>整理未完成。</strong> {memoryFailureText(overview.lastError)}
                {hasPublishedDate(overview.retryAfter) && <> 系统将在 {formatDate(overview.retryAfter)} 后自动重试，也可以点击“开始整理”立即重试。</>}
              </span>
            </div>
          )}

          {overview && (
            <dl className="long-memory-status" aria-label="长期记忆运行状态">
              <div><dt>记忆服务</dt><dd><i className={overview.enabled ? 'online' : ''} />{overview.enabled ? '已开启' : '已关闭'}</dd></div>
              <div><dt>当前版本</dt><dd title={overview.activeGeneration}>{shortGeneration(overview.activeGeneration)}</dd></div>
              <div><dt>最近发布</dt><dd>{formatDate(overview.lastPublishedAt)}</dd></div>
              <div><dt>整理任务</dt><dd>{phase2StatusLabel(overview.phase2Status)}</dd></div>
              <div><dt>来源规模</dt><dd>{overview.rolloutCount} 条 / {overview.projectCount} 个项目</dd></div>
              <div><dt>摘要预算</dt><dd>{overview.summaryTokens.toLocaleString()} / {overview.summaryBudget.toLocaleString()} tokens</dd></div>
            </dl>
          )}
        </div>
      )}

      {section === 'models' && (
        <div className="long-memory-section-panel" role="tabpanel">
          <section className="long-memory-agent-config" aria-label="长期记忆模型配置">
            <div>
              <strong>长期记忆模型</strong>
              <span>提取模型处理单个会话，整理模型合并并编写正式记忆；两者可以独立选择。</span>
            </div>
            <div className="long-memory-model-selects">
              <label>
                <span>{modelSaving === 'extract' ? '保存中…' : '提取模型'}</span>
                <select value={extractModelName || ''} onChange={(event) => void handleModelChange('extract', event.target.value)} disabled={disabled || Boolean(modelSaving)}>
                  <option value="">跟随全局默认</option>
                  {extractModelName && !modelOptions.some((option) => option.id === extractModelName) && <option value={extractModelName}>{extractModelName}</option>}
                  {modelOptions.map((option) => <option key={option.id} value={option.id}>{option.display_name || option.id}</option>)}
                </select>
              </label>
              <label>
                <span>{modelSaving === 'consolidation' ? '保存中…' : '整理模型'}</span>
                <select value={consolidationModelName || ''} onChange={(event) => void handleModelChange('consolidation', event.target.value)} disabled={disabled || Boolean(modelSaving)}>
                  <option value="">跟随全局默认</option>
                  {consolidationModelName && !modelOptions.some((option) => option.id === consolidationModelName) && <option value={consolidationModelName}>{consolidationModelName}</option>}
                  {modelOptions.map((option) => <option key={option.id} value={option.id}>{option.display_name || option.id}</option>)}
                </select>
              </label>
            </div>
          </section>
        </div>
      )}

      {section === 'agent' && (
        <section className="long-memory-agent-session" aria-label="整理 Agent 会话">
          <header>
            <div>
              <strong>整理 Agent 会话</strong>
              <span>{agentSession ? `${agentStatusLabel(agentSession.status)} · ${agentSession.model}` : '查看最近一次 Phase 2 整理过程'}</span>
            </div>
            <div>
              <button type="button" onClick={() => void loadAgentSession()} disabled={agentSessionLoading}>{agentSessionLoading ? '读取中…' : '刷新'}</button>
            </div>
          </header>
          {agentSessionLoading && !agentSession && <p className="long-memory-agent-empty">正在读取整理 Agent 会话…</p>}
          {!agentSessionLoading && !agentSession && <p className="long-memory-agent-empty">还没有整理 Agent 会话。开始一次整理后，这里会实时显示模型回复和工具调用。</p>}
          {agentSession && (
            <>
              <dl className="long-memory-agent-stats">
                <div><dt>开始时间</dt><dd>{formatAgentTime(agentSession.startedAt, true)}</dd></div>
                <div><dt>模型轮次</dt><dd>{agentSession.iterations || agentSession.events?.filter((event) => event.type === 'assistant.message').length || 0}</dd></div>
                <div><dt>工具调用</dt><dd>{agentSession.toolCalls || agentSession.events?.filter((event) => event.type === 'tool.started').length || 0}</dd></div>
                <div><dt>上下文压缩</dt><dd>{agentSession.compactions || agentSession.events?.filter((event) => event.type === 'context.compacted').length || 0}</dd></div>
              </dl>
              {agentSession.error && <p className="long-memory-agent-error">{agentSession.error}</p>}
              <div className="long-memory-agent-events" ref={agentEventListRef}>
                {(agentSession.events || []).map((event) => {
                  const content = agentEventContent(event);
                  const disclosureLabel = agentEventDisclosureLabel(event);
                  return (
                    <article key={event.sequence} className={event.isError ? 'error' : ''}>
                      <header>
                        <strong>{agentEventLabel(event)}</strong>
                        <span>{event.iteration ? `第 ${event.iteration} 轮 · ` : ''}{formatAgentTime(event.createdAt)}</span>
                      </header>
                      {content && disclosureLabel && (
                        <details>
                          <summary>{disclosureLabel}</summary>
                          <pre>{content}</pre>
                        </details>
                      )}
                      {content && !disclosureLabel && <pre>{content}</pre>}
                    </article>
                  );
                })}
                {(agentSession.events || []).length === 0 && <p className="long-memory-agent-empty">会话已经创建，正在等待第一条 Agent 事件。</p>}
              </div>
            </>
          )}
        </section>
      )}

      {section === 'content' && !loading && overview && !overview.activeGeneration && (
        <div className="long-memory-empty">
          <strong>{overview.enabled ? '还没有形成第一版长期记忆' : '长期记忆当前未开启'}</strong>
          <p>{overview.enabled ? '会话空闲 6 小时后会自动整理，也可以点击“开始整理”立即处理。' : '可以在“公司信息”中开启；已有文件不会在关闭时被删除。'}</p>
        </div>
      )}

      {section === 'content' && overview?.activeGeneration && (
        <>
          <div className="long-memory-toolbar">
            <div className="long-memory-tabs" role="tablist" aria-label="长期记忆视图">
              {([['map', '记忆地图'], ['memory', '完整 MEMORY'], ['summary', '上下文摘要'], ['skills', '记忆 Skills'], ['files', '来源文件']] as const).map(([value, label]) => (
                <button key={value} className={view === value ? 'active' : ''} type="button" role="tab" aria-selected={view === value} onClick={() => handleMemoryViewChange(value)}>{label}</button>
              ))}
            </div>
            <div className="long-memory-search">
              <input value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') { event.preventDefault(); void handleSearch(); } }} placeholder="搜索决策、偏好或失败经验" aria-label="搜索长期记忆" />
              <button type="button" onClick={() => void handleSearch()} disabled={searching}>{searching ? '搜索中…' : '搜索'}</button>
            </div>
          </div>

          {matches.length > 0 && (
            <section className="long-memory-search-results" aria-label="搜索结果">
              <header><strong>搜索结果</strong><button type="button" onClick={() => setMatches([])}>收起</button></header>
              {matches.map((match, index) => (
                <button type="button" key={`${match.path}-${match.lineStart}-${index}`} onClick={() => void openFile(match.path, match.lineStart)}>
                  <span>{match.path} · 第 {match.lineStart}–{match.lineEnd} 行</span>
                  <p>{match.snippet.replace(/[#*_`>-]/g, ' ').replace(/\s+/g, ' ').trim()}</p>
                </button>
              ))}
            </section>
          )}

          {view === 'map' && (
            <div className="long-memory-map">
              <aside className="long-memory-projects" aria-label="项目分类">
                <span className="long-memory-column-label">适用范围</span>
                <button className={projectFilter === 'all' ? 'active' : ''} type="button" onClick={() => setProjectFilter('all')}><strong>全部记忆</strong><em>{taskGroups.length}</em></button>
                <button className={projectFilter === 'boss' ? 'active' : ''} type="button" onClick={() => setProjectFilter('boss')}><strong>董事长偏好</strong><em>{taskGroups.filter((group) => group.scope === 'boss_preference').length}</em></button>
                {projects.map((project) => (
                  <button className={projectFilter === project ? 'active' : ''} type="button" key={project} onClick={() => setProjectFilter(project)} title={project}>
                    <strong>{project.split('/').filter(Boolean).at(-1) || project}</strong><small>{project}</small>
                  </button>
                ))}
              </aside>
              <section className="long-memory-task-list" aria-label="记忆主题">
                <span className="long-memory-column-label">记忆主题</span>
                {visibleTaskGroups.map((group) => (
                  <button className={activeTask && taskGroupKey(activeTask) === taskGroupKey(group) ? 'active' : ''} type="button" key={taskGroupKey(group)} onClick={() => setSelectedTask(taskGroupKey(group))}>
                    <strong>{group.title}</strong>
                    <span>{group.scope === 'boss_preference' ? '跨项目偏好' : group.appliesTo || '全局项目知识'}</span>
                  </button>
                ))}
                {visibleTaskGroups.length === 0 && <p className="long-memory-list-empty">这个范围暂时没有记忆。</p>}
              </section>
              <article className="long-memory-detail">
                {activeTask ? <MarkdownContent>{activeTask.content}</MarkdownContent> : <p>请选择一条记忆主题。</p>}
              </article>
            </div>
          )}

          {view === 'memory' && (
            <section className="long-memory-standalone-file long-memory-file-preview" aria-label="完整 MEMORY 文件">
              <header>
                <div><strong>MEMORY.md</strong><span>{readableBytes(files.find((file) => file.path === 'MEMORY.md')?.bytes || 0)}</span></div>
                <div className="long-memory-view-toggle">
                  <button className={!showFullMemorySource ? 'active' : ''} type="button" onClick={() => setShowFullMemorySource(false)}>渲染</button>
                  <button className={showFullMemorySource ? 'active' : ''} type="button" onClick={() => setShowFullMemorySource(true)}>源码</button>
                </div>
              </header>
              {showFullMemorySource
                ? <pre>{memory}</pre>
                : <article className="long-memory-document"><MarkdownContent>{memory}</MarkdownContent></article>}
            </section>
          )}

          {view === 'summary' && (
            <section className="long-memory-summary-view">
              <div className="long-memory-context-note">
                <strong>这是每个 Session 的全局导航</strong>
                <span>同一 Session 只加载一份；新 Session、进程恢复或上下文重建时才读取最新版本。</span>
              </div>
              <article className="long-memory-document"><MarkdownContent>{summary}</MarkdownContent></article>
            </section>
          )}

          {view === 'skills' && memorySkills.length === 0 && (
            <div className="long-memory-empty long-memory-skills-empty">
              <strong>当前版本没有记忆 Skill</strong>
              <p>只有整理 Agent 生成并通过独立校验的 Skill 才会出现在这里；被隔离的无效 Skill 不会进入当前 generation。</p>
            </div>
          )}

          {view === 'skills' && memorySkills.length > 0 && (
            <div className="long-memory-skills-view">
              <aside className="long-memory-file-list long-memory-skill-list" aria-label="记忆 Skills">
                <span className="long-memory-column-label">当前 generation</span>
                {memorySkills.map((skill) => (
                  <button className={activeSkill?.manifestPath === skill.manifestPath ? 'active' : ''} type="button" key={skill.manifestPath} onClick={() => void openSkill(skill.manifestPath)}>
                    <strong>{skill.name}</strong>
                    <em>{skill.files.length} 个文件</em>
                  </button>
                ))}
              </aside>
              <section className="long-memory-file-preview">
                <header>
                  <div><strong>{activeSkill?.manifestPath || 'SKILL.md'}</strong><span>记忆生成</span></div>
                  <div className="long-memory-view-toggle">
                    <button className={!showSkillSource ? 'active' : ''} type="button" onClick={() => setShowSkillSource(false)}>说明</button>
                    <button className={showSkillSource ? 'active' : ''} type="button" onClick={() => setShowSkillSource(true)}>源码</button>
                  </div>
                </header>
                {skillLoading ? <p className="long-memory-file-loading">正在读取 Skill…</p> : showSkillSource
                  ? <pre>{selectedSkillContent}</pre>
                  : <article className="long-memory-document"><MarkdownContent>{memorySkillBody(selectedSkillContent)}</MarkdownContent></article>}
              </section>
            </div>
          )}

          {view === 'files' && (
            <div className="long-memory-files-view">
              <aside className="long-memory-file-list">
                <span className="long-memory-column-label">当前 generation</span>
                {files.map((file) => (
                  <button className={selectedFile === file.path ? 'active' : ''} type="button" key={file.path} onClick={() => void openFile(file.path)}>
                    <strong>{file.path}</strong><em>{readableBytes(file.bytes)}</em>
                  </button>
                ))}
              </aside>
              <section className="long-memory-file-preview">
                <header>
                  <div><strong>{selectedFile}</strong><span>只读</span></div>
                  <div className="long-memory-view-toggle">
                    <button className={!showSource ? 'active' : ''} type="button" onClick={() => setShowSource(false)}>渲染</button>
                    <button className={showSource ? 'active' : ''} type="button" onClick={() => setShowSource(true)}>源码</button>
                  </div>
                </header>
                {fileLoading ? <p className="long-memory-file-loading">正在读取文件…</p> : showSource
                  ? <pre>{selectedFileContent}</pre>
                  : <article className="long-memory-document"><MarkdownContent>{selectedFileContent}</MarkdownContent></article>}
              </section>
            </div>
          )}
        </>
      )}
    </div>
  );
}
