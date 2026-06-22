import { useEffect, useMemo, useState, type CSSProperties, type ReactNode } from 'react';
import { fireEmployee, listAllModelOptions, listEmployees, listSkills, listToolOptions, loadAgentSettings, loadEmployeeMemory, loadEmployeeRawMemory, loadMcpSettings, updateEmployeeAppearance, updateEmployeeCustomAppearanceImage, updateEmployeeGender, updateEmployeeModel, updateEmployeeName, updateEmployeeToolbox } from '../api/client';
import type { AgentConfig, AgentToolboxConfig, Employee, EmployeeMemory, EmployeeMemoryFile, EmployeeMemoryGraphNode, McpServerSettings, Message, MessageNoticeSummary, ModelOption, SkillOption, ToolOption } from '../types/events';
import { agentOfficeAppearance } from '../utils/officeAppearance';
import {
  employeeAppearanceOptions,
  employeeAppearanceSuccessConfirmLabel,
  employeeAppearanceSuccessTitle,
  employeeAppearanceUpdateButtonLabel,
  employeeBasicInfoItems,
  employeeCanChangeGender,
  employeeChatSelectionNeedsSync,
  employeeCurrentGender,
  employeeDirectoryAvatarSrc,
  employeeNoticeClearButtonState,
  employeePreferredSelectionId,
  employeeGenderChangeButtonLabel,
  employeeRoleLabel,
  employeeStatusLabel,
  employeeWithAppearance,
  employeeWithGender,
} from './EmployeeManagementPanel.helpers';
import {
  employeeDirectoryProjectKey,
  employeeDirectoryProjectName,
  employeeDirectoryProjectPath,
  employeeDirectoryTeamKey,
  employeeDirectoryTeamName,
} from './EmployeeManagementPanel.directory';

export {
  employeeAppearanceOptions,
  employeeAppearanceSuccessConfirmLabel,
  employeeAppearanceSuccessTitle,
  employeeAppearanceUpdateButtonLabel,
  employeeBasicInfoItems,
  employeeCanChangeGender,
  employeeCurrentGender,
  employeeDirectoryAvatarSrc,
  employeeNoticeClearButtonState,
  employeeGenderChangeButtonLabel,
  employeeWithAppearance,
  employeeWithGender,
} from './EmployeeManagementPanel.helpers';
export {
  employeeDirectoryProjectKey,
  employeeDirectoryProjectName,
  employeeDirectoryProjectPath,
  employeeDirectoryTeamKey,
  employeeDirectoryTeamName,
} from './EmployeeManagementPanel.directory';

const GROUP_CHAT_ID = 'group';

function employeeCanBeDismissed(employee: Employee) {
  return employee.role !== 'chairman' && employee.role !== 'executive_assistant' && employee.role !== 'team_leader';
}

function employeePinnedInDirectory(employee: Employee) {
  return employee.role === 'chairman' || employee.role === 'executive_assistant';
}

function employeeDirectorySort(left: Employee, right: Employee) {
  const roleRank = (employee: Employee) => {
    if (employee.role === 'chairman') return 0;
    if (employee.role === 'executive_assistant') return 1;
    if (employee.role === 'team_leader') return 2;
    return 3;
  };
  const rankDiff = roleRank(left) - roleRank(right);
  if (rankDiff !== 0) return rankDiff;
  return (left.name || left.id).localeCompare(right.name || right.id, 'zh-Hans-CN');
}

function modelOptionValue(option: ModelOption) {
  const providerName = option.providerName?.trim();
  const modelName = (option.modelId || option.id)?.trim();
  if (!modelName) return '';
  return providerName && !modelName.includes('/') ? `${providerName}/${modelName}` : modelName;
}

function memoryCategoryLabel(category?: string) {
  switch (category) {
    case 'current':
      return '当前头脑';
    case 'index':
      return '索引';
    case 'history':
      return '历程';
    case 'topic':
      return '主题';
    case 'episode':
      return '事件';
    case 'fact':
      return '事实';
    case 'skill':
      return '技能';
    case 'archive':
      return '归档';
    case 'raw':
      return '原始证据';
    default:
      return '记忆';
  }
}

type MemoryHistoryEntry = {
  id: string;
  sourcePath: string;
  title: string;
  kind: string;
  runId: string;
  details: string[];
  nodes: string[];
  rawRefs: string[];
};

type RawEvidenceView = {
  loading?: boolean;
  message?: Message;
  error?: string;
};

type MemoryTab = 'history' | 'files' | 'graph';

export type EmployeeDetailTab = 'basic' | 'capability' | 'chat' | 'memory';

type CapabilityTab = 'tools' | 'skills' | 'mcp';

const CUSTOM_APPEARANCE_CANVAS_SIZE = 512;

type CustomAppearanceCrop = {
  zoom: number;
  x: number;
  y: number;
};

function loadImageElement(src: string) {
  return new Promise<HTMLImageElement>((resolve, reject) => {
    const image = new Image();
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error('图片加载失败'));
    image.src = src;
  });
}

async function cropCustomAppearanceImage(src: string, crop: CustomAppearanceCrop) {
  const image = await loadImageElement(src);
  const canvas = document.createElement('canvas');
  canvas.width = CUSTOM_APPEARANCE_CANVAS_SIZE;
  canvas.height = CUSTOM_APPEARANCE_CANVAS_SIZE;
  const context = canvas.getContext('2d');
  if (!context) {
    throw new Error('当前浏览器不支持图片裁剪');
  }
  context.clearRect(0, 0, canvas.width, canvas.height);
  const baseScale = Math.max(canvas.width / image.width, canvas.height / image.height);
  const scale = baseScale * crop.zoom;
  const drawWidth = image.width * scale;
  const drawHeight = image.height * scale;
  const drawX = (canvas.width - drawWidth) / 2 + (crop.x / 100) * (canvas.width / 2);
  const drawY = (canvas.height - drawHeight) / 2 + (crop.y / 100) * (canvas.height / 2);
  context.imageSmoothingEnabled = true;
  context.imageSmoothingQuality = 'high';
  context.drawImage(image, drawX, drawY, drawWidth, drawHeight);
  return canvas.toDataURL('image/png');
}

type Props = {
  onClose: () => void;
  initialTab?: EmployeeDetailTab;
  decorationTheme?: string;
  selectedConversationId?: string;
  selectedAgentId?: string;
  messageNoticeSummary?: MessageNoticeSummary | null;
  chatPanel?: ReactNode;
  onEmployeeUpdated?: (employee: Employee) => void;
  onSelectEmployeeChat?: (employee: Employee) => void;
  onSelectGroupChat?: (conversationId: string) => void;
  onClearMessageNotices?: () => void;
};

function NoticeBadge({ count }: { count: number }) {
  if (count <= 0) return null;
  return <span className="notice-badge" aria-label={`${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

export function EmployeeManagementPanel({
  onClose,
  initialTab = 'basic',
  decorationTheme = 'classic',
  selectedConversationId = '',
  selectedAgentId = '',
  messageNoticeSummary,
  chatPanel,
  onEmployeeUpdated,
  onSelectEmployeeChat,
  onSelectGroupChat,
  onClearMessageNotices,
}: Props) {
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [modelOptions, setModelOptions] = useState<string[]>([]);
  const [agentConfigs, setAgentConfigs] = useState<AgentConfig[]>([]);
  const [toolOptions, setToolOptions] = useState<ToolOption[]>([]);
  const [skillOptions, setSkillOptions] = useState<SkillOption[]>([]);
  const [mcpServers, setMcpServers] = useState<McpServerSettings[]>([]);
  const [busyEmployeeId, setBusyEmployeeId] = useState('');
  const [selectedEmployeeId, setSelectedEmployeeId] = useState('');
  const [selectedDirectoryGroupId, setSelectedDirectoryGroupId] = useState('');
  const [expandedDirectoryProjects, setExpandedDirectoryProjects] = useState<Set<string>>(() => new Set());
  const [expandedDirectoryTeams, setExpandedDirectoryTeams] = useState<Set<string>>(() => new Set());
  const [activeTab, setActiveTab] = useState<EmployeeDetailTab>(initialTab);
  const [memoryTab, setMemoryTab] = useState<MemoryTab>('history');
  const [employeeMemory, setEmployeeMemory] = useState<EmployeeMemory | null>(null);
  const [memoryLoading, setMemoryLoading] = useState(false);
  const [memoryError, setMemoryError] = useState('');
  const [selectedMemoryPath, setSelectedMemoryPath] = useState('');
  const [modelDraft, setModelDraft] = useState('');
  const [renameDialogOpen, setRenameDialogOpen] = useState(false);
  const [nameDraft, setNameDraft] = useState('');
  const [appearanceDialogOpen, setAppearanceDialogOpen] = useState(false);
  const [appearanceSelectionKind, setAppearanceSelectionKind] = useState<'preset' | 'custom'>('preset');
  const [appearanceDraft, setAppearanceDraft] = useState('');
  const [customAppearanceDraft, setCustomAppearanceDraft] = useState('');
  const [customAppearanceFileName, setCustomAppearanceFileName] = useState('');
  const [customAppearanceSource, setCustomAppearanceSource] = useState('');
  const [customAppearanceCrop, setCustomAppearanceCrop] = useState<CustomAppearanceCrop>({ zoom: 1, x: 0, y: 0 });
  const [customAppearanceCropBusy, setCustomAppearanceCropBusy] = useState(false);
  const [appearanceSuccessEmployeeName, setAppearanceSuccessEmployeeName] = useState('');
  const [capabilityDialogOpen, setCapabilityDialogOpen] = useState(false);
  const [capabilityTab, setCapabilityTab] = useState<CapabilityTab>('tools');
  const [toolboxDraft, setToolboxDraft] = useState<AgentToolboxConfig>(() => emptyToolbox());
  const [toolboxUseDefault, setToolboxUseDefault] = useState(true);
  const [rawEvidenceById, setRawEvidenceById] = useState<Record<string, RawEvidenceView>>({});

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError('');
    listEmployees()
      .then((items) => {
        if (cancelled) return;
        const next = items || [];
        setEmployees(next);
        setSelectedEmployeeId((current) => {
          if (current && next.some((employee) => employee.id === current)) return current;
          const preferred = employeePreferredSelectionId(next, selectedConversationId, selectedAgentId);
          return preferred || '';
        });
      })
      .catch((caught) => {
        if (!cancelled) setError(caught instanceof Error ? caught.message : String(caught));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    listAllModelOptions()
      .then((items) => {
        if (cancelled) return;
        setModelOptions([...new Set((items || []).map(modelOptionValue).filter(Boolean))]);
      })
      .catch(() => {
        if (!cancelled) setModelOptions([]);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    loadAgentSettings()
      .then((settings) => {
        if (!cancelled) setAgentConfigs(settings.items || []);
      })
      .catch(() => {
        if (!cancelled) setAgentConfigs([]);
      });
    listToolOptions()
      .then((items) => {
        if (!cancelled) setToolOptions(items || []);
      })
      .catch(() => {
        if (!cancelled) setToolOptions([]);
      });
    listSkills()
      .then((items) => {
        if (!cancelled) setSkillOptions((items || []).filter((item) => !item.disableModelInvocation));
      })
      .catch(() => {
        if (!cancelled) setSkillOptions([]);
      });
    loadMcpSettings()
      .then((settings) => {
        if (!cancelled) setMcpServers(settings.servers || []);
      })
      .catch(() => {
        if (!cancelled) setMcpServers([]);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const selectedEmployee = employees.find((employee) => employee.id === selectedEmployeeId) || null;
  const selectedEmployeeDirectoryIndex = selectedEmployee ? Math.max(1, employees.findIndex((item) => item.id === selectedEmployee.id) + 1) : 1;
  const customAppearanceCropStyle = {
    '--crop-zoom': customAppearanceCrop.zoom,
    '--crop-x': `${customAppearanceCrop.x}%`,
    '--crop-y': `${customAppearanceCrop.y}%`,
  } as CSSProperties;
  const selectedAgentConfig = selectedEmployee ? agentConfigs.find((config) => config.id === selectedEmployee.agentType) || null : null;
  const effectiveToolbox = selectedEmployee ? employeeEffectiveToolbox(selectedEmployee, selectedAgentConfig) : emptyToolbox();
  const toolboxOverridden = Boolean(selectedEmployee?.toolboxOverride);
  const capabilityTotals = {
    tools: Math.max(toolOptions.length, effectiveToolbox.tools.length),
    skills: Math.max(skillOptions.length, effectiveToolbox.skills.length),
    mcp: Math.max(mcpServers.length, effectiveToolbox.mcpServers.length),
  };
  const capabilityCounts = {
    tools: toolOptions.length > 0 ? toolOptions.filter((tool) => toolboxToolSelected(effectiveToolbox, tool)).length : capabilityCount(effectiveToolbox.tools, capabilityTotals.tools),
    skills: capabilityCount(effectiveToolbox.skills, capabilityTotals.skills),
    mcp: capabilityCount(effectiveToolbox.mcpServers, capabilityTotals.mcp),
  };

  useEffect(() => {
    setActiveTab(initialTab);
  }, [initialTab]);

  useEffect(() => {
    setModelDraft(selectedEmployee?.modelName || '');
  }, [selectedEmployee?.id, selectedEmployee?.modelName]);

  useEffect(() => {
    setAppearanceDialogOpen(false);
    setAppearanceDraft(selectedEmployee ? selectedEmployeeCurrentAppearance(selectedEmployee, selectedEmployeeDirectoryIndex) : '');
  }, [selectedEmployee?.id, selectedEmployee?.appearance, selectedEmployeeDirectoryIndex]);

  useEffect(() => {
    setCapabilityDialogOpen(false);
    setCapabilityTab('tools');
    setToolboxUseDefault(!selectedEmployee?.toolboxOverride);
    setToolboxDraft(cloneToolbox(effectiveToolbox));
  }, [selectedEmployee?.id, selectedEmployee?.toolboxOverride, selectedAgentConfig?.id, agentConfigs.length]);

  useEffect(() => {
    setEmployeeMemory(null);
    setMemoryError('');
    setSelectedMemoryPath('');
    setMemoryTab('history');
    setRawEvidenceById({});
  }, [selectedEmployee?.id]);

  useEffect(() => {
    if (!selectedEmployee || activeTab !== 'memory' || employeeMemory?.employee.id === selectedEmployee.id || memoryLoading) {
      return;
    }
    void loadSelectedEmployeeMemory(selectedEmployee);
  }, [activeTab, selectedEmployee?.id]);

  const visibleEmployees = employees;
  const pinnedDirectoryEmployees = visibleEmployees
    .filter(employeePinnedInDirectory)
    .sort(employeeDirectorySort);
  const employeeDirectoryProjects = useMemo(() => {
    type TeamGroup = { key: string; label: string; teamId: string; conversationId: string; employees: Employee[] };
    type ProjectGroup = { key: string; label: string; detail: string; teams: TeamGroup[]; teamMap: Map<string, TeamGroup> };
    const projects = new Map<string, ProjectGroup>();
    visibleEmployees.filter((employee) => !employeePinnedInDirectory(employee)).forEach((employee) => {
      const projectKey = employeeDirectoryProjectKey(employee);
      const project = projects.get(projectKey) || {
        key: projectKey,
        label: employeeDirectoryProjectName(employee),
        detail: employeeDirectoryProjectPath(employee),
        teams: [],
        teamMap: new Map<string, TeamGroup>(),
      };
      const teamKey = employeeDirectoryTeamKey(employee);
      const team = project.teamMap.get(teamKey) || {
        key: teamKey,
        label: employeeDirectoryTeamName(employee),
        teamId: employee.teamId?.trim() || '',
        conversationId: employee.conversationId,
        employees: [],
      };
      team.employees.push(employee);
      if (!project.teamMap.has(teamKey)) {
        project.teamMap.set(teamKey, team);
        project.teams.push(team);
      }
      projects.set(projectKey, project);
    });
    return Array.from(projects.values())
      .map(({ teamMap: _teamMap, ...project }) => ({
        ...project,
        teams: project.teams
          .map((team) => ({ ...team, employees: team.employees.sort(employeeDirectorySort) }))
          .sort((left, right) => left.label.localeCompare(right.label, 'zh-Hans-CN') || left.key.localeCompare(right.key, 'zh-Hans-CN')),
      }))
      .sort((left, right) => left.label.localeCompare(right.label, 'zh-Hans-CN') || left.detail.localeCompare(right.detail, 'zh-Hans-CN'));
  }, [visibleEmployees]);
  const directoryGroupKeys = employeeDirectoryProjects
    .flatMap((project) => [project.key, ...project.teams.map((team) => team.key)])
    .join('\n');
  const activeDirectoryGroupId = selectedDirectoryGroupId || (selectedAgentId === GROUP_CHAT_ID ? selectedConversationId : '');
  const groupChatSelected = Boolean(activeDirectoryGroupId);
  const activeDirectoryTeam = employeeDirectoryProjects
    .flatMap((project) => project.teams.map((team) => ({ ...team, project })))
    .find((team) => team.conversationId === activeDirectoryGroupId) || null;
  const noticeCountForGroup = (conversationId: string) => messageNoticeSummary?.conversationTargetUnread?.[conversationId] || 0;
  const noticeCountForEmployee = (employee: Employee) => {
    const targetId = employee.participantId || employee.id;
    return messageNoticeSummary?.conversationAgentTargetUnread?.[employee.conversationId]?.[targetId] || 0;
  };
  const noticeCountForDirectoryTeam = (team: { conversationId: string; employees: Employee[] }) => (
    noticeCountForGroup(team.conversationId) +
    team.employees.reduce((total, employee) => total + noticeCountForEmployee(employee), 0)
  );
  const noticeCountForDirectoryProject = (project: { teams: { conversationId: string; employees: Employee[] }[] }) => (
    project.teams.reduce((total, team) => total + noticeCountForDirectoryTeam(team), 0)
  );
  const clearNoticeButton = employeeNoticeClearButtonState(messageNoticeSummary);
  const historyFiles = useMemo(() => employeeMemory?.historyFiles || employeeMemory?.files.filter((file) => file.category === 'history') || [], [employeeMemory]);
  const memoryFiles = useMemo(() => employeeMemory?.memoryFiles || employeeMemory?.files.filter((file) => file.category !== 'history') || [], [employeeMemory]);
  const visibleMemoryFiles = memoryTab === 'history' ? historyFiles : memoryFiles;
  const selectedMemoryFile = visibleMemoryFiles.find((file) => file.path === selectedMemoryPath) || visibleMemoryFiles[0] || null;
  const selectedHistoryEntries = useMemo(() => (selectedMemoryFile ? parseMemoryHistoryEntries(selectedMemoryFile) : []), [selectedMemoryFile]);

  useEffect(() => {
    if (!selectedMemoryPath || !visibleMemoryFiles.some((file) => file.path === selectedMemoryPath)) {
      setSelectedMemoryPath(visibleMemoryFiles[0]?.path || '');
    }
  }, [memoryTab, visibleMemoryFiles, selectedMemoryPath]);

  useEffect(() => {
    if (activeTab !== 'chat') return;
    if (!employees.length || !selectedConversationId) return;
    if (selectedAgentId === GROUP_CHAT_ID) {
      setSelectedDirectoryGroupId(selectedConversationId);
      return;
    }
    const preferred = employeePreferredSelectionId(employees, selectedConversationId, selectedAgentId);
    if (!preferred) return;
    setSelectedDirectoryGroupId('');
    setSelectedEmployeeId(preferred);
  }, [activeTab, employees, selectedAgentId, selectedConversationId]);

  useEffect(() => {
    if (selectedEmployee && employeeChatSelectionNeedsSync(activeTab, selectedEmployee, groupChatSelected, selectedConversationId, selectedAgentId)) {
      onSelectEmployeeChat?.(selectedEmployee);
    }
  }, [activeTab, groupChatSelected, onSelectEmployeeChat, selectedAgentId, selectedConversationId, selectedEmployee]);

  useEffect(() => {
    if (!directoryGroupKeys) return;
    setExpandedDirectoryProjects((current) => {
      const next = new Set(current);
      employeeDirectoryProjects.forEach((project) => next.add(project.key));
      return next;
    });
    setExpandedDirectoryTeams((current) => {
      const next = new Set(current);
      employeeDirectoryProjects.forEach((project) => {
        project.teams.forEach((team) => next.add(team.key));
      });
      return next;
    });
  }, [directoryGroupKeys]);

  useEffect(() => {
    const selected = employees.find((employee) => employee.id === selectedEmployeeId);
    if (!selected || employeePinnedInDirectory(selected)) return;
    const projectKey = employeeDirectoryProjectKey(selected);
    const key = employeeDirectoryTeamKey(selected);
    setExpandedDirectoryProjects((current) => {
      if (current.has(projectKey)) return current;
      const next = new Set(current);
      next.add(projectKey);
      return next;
    });
    setExpandedDirectoryTeams((current) => {
      if (current.has(key)) return current;
      const next = new Set(current);
      next.add(key);
      return next;
    });
  }, [employees, selectedEmployeeId]);

  function toggleDirectoryProject(projectKey: string) {
    setExpandedDirectoryProjects((current) => {
      const next = new Set(current);
      if (next.has(projectKey)) {
        next.delete(projectKey);
      } else {
        next.add(projectKey);
      }
      return next;
    });
  }

  function toggleDirectoryTeam(teamKey: string) {
    setExpandedDirectoryTeams((current) => {
      const next = new Set(current);
      if (next.has(teamKey)) {
        next.delete(teamKey);
      } else {
        next.add(teamKey);
      }
      return next;
    });
  }

  function openDirectoryGroupChat(conversationId: string) {
    if (!conversationId) return;
    setSelectedDirectoryGroupId(conversationId);
    setActiveTab('chat');
    onSelectGroupChat?.(conversationId);
  }

  function selectDirectoryEmployee(employee: Employee) {
    setSelectedDirectoryGroupId('');
    setSelectedEmployeeId(employee.id);
    onSelectEmployeeChat?.(employee);
  }

  async function saveEmployeeModel(employee: Employee, modelName: string) {
    setBusyEmployeeId(employee.id);
    setError('');
    try {
      const updated = await updateEmployeeModel(employee.id, modelName);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  function openCapabilityDialog(tab: CapabilityTab) {
    if (!selectedEmployee) return;
    setCapabilityTab(tab);
    setToolboxUseDefault(!selectedEmployee.toolboxOverride);
    setToolboxDraft(cloneToolbox(employeeEffectiveToolbox(selectedEmployee, selectedAgentConfig)));
    setCapabilityDialogOpen(true);
  }

  function toggleToolboxItem(kind: CapabilityTab, name: string) {
    const trimmed = name.trim();
    if (!trimmed) return;
    const tool = kind === 'tools' ? toolOptions.find((item) => item.name === trimmed) : undefined;
    if (tool?.required) return;
    setToolboxUseDefault(false);
    setToolboxDraft((current) => {
      const next = cloneToolbox(current);
      const key = capabilityToolboxKey(kind);
      if (kind === 'tools') {
        const disabled = new Set(next.disabledTools || []);
        const list = next.tools.includes('*') ? capabilityCandidateNames(kind) : next.tools;
        if (toolboxToolSelected(next, tool)) {
          next.tools = list.filter((item) => item !== trimmed);
          disabled.add(trimmed);
        } else {
          disabled.delete(trimmed);
          next.tools = list.includes(trimmed) ? list : [...list, trimmed];
        }
        next.disabledTools = [...disabled];
        return next;
      }
      if (kind === 'skills') {
        const list = next.skills.includes('*') ? capabilityCandidateNames(kind) : next.skills;
        next.skills = list.includes(trimmed) ? list.filter((item) => item !== trimmed) : [...list, trimmed];
        return next;
      }
      const list = next.mcpServers.includes('*') ? capabilityCandidateNames(kind) : next.mcpServers;
      next.mcpServers = list.includes(trimmed) ? list.filter((item) => item !== trimmed) : [...list, trimmed];
      return next;
    });
  }

  function toggleToolboxGroup(groupId: string, enabled: boolean) {
    setToolboxUseDefault(false);
    setToolboxDraft((current) => {
      const next = cloneToolbox(current);
      const groups = new Set(next.toolGroups || []);
      const disabled = new Set(next.disabledTools || []);
      const groupTools = toolOptions.filter((tool) => tool.groupId === groupId);
      if (enabled) {
        groups.add(groupId);
        groupTools.forEach((tool) => disabled.delete(tool.name));
      } else {
        groups.delete(groupId);
        groupTools.forEach((tool) => {
          if (!tool.required) {
            disabled.add(tool.name);
          }
        });
      }
      next.toolGroups = [...groups];
      next.disabledTools = [...disabled];
      return next;
    });
  }

  function capabilityCandidateNames(kind: CapabilityTab) {
    if (kind === 'tools') return toolOptions.map((tool) => tool.name).filter(Boolean);
    if (kind === 'skills') return skillOptions.map((skill) => skill.name).filter(Boolean);
    return mcpServers.map((server) => server.name).filter(Boolean);
  }

  function restoreToolboxDefault() {
    setToolboxUseDefault(true);
    setToolboxDraft(cloneToolbox(selectedAgentConfig?.toolbox || emptyToolbox()));
  }

  async function saveEmployeeToolboxConfig(employee: Employee) {
    setBusyEmployeeId(employee.id);
    setError('');
    try {
      const updated = await updateEmployeeToolbox(employee.id, toolboxUseDefault ? null : normalizeToolbox(toolboxDraft));
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      onEmployeeUpdated?.(updated);
      setCapabilityDialogOpen(false);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  function openAppearanceDialog(employee: Employee) {
    setAppearanceDraft(selectedEmployeeCurrentAppearance(employee, selectedEmployeeDirectoryIndex));
    setAppearanceSelectionKind(employee.customAppearanceImage ? 'custom' : 'preset');
    setCustomAppearanceDraft(employee.customAppearanceImage || '');
    setCustomAppearanceFileName(employee.customAppearanceImage ? '当前自定义图片' : '');
    setCustomAppearanceSource('');
    setCustomAppearanceCrop({ zoom: 1, x: 0, y: 0 });
    setCustomAppearanceCropBusy(false);
    setAppearanceSuccessEmployeeName('');
    setAppearanceDialogOpen(true);
  }

  function openRenameDialog(employee: Employee) {
    setNameDraft(employee.name || '');
    setRenameDialogOpen(true);
  }

  async function saveEmployeeName(employee: Employee) {
    const nextName = nameDraft.trim();
    if (!nextName || nextName === (employee.name || '').trim()) {
      setRenameDialogOpen(false);
      return;
    }
    setBusyEmployeeId(employee.id);
    setError('');
    const optimisticEmployee = { ...employee, name: nextName };
    setEmployees((current) => current.map((item) => (item.id === employee.id ? { ...item, name: nextName } : item)));
    onEmployeeUpdated?.(optimisticEmployee);
    try {
      const updated = await updateEmployeeName(employee.id, nextName);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      onEmployeeUpdated?.(updated);
      setRenameDialogOpen(false);
    } catch (caught) {
      setEmployees((current) => current.map((item) => (item.id === employee.id ? employee : item)));
      onEmployeeUpdated?.(employee);
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  async function saveEmployeeAppearance(employee: Employee) {
    if (appearanceSelectionKind === 'custom') {
      await saveEmployeeCustomAppearance(employee);
      return;
    }
    const nextAppearance = appearanceDraft.trim();
    if (!nextAppearance || (nextAppearance === selectedEmployeeCurrentAppearance(employee, selectedEmployeeDirectoryIndex) && !employee.customAppearanceImage)) {
      setAppearanceDialogOpen(false);
      return;
    }
    setBusyEmployeeId(employee.id);
    setError('');
    const optimisticEmployee = employeeWithAppearance(employee, nextAppearance);
    setEmployees((current) => current.map((item) => (item.id === employee.id ? employeeWithAppearance(item, nextAppearance) : item)));
    onEmployeeUpdated?.(optimisticEmployee);
    try {
      const updated = await updateEmployeeAppearance(employee.id, nextAppearance);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      onEmployeeUpdated?.(updated);
      setAppearanceDialogOpen(false);
      setAppearanceSuccessEmployeeName(updated.name || updated.id);
    } catch (caught) {
      setEmployees((current) => current.map((item) => (item.id === employee.id ? employee : item)));
      onEmployeeUpdated?.(employee);
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  function selectCustomAppearanceFile(file: File | null) {
    if (!file) return;
    if (!file.type.startsWith('image/')) {
      setError('请选择有效的图片文件');
      return;
    }
    if (file.size > 8 * 1024 * 1024) {
      setError('自定义形象原图不能超过 8MB');
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      const value = typeof reader.result === 'string' ? reader.result : '';
      if (!value.startsWith('data:image/')) {
        setError('请选择有效的图片文件');
        return;
      }
      setError('');
      setCustomAppearanceSource(value);
      setCustomAppearanceDraft('');
      setCustomAppearanceFileName(file.name || '已选择图片');
      setCustomAppearanceCrop({ zoom: 1, x: 0, y: 0 });
      setAppearanceSelectionKind('preset');
    };
    reader.onerror = () => setError('读取图片失败');
    reader.readAsDataURL(file);
  }

  function updateCustomAppearanceCrop(patch: Partial<CustomAppearanceCrop>) {
    setCustomAppearanceCrop((current) => ({ ...current, ...patch }));
    setCustomAppearanceDraft('');
    setAppearanceSelectionKind('preset');
  }

  async function applyCustomAppearanceCrop() {
    if (!customAppearanceSource) return;
    setCustomAppearanceCropBusy(true);
    setError('');
    try {
      const cropped = await cropCustomAppearanceImage(customAppearanceSource, customAppearanceCrop);
      setCustomAppearanceDraft(cropped);
      setAppearanceSelectionKind('custom');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setCustomAppearanceCropBusy(false);
    }
  }

  async function saveEmployeeCustomAppearance(employee: Employee) {
    if (!customAppearanceDraft.trim()) {
      return;
    }
    setBusyEmployeeId(employee.id);
    setError('');
    const optimisticEmployee = { ...employee, customAppearanceImage: customAppearanceDraft };
    setEmployees((current) => current.map((item) => (item.id === employee.id ? { ...item, customAppearanceImage: customAppearanceDraft } : item)));
    onEmployeeUpdated?.(optimisticEmployee);
    try {
      const updated = await updateEmployeeCustomAppearanceImage(employee.id, customAppearanceDraft);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      onEmployeeUpdated?.(updated);
      setAppearanceDialogOpen(false);
      setAppearanceSuccessEmployeeName(updated.name || updated.id);
    } catch (caught) {
      setEmployees((current) => current.map((item) => (item.id === employee.id ? employee : item)));
      onEmployeeUpdated?.(employee);
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  async function deleteEmployeeCustomAppearance(employee: Employee) {
    if (!customAppearanceDraft.trim() && !employee.customAppearanceImage) {
      return;
    }
    setBusyEmployeeId(employee.id);
    setError('');
    const optimisticEmployee = { ...employee, customAppearanceImage: '' };
    setCustomAppearanceDraft('');
    setCustomAppearanceSource('');
    setCustomAppearanceFileName('');
    setAppearanceSelectionKind('preset');
    setEmployees((current) => current.map((item) => (item.id === employee.id ? { ...item, customAppearanceImage: '' } : item)));
    onEmployeeUpdated?.(optimisticEmployee);
    try {
      const updated = await updateEmployeeCustomAppearanceImage(employee.id, '');
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      onEmployeeUpdated?.(updated);
    } catch (caught) {
      setCustomAppearanceDraft(employee.customAppearanceImage || '');
      setCustomAppearanceFileName(employee.customAppearanceImage ? '当前自定义图片' : '');
      setAppearanceSelectionKind(employee.customAppearanceImage ? 'custom' : 'preset');
      setEmployees((current) => current.map((item) => (item.id === employee.id ? employee : item)));
      onEmployeeUpdated?.(employee);
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  async function changeEmployeeGender(employee: Employee) {
    const currentGender = employeeCurrentGender(employee) === 'female' ? 'female' : 'male';
    const nextGender = currentGender === 'female' ? 'male' : 'female';
    setBusyEmployeeId(employee.id);
    setError('');
    try {
      const updated = await updateEmployeeGender(employee.id, nextGender);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      onEmployeeUpdated?.(updated);
      setAppearanceDraft(selectedEmployeeCurrentAppearance(updated, selectedEmployeeDirectoryIndex));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  async function dismissEmployee(employee: Employee) {
    if (!employeeCanBeDismissed(employee)) {
      return;
    }
    if (!window.confirm(`确定开除“${employee.name || employee.id}”吗？该员工会从当前团队会话中移除。`)) {
      return;
    }
    setBusyEmployeeId(employee.id);
    setError('');
    try {
      const updated = await fireEmployee(employee.id);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  async function loadSelectedEmployeeMemory(employee: Employee) {
    setMemoryLoading(true);
    setMemoryError('');
    try {
      const memory = await loadEmployeeMemory(employee.id);
      setEmployeeMemory(memory);
      const nextHistory = memory.historyFiles || memory.files.filter((file) => file.category === 'history');
      const nextMemory = memory.memoryFiles || memory.files.filter((file) => file.category !== 'history');
      const nextFiles = memoryTab === 'history' ? nextHistory : nextMemory;
      setSelectedMemoryPath(nextFiles[0]?.path || '');
    } catch (caught) {
      setMemoryError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setMemoryLoading(false);
    }
  }

  function openMemoryTab() {
    setActiveTab('memory');
    if (!groupChatSelected && selectedEmployee) {
      void loadSelectedEmployeeMemory(selectedEmployee);
    }
  }

  function openChatTab() {
    setActiveTab('chat');
    if (groupChatSelected) {
      onSelectGroupChat?.(activeDirectoryGroupId);
      return;
    }
    if (selectedEmployee) {
      onSelectEmployeeChat?.(selectedEmployee);
    }
  }

  function employeeMeta(employee: Employee) {
    return [employee.id, employee.title || employee.agentType, employee.teamName].filter(Boolean).join(' / ');
  }

  function openMemoryNode(path: string) {
    const memoryFile = memoryFiles.find((file) => file.path === path);
    const historyFile = historyFiles.find((file) => file.path === path);
    const targetFile = memoryFile || historyFile;
    if (!targetFile) {
      return;
    }
    setMemoryTab(targetFile.category === 'history' ? 'history' : 'files');
    setSelectedMemoryPath(path);
  }

  function graphNodeCanOpen(node: EmployeeMemoryGraphNode) {
    return node.category === 'raw' || memoryFiles.some((file) => file.path === node.id) || historyFiles.some((file) => file.path === node.id);
  }

  function openGraphNode(node: EmployeeMemoryGraphNode) {
    if (node.category === 'raw') {
      void loadRawEvidence(node.id.slice(4));
      return;
    }
    openMemoryNode(node.id);
  }

  async function loadRawEvidence(messageId: string) {
    if (!selectedEmployee || rawEvidenceById[messageId]?.loading) {
      return;
    }
    if (rawEvidenceById[messageId]?.message) {
      setRawEvidenceById((current) => ({ ...current, [messageId]: {} }));
      return;
    }
    setRawEvidenceById((current) => ({ ...current, [messageId]: { loading: true } }));
    try {
      const message = await loadEmployeeRawMemory(selectedEmployee.id, messageId);
      setRawEvidenceById((current) => ({ ...current, [messageId]: { message } }));
    } catch (caught) {
      setRawEvidenceById((current) => ({
        ...current,
        [messageId]: { error: caught instanceof Error ? caught.message : String(caught) },
      }));
    }
  }

  function renderMemoryFileBrowser(files: EmployeeMemoryFile[]) {
    if (memoryLoading) {
      return <div className="team-empty-state">正在读取记忆目录...</div>;
    }
    if (memoryError) {
      return <div className="team-empty-state">读取记忆失败：{memoryError}</div>;
    }
    if (!employeeMemory) {
      return <div className="team-empty-state">选择员工后读取记忆。</div>;
    }
    if (files.length === 0) {
      return <div className="team-empty-state">记忆目录尚未生成文件。</div>;
    }
    return (
      <div className="employee-memory-browser">
        <nav className="employee-memory-file-list" aria-label={memoryTab === 'history' ? '记忆历程文件' : '记忆文件目录'}>
          {files.map((file) => (
            <button
              key={file.path}
              type="button"
              className={file.path === selectedMemoryFile?.path ? 'active' : ''}
              onClick={() => setSelectedMemoryPath(file.path)}
            >
              <strong>{file.path}</strong>
              <span>{memoryCategoryLabel(file.category)} · {file.size} B</span>
            </button>
          ))}
        </nav>
        <article className="employee-memory-file-view">
          <header>
            <strong>{selectedMemoryFile?.path || '-'}</strong>
            <span>{selectedMemoryFile?.modifiedAt ? new Date(selectedMemoryFile.modifiedAt).toLocaleString() : '-'}</span>
          </header>
          <pre>{selectedMemoryFile?.content || ''}</pre>
        </article>
      </div>
    );
  }

  function renderMemoryHistory() {
    if (memoryLoading) {
      return <div className="team-empty-state">正在读取记忆历程...</div>;
    }
    if (memoryError) {
      return <div className="team-empty-state">读取记忆失败：{memoryError}</div>;
    }
    if (!employeeMemory) {
      return <div className="team-empty-state">选择员工后读取记忆。</div>;
    }
    if (historyFiles.length === 0) {
      return <div className="team-empty-state">还没有记忆历程记录。</div>;
    }
    return (
      <div className="employee-memory-history">
        <nav className="employee-memory-file-list" aria-label="记忆历程文件">
          {historyFiles.map((file) => (
            <button
              key={file.path}
              type="button"
              className={file.path === selectedMemoryFile?.path ? 'active' : ''}
              onClick={() => setSelectedMemoryPath(file.path)}
            >
              <strong>{file.path}</strong>
              <span>{memoryCategoryLabel(file.category)} · {file.size} B</span>
            </button>
          ))}
        </nav>
        <section className="employee-memory-timeline" aria-label="记忆历程时间线">
          <header>
            <strong>{selectedMemoryFile?.path || 'history/'}</strong>
            <span>{selectedHistoryEntries.length} 条记录</span>
          </header>
          {selectedHistoryEntries.length === 0 && <div className="team-empty-state">这个历程文件还没有结构化记录。</div>}
          {selectedHistoryEntries.map((entry) => (
            <article key={entry.id} className="employee-memory-history-entry">
              <div className="employee-memory-history-marker" aria-hidden="true" />
              <div className="employee-memory-history-card">
                <header>
                  <strong>{entry.title}</strong>
                  <span>{memoryHistoryKindLabel(entry.kind)}</span>
                </header>
                {entry.runId && <p className="employee-memory-history-run">run：{entry.runId}</p>}
                {entry.details.length > 0 && (
                  <ul>
                    {entry.details.map((detail) => (
                      <li key={detail}>{detail}</li>
                    ))}
                  </ul>
                )}
                {entry.nodes.length > 0 && (
                  <div className="employee-memory-chip-row" aria-label="相关记忆节点">
                    {entry.nodes.map((node) => (
                      <button
                        key={node}
                        type="button"
                        onClick={() => openMemoryNode(node)}
                        disabled={!memoryFiles.some((file) => file.path === node)}
                        title={memoryFiles.some((file) => file.path === node) ? '查看记忆文件' : '当前目录没有这个文件'}
                      >
                        {node}
                      </button>
                    ))}
                  </div>
                )}
                {entry.rawRefs.length > 0 && (
                  <div className="employee-memory-raw-row" aria-label="原始证据">
                    {entry.rawRefs.map((raw) => (
                      <button
                        key={raw}
                        type="button"
                        onClick={() => loadRawEvidence(raw)}
                        aria-expanded={Boolean(rawEvidenceById[raw]?.message || rawEvidenceById[raw]?.error)}
                      >
                        {rawEvidenceById[raw]?.loading ? '读取中' : `raw:${raw}`}
                      </button>
                    ))}
                  </div>
                )}
                {entry.rawRefs.map((raw) => renderRawEvidence(raw, rawEvidenceById[raw]))}
              </div>
            </article>
          ))}
        </section>
      </div>
    );
  }

  function renderMemoryGraph() {
    if (memoryLoading) {
      return <div className="team-empty-state">正在读取记忆图谱...</div>;
    }
    if (memoryError) {
      return <div className="team-empty-state">读取记忆失败：{memoryError}</div>;
    }
    if (!employeeMemory) {
      return <div className="team-empty-state">选择员工后读取记忆。</div>;
    }
    if (employeeMemory.graph.nodes.length === 0) {
      return <div className="team-empty-state">记忆目录尚未形成图谱。</div>;
    }
    const layoutNodes = buildMemoryGraphLayout(employeeMemory.graph.nodes);
    const layoutByID = new Map(layoutNodes.map((node) => [node.id, node]));
    const categoryCounts = employeeMemory.graph.nodes.reduce<Record<string, number>>((counts, node) => {
      counts[node.category] = (counts[node.category] || 0) + 1;
      return counts;
    }, {});
    const orderedNodes = [...employeeMemory.graph.nodes].sort(compareMemoryGraphNodes);
    const rawNodes = orderedNodes.filter((node) => node.category === 'raw');
    return (
      <div className="employee-memory-graph">
        <section className="employee-memory-graph-canvas" aria-label="记忆图谱">
          <svg viewBox="0 0 900 540" role="img" aria-label={`${employeeMemory.employee.name || employeeMemory.employee.id} 的记忆图谱`}>
            <g className="employee-memory-graph-edges">
              {employeeMemory.graph.edges.map((edge) => {
                const from = layoutByID.get(edge.from);
                const to = layoutByID.get(edge.to);
                if (!from || !to) return null;
                return (
                  <line
                    key={`${edge.from}:${edge.to}:${edge.type}`}
                    className={edge.type === 'raw' ? 'raw' : ''}
                    x1={from.x}
                    y1={from.y}
                    x2={to.x}
                    y2={to.y}
                  />
                );
              })}
            </g>
            <g className="employee-memory-graph-nodes">
              {layoutNodes.map((node) => {
                const canOpen = graphNodeCanOpen(node);
                return (
                  <g
                    key={node.id}
                    className={`employee-memory-graph-node category-${node.category}${canOpen ? ' clickable' : ''}`}
                    role={canOpen ? 'button' : 'img'}
                    tabIndex={canOpen ? 0 : undefined}
                    aria-label={`${memoryCategoryLabel(node.category)}：${node.id}`}
                    onClick={canOpen ? () => openGraphNode(node) : undefined}
                    onKeyDown={canOpen ? (event) => {
                      if (event.key === 'Enter' || event.key === ' ') {
                        event.preventDefault();
                        openGraphNode(node);
                      }
                    } : undefined}
                  >
                    <circle cx={node.x} cy={node.y} r={node.radius} />
                    <text x={node.x} y={node.y + node.radius + 18} textAnchor="middle">{shortMemoryGraphLabel(node.label)}</text>
                    <title>{node.id}</title>
                  </g>
                );
              })}
            </g>
          </svg>
        </section>
        <aside className="employee-memory-graph-side" aria-label="图谱节点">
          <div className="employee-memory-graph-summary">
            <strong>{employeeMemory.graph.nodes.length} 个节点</strong>
            <span>{employeeMemory.graph.edges.length} 条连接</span>
          </div>
          <div className="employee-memory-graph-categories" aria-label="节点分类">
            {Object.entries(categoryCounts).sort(([left], [right]) => memoryGraphCategoryRank(left) - memoryGraphCategoryRank(right)).map(([category, count]) => (
              <span key={category}>{memoryCategoryLabel(category)} {count}</span>
            ))}
          </div>
          <div className="employee-memory-graph-node-list" role="list" aria-label="记忆图谱节点列表">
            {orderedNodes.map((node) => {
              const canOpen = graphNodeCanOpen(node);
              return (
                <button
                  key={node.id}
                  type="button"
                  className={`category-${node.category}`}
                  onClick={() => openGraphNode(node)}
                  disabled={!canOpen}
                  title={canOpen ? '打开节点' : '当前节点没有可打开内容'}
                >
                  <strong>{node.label || node.id}</strong>
                  <span>{memoryCategoryLabel(node.category)} · {node.id}</span>
                </button>
              );
            })}
          </div>
          {rawNodes.map((node) => renderRawEvidence(node.id.slice(4), rawEvidenceById[node.id.slice(4)]))}
        </aside>
      </div>
    );
  }

  function renderCapabilityOption(kind: CapabilityTab, name: string, label: string, description: string, meta?: string) {
    const key = capabilityToolboxKey(kind);
    const tool = kind === 'tools' ? toolOptions.find((item) => item.name === name) : undefined;
    const values = key === 'skills' ? toolboxDraft.skills : key === 'mcpServers' ? toolboxDraft.mcpServers : toolboxDraft.tools;
    const selected = kind === 'tools' ? toolboxToolSelected(toolboxDraft, tool) : values.includes('*') || values.includes(name);
    const required = kind === 'tools' && !!tool?.required;
    return (
      <button
        key={name}
        type="button"
        className={(selected ? 'employee-capability-option active' : 'employee-capability-option') + (required ? ' required' : '')}
        onClick={() => toggleToolboxItem(kind, name)}
        aria-pressed={selected}
        disabled={required}
      >
        <span className="employee-capability-check" aria-hidden="true">{selected ? '✓' : ''}</span>
        <span className="employee-capability-option-copy">
          <strong>{label || name}</strong>
          <em>{description || name}</em>
        </span>
        {required ? <span className="employee-capability-meta">必开</span> : meta && <span className="employee-capability-meta">{meta}</span>}
      </button>
    );
  }

  function renderToolGroups() {
    const groups: Array<{ id: string; name: string; description: string; tools: ToolOption[] }> = [];
    const index = new Map<string, number>();
    toolOptions.forEach((tool) => {
      const id = tool.groupId || 'other';
      if (!index.has(id)) {
        index.set(id, groups.length);
        groups.push({ id, name: tool.groupName || '其他工具', description: tool.groupDescription || '', tools: [] });
      }
      groups[index.get(id)!].tools.push(tool);
    });
    return groups.map((group) => {
      const optionalTools = group.tools.filter((tool) => !tool.required);
      const groupChecked = optionalTools.length > 0 && optionalTools.every((tool) => toolboxToolSelected(toolboxDraft, tool));
      return (
        <section className="employee-capability-group" key={group.id}>
          <label className="employee-capability-group-header">
            <input type="checkbox" checked={groupChecked} onChange={(event) => toggleToolboxGroup(group.id, event.target.checked)} disabled={optionalTools.length === 0} />
            <span>
              <strong>{group.name}</strong>
              <em>{group.description}</em>
            </span>
          </label>
          <div className="employee-capability-group-options">
            {group.tools.map((tool) => renderCapabilityOption('tools', tool.name, tool.displayName || tool.name, tool.description, tool.permissionMode))}
          </div>
        </section>
      );
    });
  }

  function renderCapabilityDialog() {
    if (!selectedEmployee || !capabilityDialogOpen) return null;
    const dialogCopy: Record<CapabilityTab, { title: string; ariaLabel: string; emptyText: string }> = {
      tools: { title: '配置工具', ariaLabel: '工具选项', emptyText: '还没有可配置工具。' },
      skills: { title: '配置技能', ariaLabel: '技能选项', emptyText: '还没有可配置技能。' },
      mcp: { title: '配置 MCP', ariaLabel: 'MCP 选项', emptyText: '还没有可配置 MCP 服务。' },
    };
    const visibleTools = toolOptions.length > 0
      ? renderToolGroups()
      : toolboxDraft.tools.map((tool) => renderCapabilityOption('tools', tool, tool, '当前员工已启用的工具'));
    const visibleSkills = skillOptions.length > 0
      ? skillOptions.map((skill) => renderCapabilityOption('skills', skill.name, skill.label || skill.name, skill.description, skill.sourceLabel))
      : toolboxDraft.skills.map((skill) => renderCapabilityOption('skills', skill, skill, '当前员工已启用的技能'));
    const visibleMcpServers = mcpServers.length > 0
      ? mcpServers.map((server) => renderCapabilityOption('mcp', server.name, server.name, server.type, server.enabled ? '已连接' : '未启用'))
      : toolboxDraft.mcpServers.map((server) => renderCapabilityOption('mcp', server, server, '当前员工已启用的 MCP'));
    const visibleOptions = capabilityTab === 'tools'
      ? visibleTools
      : capabilityTab === 'skills'
        ? visibleSkills
        : visibleMcpServers;
    const currentDialogCopy = dialogCopy[capabilityTab];
    return (
      <div className="employee-model-backdrop employee-capability-backdrop" role="presentation" onMouseDown={(event) => {
        if (event.target === event.currentTarget) setCapabilityDialogOpen(false);
      }}>
        <section className="employee-model-dialog employee-capability-dialog" role="dialog" aria-modal="true" aria-labelledby="employee-capability-title">
          <header className="dialog-header">
            <div>
              <h2 id="employee-capability-title">{currentDialogCopy.title}</h2>
              <span>{selectedEmployee.name || selectedEmployee.id}</span>
            </div>
            <button className="ghost-button" type="button" onClick={() => setCapabilityDialogOpen(false)}>关闭</button>
          </header>
          <div className="employee-capability-dialog-body">
            <div className="employee-capability-options" aria-label={currentDialogCopy.ariaLabel}>
              {visibleOptions.length > 0 ? visibleOptions : <div className="team-empty-state">{currentDialogCopy.emptyText}</div>}
            </div>
            <div className="employee-capability-dialog-actions">
              <button className="ghost-button" type="button" onClick={restoreToolboxDefault} disabled={toolboxUseDefault}>恢复到岗位配置</button>
              <button
                className="team-employee-config-button"
                type="button"
                onClick={() => saveEmployeeToolboxConfig(selectedEmployee)}
                disabled={busyEmployeeId === selectedEmployee.id}
              >
                {busyEmployeeId === selectedEmployee.id ? '保存中' : '保存能力配置'}
              </button>
            </div>
          </div>
        </section>
      </div>
    );
  }

  return (
    <main className="settings-page employee-management-page" data-decoration-theme={decorationTheme}>
      <section className="settings-panel employee-management-shell">
        <header className="settings-header">
          <div className="settings-header-left">
            <h2>公司成员详情</h2>
            <span>查看公司成员目录、聊天、模型配置和个人记忆。</span>
          </div>
          <button className="ghost-button" type="button" onClick={onClose}>返回办公室</button>
        </header>
        <section className="team-panel team-employees-panel employee-management-panel employee-management-workbench">
          <aside className="employee-directory-pane">
            <div className="team-panel-header">
              <strong>公司成员</strong>
              <span>{visibleEmployees.length} / {employees.length}</span>
            </div>
            {clearNoticeButton.visible && (
              <div className="employee-directory-actions">
                <button
                  type="button"
                  className="employee-directory-clear-notices"
                  onClick={onClearMessageNotices}
                  disabled={clearNoticeButton.disabled || !onClearMessageNotices}
                  title={clearNoticeButton.title}
                >
                  {clearNoticeButton.label}
                </button>
              </div>
            )}
            <div className="employee-directory-list" role="list" aria-label="公司成员">
              {pinnedDirectoryEmployees.length > 0 && (
                <div className="employee-directory-pinned" role="group" aria-label="董事长办公室">
                  {pinnedDirectoryEmployees.map((employee) => (
                    <button
                      key={employee.id}
                      type="button"
                      className={!activeDirectoryGroupId && employee.id === selectedEmployeeId ? 'employee-directory-person active' : 'employee-directory-person'}
                      onClick={() => selectDirectoryEmployee(employee)}
                    >
                      <img
                        alt=""
                        aria-hidden="true"
                        className="employee-directory-avatar"
                        src={employeeDirectoryAvatarSrc(employee, Math.max(1, employees.findIndex((item) => item.id === employee.id) + 1))}
                      />
                      <strong>{employee.name || employee.id}</strong>
                      <span>{employeeMeta(employee)}</span>
                      <NoticeBadge count={noticeCountForEmployee(employee)} />
                    </button>
                  ))}
                </div>
              )}
              {employeeDirectoryProjects.map((project) => {
                const projectNoticeCount = noticeCountForDirectoryProject(project);
                const projectExpanded = expandedDirectoryProjects.has(project.key);
                const projectEmployeeCount = project.teams.reduce((total, team) => total + team.employees.length, 0);
                return (
                  <section className="employee-directory-project" key={project.key} aria-label={`${project.label}项目成员`}>
                    <div className="employee-directory-project-row">
                      <button
                        type="button"
                        className="employee-directory-project-toggle"
                        onClick={() => toggleDirectoryProject(project.key)}
                        aria-expanded={projectExpanded}
                      >
                        <span className="employee-directory-project-icon" aria-hidden="true" />
                        <strong>{project.label}</strong>
                        <span>{project.teams.length} 个团队 · {projectEmployeeCount} 人</span>
                      </button>
                      <NoticeBadge count={projectNoticeCount} />
                    </div>
                    {projectExpanded && project.teams.map((group) => {
                      const expanded = expandedDirectoryTeams.has(group.key);
                      const groupNoticeCount = noticeCountForDirectoryTeam(group);
                      return (
                        <section className="employee-directory-group" key={group.key}>
                          <button
                            type="button"
                            className="employee-directory-toggle"
                            onClick={() => toggleDirectoryTeam(group.key)}
                            aria-expanded={expanded}
                          >
                            <strong>{group.label}</strong>
                            <span>{group.employees.length}</span>
                            <NoticeBadge count={groupNoticeCount} />
                          </button>
                          {expanded && (
                            <div className="employee-directory-group-members" role="group" aria-label={`${project.label} ${group.label}成员`}>
                              <button
                                type="button"
                                className={activeDirectoryGroupId === group.conversationId ? 'employee-directory-person employee-directory-chat-group active' : 'employee-directory-person employee-directory-chat-group'}
                                onClick={() => openDirectoryGroupChat(group.conversationId)}
                              >
                                <span className="team-group-avatar" aria-hidden="true">
                                  <span className="team-group-avatar-board" />
                                  <span className="team-group-avatar-head one" />
                                  <span className="team-group-avatar-head two" />
                                  <span className="team-group-avatar-head three" />
                                </span>
                                <strong>群聊</strong>
                                <span>{group.employees.length} 位成员</span>
                                <NoticeBadge count={noticeCountForGroup(group.conversationId)} />
                              </button>
                              {group.employees.map((employee) => (
                                <button
                                  key={employee.id}
                                  type="button"
                                  className={!activeDirectoryGroupId && employee.id === selectedEmployeeId ? 'employee-directory-person active' : 'employee-directory-person'}
                                  onClick={() => selectDirectoryEmployee(employee)}
                                >
                                  <img
                                    alt=""
                                    aria-hidden="true"
                                    className="employee-directory-avatar"
                                    src={employeeDirectoryAvatarSrc(employee, Math.max(1, employees.findIndex((item) => item.id === employee.id) + 1))}
                                  />
                                  <strong>{employee.name || employee.id}</strong>
                                  <span>{employeeMeta(employee)}</span>
                                  <NoticeBadge count={noticeCountForEmployee(employee)} />
                                </button>
                              ))}
                            </div>
                          )}
                        </section>
                      );
                    })}
                  </section>
                );
              })}
              {loading && <div className="team-empty-state">正在读取员工目录...</div>}
              {!loading && error && <div className="team-empty-state">读取员工目录失败：{error}</div>}
              {!loading && !error && employees.length === 0 && <div className="team-empty-state">公司员工目录还没有员工。</div>}
              {!loading && !error && employees.length > 0 && visibleEmployees.length === 0 && <div className="team-empty-state">没有符合条件的员工。</div>}
            </div>
          </aside>
          <section className="employee-detail-pane" aria-label="员工详情">
            {!selectedEmployee && !groupChatSelected && <div className="team-empty-state">请选择一个员工。</div>}
            {(selectedEmployee || groupChatSelected) && (
              <>
                <nav className="employee-detail-tabs" aria-label="员工详情页签">
                  <button type="button" className={activeTab === 'basic' ? 'active' : ''} onClick={() => setActiveTab('basic')}>基本信息</button>
                  <button type="button" className={activeTab === 'chat' ? 'active' : ''} onClick={openChatTab}>聊天</button>
                  <button type="button" className={activeTab === 'capability' ? 'active' : ''} onClick={() => setActiveTab('capability')}>能力配置</button>
                  <button type="button" className={activeTab === 'memory' ? 'active' : ''} onClick={openMemoryTab}>记忆信息</button>
                </nav>
                {groupChatSelected && activeTab === 'basic' && (
                  <div className="employee-basic-panel">
                    <section className="employee-basic-profile group-chat-profile" aria-label="群聊基本信息">
                      <div className="employee-id-card-copy">
                        <strong>群聊</strong>
                        <span>{activeDirectoryTeam?.label || '团队群聊'}</span>
                        <em>{activeDirectoryTeam?.project.label || '当前项目'} / {activeDirectoryTeam?.employees.length || 0} 位成员</em>
                      </div>
                      <dl className="employee-basic-grid">
                        <div>
                          <dt>频道</dt>
                          <dd>群聊</dd>
                        </div>
                        <div>
                          <dt>性别</dt>
                          <dd>未知</dd>
                        </div>
                        <div>
                          <dt>成员数</dt>
                          <dd>{activeDirectoryTeam?.employees.length || 0}</dd>
                        </div>
                        <div>
                          <dt>项目</dt>
                          <dd>{activeDirectoryTeam?.project.label || '当前项目'}{activeDirectoryTeam?.project.detail && <span>{activeDirectoryTeam.project.detail}</span>}</dd>
                        </div>
                        <div>
                          <dt>团队</dt>
                          <dd>{activeDirectoryTeam?.label || '团队'}</dd>
                        </div>
                        <div>
                          <dt>群ID</dt>
                          <dd>{activeDirectoryTeam?.teamId || activeDirectoryTeam?.key || '-'}</dd>
                        </div>
                      </dl>
                    </section>
                    <section className="employee-description-panel">
                      <strong>群聊说明</strong>
                      <p>群聊是当前团队的公共上下文，用来沉淀项目共识、同步决策和分发协作消息。</p>
                    </section>
                  </div>
                )}
                {!groupChatSelected && selectedEmployee && activeTab === 'basic' && (
                  <div className="employee-basic-panel">
                    <section className="employee-basic-overview" aria-label="员工基本资料">
                      <section className="employee-id-card" aria-label="员工照片">
                        <div className="employee-id-card-photo">
                          <img
                            alt=""
                            aria-hidden="true"
                            src={employeeDirectoryAvatarSrc(selectedEmployee, selectedEmployeeDirectoryIndex)}
                          />
                        </div>
                        <button
                          className="team-employee-config-button employee-appearance-button"
                          type="button"
                          onClick={() => openAppearanceDialog(selectedEmployee)}
                          disabled={busyEmployeeId === selectedEmployee.id}
                        >
                          {employeeAppearanceUpdateButtonLabel()}
                        </button>
                      </section>
                      <section className="employee-basic-profile" aria-label="员工基本信息">
                        <div className="employee-id-card-copy">
                          <strong>{selectedEmployee.name || selectedEmployee.id}</strong>
                          <span>{selectedEmployee.title || selectedEmployee.agentType || '-'}</span>
                          <em>{selectedEmployee.teamName || '未分组团队'} / {employeeStatusLabel(selectedEmployee.status)}</em>
                        </div>
                        <dl className="employee-basic-grid">
                          {employeeBasicInfoItems(selectedEmployee).map((item) => (
                            <div key={item.label}>
                              <dt>{item.label}</dt>
                              <dd>
                                {item.action === 'rename' ? (
                                  <span className="employee-basic-value-row">
                                    <span>{item.value}</span>
                                    <button
                                      className="employee-gender-change-button"
                                      type="button"
                                      onClick={() => openRenameDialog(selectedEmployee)}
                                      disabled={busyEmployeeId === selectedEmployee.id}
                                      title="修改员工姓名"
                                    >
                                      改名
                                    </button>
                                  </span>
                                ) : item.action === 'change_gender' ? (
                                  <span className="employee-basic-value-row">
                                    <span>{item.value}</span>
                                    <button
                                      className="employee-gender-change-button"
                                      type="button"
                                      onClick={() => changeEmployeeGender(selectedEmployee)}
                                      disabled={busyEmployeeId === selectedEmployee.id || !employeeCanChangeGender(selectedEmployee)}
                                      title={employeeCanChangeGender(selectedEmployee) ? '变更员工性别' : '当前岗位没有对应性别形象'}
                                    >
                                      {employeeGenderChangeButtonLabel(employeeCurrentGender(selectedEmployee))}
                                    </button>
                                  </span>
                                ) : item.value}
                                {item.subValue && <span>{item.subValue}</span>}
                              </dd>
                            </div>
                          ))}
                        </dl>
                      </section>
                    </section>
                    <section className="employee-description-panel">
                      <strong>岗位说明</strong>
                      <p>{selectedEmployee.description || '暂无岗位说明。'}</p>
                    </section>
                    <div className="employee-basic-actions">
                      <button
                        className="team-employee-danger-button"
                        type="button"
                        onClick={() => dismissEmployee(selectedEmployee)}
                        disabled={busyEmployeeId === selectedEmployee.id || selectedEmployee.status !== 'active' || !employeeCanBeDismissed(selectedEmployee)}
                        title={employeeCanBeDismissed(selectedEmployee) ? '开除员工' : `${employeeRoleLabel(selectedEmployee.role)}不能被开除`}
                      >
                        {busyEmployeeId === selectedEmployee.id ? '处理中' : '开除员工'}
                      </button>
                    </div>
                  </div>
                )}
                {groupChatSelected && activeTab === 'capability' && (
                  <div className="employee-capability-panel" aria-label="群聊能力配置">
                    <section className="employee-capability-header">
                      <div>
                        <strong>群聊的能力配置</strong>
                        <span>群聊本身不持有模型和工具，它负责把消息路由给团队成员。</span>
                      </div>
                    </section>
                    <section className="employee-capability-summary" aria-label="群聊能力统计">
                      <article>
                        <div>
                          <span>能力来源</span>
                          <strong>成员聚合</strong>
                        </div>
                      </article>
                      <article>
                        <div>
                          <span>可响应成员</span>
                          <strong>{activeDirectoryTeam?.employees.length || 0}</strong>
                        </div>
                      </article>
                      <article>
                        <div>
                          <span>模型配置</span>
                          <strong>未知</strong>
                        </div>
                      </article>
                      <article>
                        <div>
                          <span>执行权限</span>
                          <strong>按成员</strong>
                        </div>
                      </article>
                    </section>
                    <section className="employee-capability-note">
                      <strong>生效规则</strong>
                      <p>群聊只保存讨论上下文；具体执行能力取决于被点名或被调度的员工。</p>
                    </section>
                  </div>
                )}
                {!groupChatSelected && selectedEmployee && activeTab === 'capability' && (
                  <div className="employee-capability-panel" aria-label="员工能力配置">
                    <section className="employee-capability-header">
                      <div>
                        <strong>{selectedEmployee.name || selectedEmployee.id}的能力配置</strong>
                        <span>{toolboxOverridden ? '使用员工单独配置' : `继承岗位默认能力：${selectedAgentConfig?.name || selectedEmployee.title || selectedEmployee.agentType}`}</span>
                      </div>
                    </section>
                    <section className="employee-model-inline">
                      <div>
                        <strong>模型配置</strong>
                        <span>{selectedEmployee.modelName || '使用岗位或全局默认模型'}</span>
                      </div>
                      <select
                        value={modelDraft}
                        onChange={(event) => setModelDraft(event.target.value)}
                        disabled={busyEmployeeId === selectedEmployee.id}
                        aria-label={`配置 ${selectedEmployee.name || selectedEmployee.id} 的模型`}
                      >
                        <option value="">使用岗位或全局默认模型</option>
                        {modelOptions.map((model) => (
                          <option key={model} value={model}>{model}</option>
                        ))}
                        {selectedEmployee.modelName && !modelOptions.includes(selectedEmployee.modelName) && (
                          <option value={selectedEmployee.modelName}>{selectedEmployee.modelName}</option>
                        )}
                      </select>
                      <button
                        className="team-employee-config-button"
                        type="button"
                        onClick={() => saveEmployeeModel(selectedEmployee, modelDraft)}
                        disabled={busyEmployeeId === selectedEmployee.id || modelDraft === (selectedEmployee.modelName || '')}
                      >
                        {busyEmployeeId === selectedEmployee.id ? '保存中' : '保存'}
                      </button>
                    </section>
                    <section className="employee-capability-summary" aria-label="能力统计">
                      <article>
                        <div>
                          <span>能力来源</span>
                          <strong>{toolboxOverridden ? '员工覆盖' : '岗位默认'}</strong>
                        </div>
                      </article>
                      <article>
                        <div>
                          <span>工具</span>
                          <strong>{capabilityCounts.tools} / {capabilityTotals.tools}</strong>
                        </div>
                        <button type="button" onClick={() => openCapabilityDialog('tools')}>配置</button>
                      </article>
                      <article>
                        <div>
                          <span>技能</span>
                          <strong>{capabilityCounts.skills} / {capabilityTotals.skills}</strong>
                        </div>
                        <button type="button" onClick={() => openCapabilityDialog('skills')}>配置</button>
                      </article>
                      <article>
                        <div>
                          <span>MCP</span>
                          <strong>{capabilityCounts.mcp} / {capabilityTotals.mcp}</strong>
                        </div>
                        <button type="button" onClick={() => openCapabilityDialog('mcp')}>配置</button>
                      </article>
                    </section>
                    <section className="employee-capability-note">
                      <strong>生效规则</strong>
                      <p>保存后不会打断正在执行的任务；下一次运行会读取员工能力快照。</p>
                    </section>
                  </div>
                )}
                {activeTab === 'chat' && (
                  <div className="employee-chat-panel" aria-label="成员聊天">
                    {chatPanel || <div className="team-empty-state">聊天视图尚未就绪。</div>}
                  </div>
                )}
                {groupChatSelected && activeTab === 'memory' && (
                  <div className="employee-memory-panel">
                    <section className="employee-memory-meta group-memory-meta">
                      <strong>目录：group-chat/</strong>
                      <span>群聊共识 / 项目纪要 / 决策记录</span>
                    </section>
                    <div className="group-memory-grid">
                      <article className="employee-description-panel">
                        <strong>群聊记忆</strong>
                        <p>这里应该展示团队公共讨论沉淀下来的共识，而不是某个员工的私人记忆。</p>
                      </article>
                      <article className="employee-description-panel">
                        <strong>近期共识</strong>
                        <p>未知。后续可以接入群聊消息摘要，把任务结论、风险和决策写入团队级记忆。</p>
                      </article>
                    </div>
                  </div>
                )}
                {!groupChatSelected && selectedEmployee && activeTab === 'memory' && (
                  <div className="employee-memory-panel">
                    <div className="employee-memory-meta">
                      <strong title={employeeMemory?.rootPath || 'memory/'}>目录：{employeeMemory?.rootPath || 'memory/'}</strong>
                      <span>{employeeMemory ? `${employeeMemory.fileCount} 个文件` : '未读取'}</span>
                      <button type="button" onClick={() => loadSelectedEmployeeMemory(selectedEmployee)} disabled={memoryLoading}>
                        {memoryLoading ? '刷新中' : '刷新记忆'}
                      </button>
                    </div>
                    <nav className="employee-memory-tabs" aria-label="记忆分类">
                      <button type="button" className={memoryTab === 'history' ? 'active' : ''} onClick={() => setMemoryTab('history')}>记忆历程</button>
                      <button type="button" className={memoryTab === 'files' ? 'active' : ''} onClick={() => setMemoryTab('files')}>全部记忆</button>
                      <button type="button" className={memoryTab === 'graph' ? 'active' : ''} onClick={() => setMemoryTab('graph')}>记忆图谱</button>
                    </nav>
                    {memoryTab === 'history' && renderMemoryHistory()}
                    {memoryTab === 'files' && renderMemoryFileBrowser(visibleMemoryFiles)}
                    {memoryTab === 'graph' && renderMemoryGraph()}
                  </div>
                )}
                {renderCapabilityDialog()}
                {selectedEmployee && appearanceDialogOpen && (
                  <div className="employee-model-backdrop employee-appearance-backdrop" role="presentation" onMouseDown={(event) => {
                    if (event.target === event.currentTarget) setAppearanceDialogOpen(false);
                  }}>
                    <section className="employee-model-dialog employee-appearance-dialog" role="dialog" aria-modal="true" aria-labelledby="employee-appearance-title">
                      <header className="dialog-header">
                        <div>
                          <h2 id="employee-appearance-title">选择员工形象</h2>
                          <span>{selectedEmployee.name || selectedEmployee.id}</span>
                        </div>
                        <button className="ghost-button" type="button" onClick={() => setAppearanceDialogOpen(false)}>关闭</button>
                      </header>
                      <div className="employee-model-dialog-body employee-appearance-dialog-body">
                        <section className="employee-custom-appearance-panel" aria-label="上传自定义员工形象">
                          <span className="employee-custom-appearance-preview">
                            {customAppearanceDraft ? <img alt="" aria-hidden="true" src={customAppearanceDraft} /> : <span className="employee-custom-appearance-placeholder" aria-hidden="true" />}
                          </span>
                          <div className="employee-custom-appearance-copy">
                            <strong>添加形象</strong>
                            <span>{customAppearanceFileName || '上传图片并调整尺寸后，会加入下方形象'}</span>
                          </div>
                          <div className="employee-custom-appearance-actions">
                            <label className="employee-custom-upload-button">
                              <input
                                type="file"
                                accept="image/*"
                                onChange={(event) => selectCustomAppearanceFile(event.target.files?.[0] || null)}
                              />
                              选择图片
                            </label>
                          </div>
                          {customAppearanceSource && (
                            <div className="employee-custom-cropper" aria-label="裁剪自定义员工形象">
                              <div className="employee-custom-crop-frame">
                                <img alt="待裁剪的自定义形象" src={customAppearanceSource} style={customAppearanceCropStyle} />
                              </div>
                              <div className="employee-custom-crop-controls">
                                <label>
                                  <span>缩放</span>
                                  <input
                                    type="range"
                                    min="1"
                                    max="3"
                                    step="0.05"
                                    value={customAppearanceCrop.zoom}
                                    onChange={(event) => updateCustomAppearanceCrop({ zoom: Number(event.target.value) })}
                                  />
                                </label>
                                <label>
                                  <span>左右</span>
                                  <input
                                    type="range"
                                    min="-100"
                                    max="100"
                                    step="1"
                                    value={customAppearanceCrop.x}
                                    onChange={(event) => updateCustomAppearanceCrop({ x: Number(event.target.value) })}
                                  />
                                </label>
                                <label>
                                  <span>上下</span>
                                  <input
                                    type="range"
                                    min="-100"
                                    max="100"
                                    step="1"
                                    value={customAppearanceCrop.y}
                                    onChange={(event) => updateCustomAppearanceCrop({ y: Number(event.target.value) })}
                                  />
                                </label>
                                <button className="team-employee-config-button" type="button" onClick={applyCustomAppearanceCrop} disabled={customAppearanceCropBusy}>
                                  {customAppearanceCropBusy ? '裁剪中' : '应用裁剪'}
                                </button>
                              </div>
                            </div>
                          )}
                        </section>
                        <div className="employee-appearance-grid" role="radiogroup" aria-label="可选员工形象">
                          {customAppearanceDraft && (
                            <button
                              type="button"
                              className={appearanceSelectionKind === 'custom' ? 'employee-appearance-option active' : 'employee-appearance-option'}
                              onClick={() => setAppearanceSelectionKind('custom')}
                              role="radio"
                              aria-checked={appearanceSelectionKind === 'custom'}
                            >
                              <span className="employee-appearance-preview">
                                <img alt="" aria-hidden="true" src={customAppearanceDraft} />
                              </span>
                              <strong>新增形象</strong>
                              <span
                                className="employee-appearance-delete"
                                role="button"
                                tabIndex={0}
                                onClick={(event) => {
                                  event.stopPropagation();
                                  void deleteEmployeeCustomAppearance(selectedEmployee);
                                }}
                                onKeyDown={(event) => {
                                  if (event.key !== 'Enter' && event.key !== ' ') return;
                                  event.preventDefault();
                                  event.stopPropagation();
                                  void deleteEmployeeCustomAppearance(selectedEmployee);
                                }}
                              >
                                删除
                              </span>
                            </button>
                          )}
                          {employeeAppearanceOptions(selectedEmployee).map((option) => {
                            const selected = appearanceSelectionKind === 'preset' && appearanceDraft === option.value;
                            return (
                              <button
                                key={option.value}
                                type="button"
                                className={selected ? 'employee-appearance-option active' : 'employee-appearance-option'}
                                onClick={() => {
                                  setAppearanceSelectionKind('preset');
                                  setAppearanceDraft(option.value);
                                }}
                                role="radio"
                                aria-checked={selected}
                              >
                                <span className="employee-appearance-preview">
                                  <img alt="" aria-hidden="true" src={option.previewSrc} />
                                </span>
                                <strong>{option.label}</strong>
                              </button>
                            );
                          })}
                        </div>
                        <div className="employee-appearance-dialog-actions">
                          <button className="ghost-button" type="button" onClick={() => setAppearanceDialogOpen(false)}>取消</button>
                          <button
                            className="team-employee-config-button"
                            type="button"
                            onClick={() => saveEmployeeAppearance(selectedEmployee)}
                            disabled={
                              busyEmployeeId === selectedEmployee.id
                              || (appearanceSelectionKind === 'preset' && (!appearanceDraft || (appearanceDraft === selectedEmployeeCurrentAppearance(selectedEmployee, selectedEmployeeDirectoryIndex) && !selectedEmployee.customAppearanceImage)))
                              || (appearanceSelectionKind === 'custom' && (!customAppearanceDraft.trim() || customAppearanceDraft === selectedEmployee.customAppearanceImage))
                            }
                          >
                            {busyEmployeeId === selectedEmployee.id ? '保存中' : '保存形象'}
                          </button>
                        </div>
                      </div>
                    </section>
                  </div>
                )}
                {selectedEmployee && renameDialogOpen && (
                  <div className="employee-model-backdrop employee-appearance-backdrop" role="presentation" onMouseDown={(event) => {
                    if (event.target === event.currentTarget) setRenameDialogOpen(false);
                  }}>
                    <section className="employee-model-dialog employee-rename-dialog" role="dialog" aria-modal="true" aria-labelledby="employee-rename-title">
                      <header className="dialog-header">
                        <div>
                          <h2 id="employee-rename-title">修改员工姓名</h2>
                          <span>{selectedEmployee.id}</span>
                        </div>
                        <button className="ghost-button" type="button" onClick={() => setRenameDialogOpen(false)}>关闭</button>
                      </header>
                      <div className="employee-model-dialog-body">
                        <label>
                          <span>姓名</span>
                          <input
                            autoFocus
                            value={nameDraft}
                            onChange={(event) => setNameDraft(event.target.value)}
                            onKeyDown={(event) => {
                              if (event.key === 'Enter') {
                                event.preventDefault();
                                saveEmployeeName(selectedEmployee);
                              }
                            }}
                          />
                        </label>
                        <div className="employee-appearance-dialog-actions">
                          <button
                            className="team-employee-config-button"
                            type="button"
                            onClick={() => saveEmployeeName(selectedEmployee)}
                            disabled={busyEmployeeId === selectedEmployee.id || !nameDraft.trim() || nameDraft.trim() === (selectedEmployee.name || '').trim()}
                          >
                            {busyEmployeeId === selectedEmployee.id ? '保存中' : '保存姓名'}
                          </button>
                        </div>
                      </div>
                    </section>
                  </div>
                )}
                {appearanceSuccessEmployeeName && (
                  <div className="employee-model-backdrop employee-appearance-backdrop" role="presentation" onMouseDown={(event) => {
                    if (event.target === event.currentTarget) setAppearanceSuccessEmployeeName('');
                  }}>
                    <section className="employee-appearance-success-dialog" role="dialog" aria-modal="true" aria-labelledby="employee-appearance-success-title">
                      <div className="employee-appearance-success-content">
                        <h2 id="employee-appearance-success-title">{employeeAppearanceSuccessTitle()}</h2>
                        <button className="employee-appearance-success-button" type="button" onClick={() => setAppearanceSuccessEmployeeName('')}>{employeeAppearanceSuccessConfirmLabel()}</button>
                      </div>
                    </section>
                  </div>
                )}
              </>
            )}
          </section>
        </section>
      </section>
    </main>
  );
}

function selectedEmployeeCurrentAppearance(employee: Employee, index: number) {
  return agentOfficeAppearance({
    id: employee.participantId || employee.id,
    type: employee.agentType || employee.role || 'employee',
    name: employee.name || employee.id,
    title: employee.title,
    role: employee.role,
    description: employee.description,
    joinedAt: employee.createdAt,
    appearance: employee.appearance,
  }, index);
}

function emptyToolbox(): AgentToolboxConfig {
  return { toolGroups: [], tools: [], disabledTools: [], skills: [], mcpServers: [] };
}

function cloneToolbox(toolbox?: AgentToolboxConfig | null): AgentToolboxConfig {
  return normalizeToolbox(toolbox || emptyToolbox());
}

function normalizeToolbox(toolbox: AgentToolboxConfig): AgentToolboxConfig {
  return {
    toolGroups: uniqueStrings(toolbox.toolGroups || []),
    tools: uniqueStrings(toolbox.tools || []),
    disabledTools: uniqueStrings(toolbox.disabledTools || []),
    skills: uniqueStrings(toolbox.skills || []),
    mcpServers: uniqueStrings(toolbox.mcpServers || []),
  };
}

function employeeEffectiveToolbox(employee: Employee, agentConfig: AgentConfig | null): AgentToolboxConfig {
  return cloneToolbox(employee.toolboxOverride || agentConfig?.toolbox || emptyToolbox());
}

function capabilityToolboxKey(kind: CapabilityTab): keyof AgentToolboxConfig {
  if (kind === 'skills') return 'skills';
  if (kind === 'mcp') return 'mcpServers';
  return 'tools';
}

function capabilityCount(values: string[], total: number) {
  return values.includes('*') ? total : values.filter(Boolean).length;
}

function toolboxToolSelected(toolbox: AgentToolboxConfig, tool?: ToolOption) {
  if (!tool) return false;
  if (tool.required) return true;
  if ((toolbox.disabledTools || []).includes(tool.name)) return false;
  if ((toolbox.tools || []).includes('*') || (toolbox.tools || []).includes(tool.name)) return true;
  return Boolean(tool.groupId && (toolbox.toolGroups || []).includes(tool.groupId));
}

function uniqueStrings(values: string[]) {
  const seen = new Set<string>();
  const next: string[] = [];
  values.forEach((value) => {
    const trimmed = value.trim();
    if (!trimmed || seen.has(trimmed)) return;
    seen.add(trimmed);
    next.push(trimmed);
  });
  return next;
}

function parseMemoryHistoryEntries(file: EmployeeMemoryFile): MemoryHistoryEntry[] {
  const sections = file.content
    .split(/\n(?=##\s+)/)
    .map((section) => section.trim())
    .filter((section) => section.startsWith('## '));
  return sections.map((section, index) => {
    const lines = section.split('\n').map((line) => line.trim()).filter(Boolean);
    const title = lines[0]?.replace(/^##\s+/, '') || file.path;
    const kind = firstMemoryHistoryField(lines, '类型');
    const runId = firstMemoryHistoryField(lines, 'run_id');
    const nodes = collectMemoryLinks(section).filter((link) => !link.startsWith('raw:'));
    const rawRefs = collectMemoryLinks(section)
      .filter((link) => link.startsWith('raw:'))
      .map((link) => link.slice(4));
    const details = lines
      .filter((line) => line.startsWith('- '))
      .map((line) => line.slice(2).trim())
      .filter((line) => !line.startsWith('类型：') && !line.startsWith('run_id：') && !line.startsWith('[['));
    return {
      id: `${file.path}:${index}`,
      sourcePath: file.path,
      title,
      kind,
      runId,
      details,
      nodes,
      rawRefs,
    };
  });
}

function firstMemoryHistoryField(lines: string[], field: string) {
  const prefix = `- ${field}：`;
  const value = lines.find((line) => line.startsWith(prefix))?.slice(prefix.length).trim();
  return value || '';
}

function collectMemoryLinks(text: string) {
  return Array.from(text.matchAll(/\[\[([^\]]+)\]\]/g))
    .map((match) => match[1]?.trim() || '')
    .filter(Boolean);
}

type MemoryGraphLayoutNode = EmployeeMemoryGraphNode & {
  x: number;
  y: number;
  radius: number;
};

function buildMemoryGraphLayout(nodes: EmployeeMemoryGraphNode[]): MemoryGraphLayoutNode[] {
  const ordered = [...nodes].sort(compareMemoryGraphNodes);
  const groups = ordered.reduce<Record<string, EmployeeMemoryGraphNode[]>>((current, node) => {
    const key = memoryGraphGroup(node.category);
    current[key] = current[key] || [];
    current[key].push(node);
    return current;
  }, {});
  const groupLayout: Record<string, { radius: number; start: number }> = {
    core: { radius: 0, start: -90 },
    knowledge: { radius: 150, start: -120 },
    record: { radius: 240, start: -150 },
    evidence: { radius: 315, start: -165 },
  };
  const center = { x: 450, y: 260 };
  const layout: MemoryGraphLayoutNode[] = [];
  Object.entries(groups).forEach(([group, groupNodes]) => {
    const config = groupLayout[group] || groupLayout.record;
    if (config.radius === 0) {
      const step = 72;
      const totalWidth = (groupNodes.length - 1) * step;
      groupNodes.forEach((node, index) => {
        layout.push({ ...node, x: center.x - totalWidth / 2 + index * step, y: center.y, radius: memoryGraphNodeRadius(node.category) });
      });
      return;
    }
    groupNodes.forEach((node, index) => {
      const angle = config.start + (360 / Math.max(groupNodes.length, 1)) * index;
      const radians = (angle * Math.PI) / 180;
      layout.push({
        ...node,
        x: Math.round(center.x + Math.cos(radians) * config.radius),
        y: Math.round(center.y + Math.sin(radians) * config.radius * 0.58),
        radius: memoryGraphNodeRadius(node.category),
      });
    });
  });
  return layout;
}

function compareMemoryGraphNodes(left: EmployeeMemoryGraphNode, right: EmployeeMemoryGraphNode) {
  const rankDelta = memoryGraphCategoryRank(left.category) - memoryGraphCategoryRank(right.category);
  if (rankDelta !== 0) return rankDelta;
  return left.id.localeCompare(right.id, 'zh-Hans-CN');
}

function memoryGraphGroup(category: string) {
  switch (category) {
    case 'current':
    case 'index':
      return 'core';
    case 'topic':
    case 'fact':
    case 'skill':
      return 'knowledge';
    case 'history':
    case 'episode':
    case 'archive':
      return 'record';
    case 'raw':
      return 'evidence';
    default:
      return 'record';
  }
}

function memoryGraphCategoryRank(category: string) {
  switch (category) {
    case 'current':
      return 0;
    case 'index':
      return 1;
    case 'topic':
      return 2;
    case 'fact':
      return 3;
    case 'skill':
      return 4;
    case 'episode':
      return 5;
    case 'history':
      return 6;
    case 'archive':
      return 7;
    case 'raw':
      return 8;
    default:
      return 9;
  }
}

function memoryGraphNodeRadius(category: string) {
  switch (category) {
    case 'current':
    case 'index':
      return 20;
    case 'raw':
      return 12;
    default:
      return 16;
  }
}

function shortMemoryGraphLabel(label: string) {
  if (label.length <= 9) {
    return label;
  }
  return `${label.slice(0, 8)}...`;
}

function memoryHistoryKindLabel(kind: string) {
  switch (kind) {
    case 'organize':
      return '整理';
    case 'recall':
      return 'Recall';
    case 'impact_review':
      return '评价';
    case 'governance':
      return '治理';
    default:
      return kind || '记忆';
  }
}

function renderRawEvidence(raw: string, state?: RawEvidenceView) {
  if (!state?.message && !state?.error) {
    return null;
  }
  if (state.error) {
    return <div key={raw} className="employee-memory-raw-evidence error">读取 raw:{raw} 失败：{state.error}</div>;
  }
  const message = state.message;
  if (!message) {
    return null;
  }
  const content = message.toolResult?.content || message.content || '这条原始消息没有文本内容。';
  return (
    <div key={raw} className="employee-memory-raw-evidence">
      <header>
        <strong>{message.id}</strong>
        <span>{message.role} · {message.createdAt ? new Date(message.createdAt).toLocaleString() : '-'}</span>
      </header>
      {message.toolResult && <p>工具：{message.toolResult.name}{message.toolResult.isError ? ' · 失败' : ''}</p>}
      <pre>{content}</pre>
    </div>
  );
}
