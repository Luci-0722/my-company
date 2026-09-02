import { useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { fireEmployee, listAllModelOptions, listEmployees, listSkills, listToolOptions, loadAgentSettings, loadMcpSettings, loadModelSettings, updateEmployeeAppearance, updateEmployeeCustomAppearanceImage, updateEmployeeGender, updateEmployeeModelConfig, updateEmployeeName, updateEmployeePersonality, updateEmployeeToolbox } from '../api/client';
import type { AgentConfig, AgentToolboxConfig, Employee, McpServerSettings, MessageNoticeSummary, ModelOption, SkillOption, ToolOption } from '../types/events';
import { agentOfficeAppearance } from '../utils/officeAppearance';
import { EMPLOYEE_PERSONALITY_MAX_LENGTH } from '../utils/employeePersonality';
import { systemToolStatusLabel, toolAllowedForRole, toolAvailable, toolConfigurableForRole, toolRequiredForRole } from '../utils/systemToolPolicy';
import {
  employeeAppearanceOptions,
  employeeAppearanceSuccessConfirmLabel,
  employeeAppearanceSuccessTitle,
  employeeAppearanceUpdateButtonLabel,
  employeeBasicInfoItems,
  employeeCanChangeGender,
  employeeCapabilitySourceLabel,
  employeeChatSelectionNeedsSync,
  employeeCommunicationDirectoryEmployees,
  employeeCurrentGender,
  employeeDefaultModelLabel,
  employeeDirectoryAvatarSrc,
  employeeModelMenuLayout,
  employeeModelOptionValue,
  employeeModelSupportsReasoningEffort,
  employeeReasoningEffortLabel,
  employeeNoticeClearButtonState,
  employeePreferredSelectionId,
  employeeGenderChangeButtonLabel,
  employeeRoleLabel,
  employeeStatusLabel,
  employeeWithAppearance,
  employeeWithGender,
  type EmployeeCommunicationConversation,
} from './EmployeeManagementPanel.helpers';
import {
  EMPLOYEE_DIRECTORY_DEFAULT_WIDTH,
  EMPLOYEE_DIRECTORY_COLLAPSED_WIDTH,
  EMPLOYEE_DIRECTORY_MAX_WIDTH,
  EMPLOYEE_DIRECTORY_MIN_WIDTH,
  employeeDirectoryPanelWidth,
  employeeDirectoryShouldCollapse,
  employeeDirectoryProjectKey,
  employeeDirectoryProjectName,
  employeeDirectoryProjectPath,
  employeeDirectoryTeamKey,
  employeeDirectoryTeamName,
} from './EmployeeManagementPanel.directory';
import { TEAM_CONTEXT_TOOL_ITEMS, type TeamContextTab } from './TeamHome.helpers';

export {
  employeeAppearanceOptions,
  employeeAppearanceSuccessConfirmLabel,
  employeeAppearanceSuccessTitle,
  employeeAppearanceUpdateButtonLabel,
  employeeBasicInfoItems,
  employeeCanChangeGender,
  employeeCapabilitySourceLabel,
  employeeCurrentGender,
  employeeDefaultModelLabel,
  employeeDirectoryAvatarSrc,
  employeeModelOptionValue,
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

export type EmployeeDetailTab = 'basic' | 'capability' | 'chat';

type ExternalCommunicationActions = {
  onOpenOwnSecretaryChat: () => void;
};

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
  onCreateTeam: () => void;
  onCreateEmployee?: () => void;
  initialTab?: EmployeeDetailTab;
  detailOnly?: boolean;
  scopeConversationId?: string;
  scopeTitle?: string;
  communicationMode?: boolean;
  communicationScope?: 'internal' | 'external';
  externalCommunicationPanel?: (actions: ExternalCommunicationActions) => ReactNode;
  externalUnreadCount?: number;
  onCommunicationScopeChange?: (scope: 'internal' | 'external') => void;
  decorationTheme?: string;
  communicationConversations?: EmployeeCommunicationConversation[];
  directoryRefreshVersion?: number;
  selectedConversationId?: string;
  selectedAgentId?: string;
  messageNoticeSummary?: MessageNoticeSummary | null;
  chatPanel?: ReactNode;
  teamContextPanel?: ReactNode;
  teamContextAvailable?: boolean;
  teamContextActiveTab?: TeamContextTab;
  onTeamContextActiveTabChange?: (tab: TeamContextTab) => void;
  onEmployeeUpdated?: (employee: Employee) => void;
  onSelectEmployeeChat?: (employee: Employee) => void;
  onSelectGroupChat?: (conversationId: string) => void;
  onClearMessageNotices?: () => void;
};

type TeamContextLayoutStyle = CSSProperties & {
  '--employee-team-context-width': string;
};

type EmployeeDirectoryLayoutStyle = CSSProperties & {
  '--employee-directory-width': string;
};

function clampedTeamContextWidth(width: number, viewportWidth: number) {
  const maximum = Math.max(320, Math.min(640, viewportWidth - 560));
  return Math.min(maximum, Math.max(320, width));
}

function NoticeBadge({ count }: { count: number }) {
  if (count <= 0) return null;
  return <span className="notice-badge" aria-label={`${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

export function EmployeeManagementPanel({
  onClose,
  onCreateTeam,
  onCreateEmployee,
  initialTab = 'basic',
  detailOnly = false,
  scopeConversationId = '',
  scopeTitle = '',
  communicationMode = false,
  communicationScope = 'internal',
  externalCommunicationPanel,
  externalUnreadCount = 0,
  onCommunicationScopeChange,
  decorationTheme = 'classic',
  communicationConversations = [],
  directoryRefreshVersion = 0,
  selectedConversationId = '',
  selectedAgentId = '',
  messageNoticeSummary,
  chatPanel,
  teamContextPanel,
  teamContextAvailable = false,
  teamContextActiveTab = 'overview',
  onTeamContextActiveTabChange,
  onEmployeeUpdated,
  onSelectEmployeeChat,
  onSelectGroupChat,
  onClearMessageNotices,
}: Props) {
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [modelCatalogOptions, setModelCatalogOptions] = useState<ModelOption[]>([]);
  const [companyDefaultModel, setCompanyDefaultModel] = useState('');
  const [companyDefaultReasoningEffort, setCompanyDefaultReasoningEffort] = useState('');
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
  const [modelDraft, setModelDraft] = useState('');
  const [reasoningEffortDraft, setReasoningEffortDraft] = useState('');
  const [modelMenuOpen, setModelMenuOpen] = useState(false);
  const [modelMenuStyle, setModelMenuStyle] = useState<CSSProperties | null>(null);
  const [renameDialogOpen, setRenameDialogOpen] = useState(false);
  const [nameDraft, setNameDraft] = useState('');
  const [personalityDialogOpen, setPersonalityDialogOpen] = useState(false);
  const [personalityDraft, setPersonalityDraft] = useState('');
  const [personalityError, setPersonalityError] = useState('');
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
  const [teamContextOpen, setTeamContextOpen] = useState(true);
  const [teamContextWidth, setTeamContextWidth] = useState(440);
  const [employeeDirectoryWidth, setEmployeeDirectoryWidth] = useState(() => (
    employeeDirectoryPanelWidth(EMPLOYEE_DIRECTORY_DEFAULT_WIDTH, window.innerWidth)
  ));
  const [employeeDirectoryCollapsed, setEmployeeDirectoryCollapsed] = useState(false);
  const teamContextResizeCleanupRef = useRef<(() => void) | null>(null);
  const employeeDirectoryResizeCleanupRef = useRef<(() => void) | null>(null);
  const employeeModelPickerRef = useRef<HTMLDivElement | null>(null);
  const employeeModelMenuRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => () => {
    teamContextResizeCleanupRef.current?.();
    employeeDirectoryResizeCleanupRef.current?.();
  }, []);

  useEffect(() => {
    const handleResize = () => {
      setEmployeeDirectoryWidth((current) => employeeDirectoryPanelWidth(current, window.innerWidth));
      const collapseUnavailable = communicationMode ? window.innerWidth <= 560 : window.innerWidth <= 960;
      if (collapseUnavailable) {
        setEmployeeDirectoryCollapsed(false);
      }
    };
    window.addEventListener('resize', handleResize);
    return () => window.removeEventListener('resize', handleResize);
  }, [communicationMode]);

  function setClampedEmployeeDirectoryWidth(width: number) {
    setEmployeeDirectoryWidth(employeeDirectoryPanelWidth(width, window.innerWidth));
  }

  function startEmployeeDirectoryResize(event: ReactPointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return;
    event.preventDefault();
    employeeDirectoryResizeCleanupRef.current?.();
    const startX = event.clientX;
    const startWidth = employeeDirectoryWidth;
    const handleMove = (moveEvent: PointerEvent) => {
      const requestedWidth = startWidth + moveEvent.clientX - startX;
      if (employeeDirectoryShouldCollapse(requestedWidth)) {
        setEmployeeDirectoryCollapsed(true);
        return;
      }
      setEmployeeDirectoryCollapsed(false);
      setClampedEmployeeDirectoryWidth(requestedWidth);
    };
    const cleanup = () => {
      window.removeEventListener('pointermove', handleMove);
      window.removeEventListener('pointerup', cleanup);
      window.removeEventListener('pointercancel', cleanup);
      document.body.classList.remove('employee-directory-resizing');
      employeeDirectoryResizeCleanupRef.current = null;
    };
    employeeDirectoryResizeCleanupRef.current = cleanup;
    document.body.classList.add('employee-directory-resizing');
    window.addEventListener('pointermove', handleMove);
    window.addEventListener('pointerup', cleanup);
    window.addEventListener('pointercancel', cleanup);
  }

  function handleEmployeeDirectoryResizeKeyDown(event: ReactKeyboardEvent<HTMLDivElement>) {
    if (event.key === 'ArrowLeft') {
      event.preventDefault();
      if (employeeDirectoryWidth <= EMPLOYEE_DIRECTORY_MIN_WIDTH) {
        setEmployeeDirectoryCollapsed(true);
      } else {
        setClampedEmployeeDirectoryWidth(employeeDirectoryWidth - 16);
      }
    } else if (event.key === 'ArrowRight') {
      event.preventDefault();
      setClampedEmployeeDirectoryWidth(employeeDirectoryWidth + 16);
    } else if (event.key === 'Home') {
      event.preventDefault();
      setEmployeeDirectoryCollapsed(false);
      setClampedEmployeeDirectoryWidth(EMPLOYEE_DIRECTORY_DEFAULT_WIDTH);
    }
  }

  function startTeamContextResize(event: ReactPointerEvent<HTMLDivElement>) {
    if (event.button !== 0) return;
    event.preventDefault();
    teamContextResizeCleanupRef.current?.();
    const startX = event.clientX;
    const startWidth = teamContextWidth;
    const handleMove = (moveEvent: PointerEvent) => {
      setTeamContextWidth(clampedTeamContextWidth(startWidth + startX - moveEvent.clientX, window.innerWidth));
    };
    const cleanup = () => {
      window.removeEventListener('pointermove', handleMove);
      window.removeEventListener('pointerup', cleanup);
      document.body.classList.remove('employee-team-context-resizing');
      teamContextResizeCleanupRef.current = null;
    };
    teamContextResizeCleanupRef.current = cleanup;
    document.body.classList.add('employee-team-context-resizing');
    window.addEventListener('pointermove', handleMove);
    window.addEventListener('pointerup', cleanup);
  }

  function toggleTeamContextTab(tab: TeamContextTab) {
    if (teamContextOpen && teamContextActiveTab === tab) {
      setTeamContextOpen(false);
      return;
    }
    onTeamContextActiveTabChange?.(tab);
    setTeamContextOpen(true);
  }

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError('');
    listEmployees()
      .then((items) => {
        if (cancelled) return;
        const next = items || [];
        const selectable = scopeConversationId
          ? next.filter((employee) => employee.conversationId === scopeConversationId)
          : next;
        setEmployees(next);
        setSelectedEmployeeId((current) => {
          if (current && selectable.some((employee) => employee.id === current)) return current;
          const preferred = employeePreferredSelectionId(selectable, selectedConversationId, selectedAgentId);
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
  }, [directoryRefreshVersion, scopeConversationId]);

  useEffect(() => {
    let cancelled = false;
    listAllModelOptions()
      .then((items) => {
        if (cancelled) return;
        setModelCatalogOptions(items || []);
      })
      .catch(() => {
        if (!cancelled) setModelCatalogOptions([]);
      });
    loadModelSettings()
      .then((settings) => {
        if (!cancelled) {
          setCompanyDefaultModel(settings.defaultModel || '');
          setCompanyDefaultReasoningEffort(settings.defaultReasoningEffort || '');
        }
      })
      .catch(() => {
        if (!cancelled) {
          setCompanyDefaultModel('');
          setCompanyDefaultReasoningEffort('');
        }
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

  const modelOptions = useMemo(
    () => [...new Set(modelCatalogOptions.map(employeeModelOptionValue).filter(Boolean))],
    [modelCatalogOptions],
  );
  const visibleEmployees = useMemo(
    () => scopeConversationId
      ? employees.filter((employee) => employee.conversationId === scopeConversationId)
      : communicationMode
        ? employeeCommunicationDirectoryEmployees(employees, communicationConversations)
        : employees,
    [communicationConversations, communicationMode, employees, scopeConversationId],
  );
  const selectedEmployee = visibleEmployees.find((employee) => employee.id === selectedEmployeeId) || null;
  const selectedEmployeeReasoningEffort = selectedEmployee?.reasoningEffort || selectedEmployee?.runtimeConfig?.reasoningEffort || '';
  const defaultModelLabel = employeeDefaultModelLabel(companyDefaultModel);
  const effectiveModelDraft = modelDraft || companyDefaultModel;
  const reasoningEffortSupported = employeeModelSupportsReasoningEffort(modelCatalogOptions, effectiveModelDraft);
  const reasoningEffortSummary = reasoningEffortSupported
    ? employeeReasoningEffortLabel(reasoningEffortDraft, companyDefaultReasoningEffort)
    : '当前模型不支持';
  const selectedEmployeeDirectoryIndex = selectedEmployee ? Math.max(1, employees.findIndex((item) => item.id === selectedEmployee.id) + 1) : 1;
  const customAppearanceCropStyle = {
    '--crop-zoom': customAppearanceCrop.zoom,
    '--crop-x': `${customAppearanceCrop.x}%`,
    '--crop-y': `${customAppearanceCrop.y}%`,
  } as CSSProperties;
  const selectedAgentConfig = selectedEmployee ? agentConfigs.find((config) => config.id === selectedEmployee.sourceTemplateId) || null : null;
  const effectiveToolbox = selectedEmployee ? employeeEffectiveToolbox(selectedEmployee) : emptyToolbox();
  const capabilityTotals = {
    tools: Math.max(toolOptions.length, effectiveToolbox.tools.length),
    skills: Math.max(skillOptions.length, effectiveToolbox.skills.length),
    mcp: mcpServers.length,
  };
  const capabilityCounts = {
    tools: toolOptions.length > 0 ? toolOptions.filter((tool) => toolboxToolSelected(effectiveToolbox, tool)).length : capabilityCount(effectiveToolbox.tools, capabilityTotals.tools),
    skills: capabilityCount(effectiveToolbox.skills, capabilityTotals.skills),
    mcp: mcpServers.filter((server) => !(effectiveToolbox.disabledMcpServers || []).includes(server.name)).length,
  };

  useEffect(() => {
    setActiveTab(initialTab);
  }, [initialTab]);

  useEffect(() => {
    setModelDraft(selectedEmployee?.modelName || '');
    setReasoningEffortDraft(selectedEmployeeReasoningEffort);
    setModelMenuOpen(false);
  }, [selectedEmployee?.id, selectedEmployee?.modelName, selectedEmployeeReasoningEffort]);

  useLayoutEffect(() => {
    if (!modelMenuOpen) {
      setModelMenuStyle(null);
      return;
    }
    function updateModelMenuPosition() {
      const trigger = employeeModelPickerRef.current?.querySelector<HTMLElement>('.employee-model-trigger');
      if (!trigger) return;
      const preferredHeight = Math.min(640, (modelOptions.length + 1) * 32 + 12);
      const layout = employeeModelMenuLayout(
        trigger.getBoundingClientRect(),
        window.innerWidth,
        window.innerHeight,
        preferredHeight,
      );
      const triggerStyle = window.getComputedStyle(trigger);
      const themeVariables = [
        '--office-ui-border',
        '--office-ui-shadow',
        '--office-ui-panel-soft',
        '--office-ui-hover',
        '--office-ui-text',
        '--office-ui-line',
      ].reduce<Record<string, string>>((variables, name) => {
        variables[name] = triggerStyle.getPropertyValue(name);
        return variables;
      }, {});
      setModelMenuStyle({ ...layout, ...themeVariables } as CSSProperties);
    }
    updateModelMenuPosition();
    window.addEventListener('resize', updateModelMenuPosition);
    window.addEventListener('scroll', updateModelMenuPosition, true);
    return () => {
      window.removeEventListener('resize', updateModelMenuPosition);
      window.removeEventListener('scroll', updateModelMenuPosition, true);
    };
  }, [modelMenuOpen, modelOptions.length]);

  useEffect(() => {
    function closeModelMenu(event: MouseEvent) {
      if (!employeeModelPickerRef.current?.contains(event.target as Node)
        && !employeeModelMenuRef.current?.contains(event.target as Node)) {
        setModelMenuOpen(false);
      }
    }
    function closeModelMenuWithKeyboard(event: globalThis.KeyboardEvent) {
      if (event.key === 'Escape') {
        setModelMenuOpen(false);
      }
    }
    document.addEventListener('mousedown', closeModelMenu);
    document.addEventListener('keydown', closeModelMenuWithKeyboard);
    return () => {
      document.removeEventListener('mousedown', closeModelMenu);
      document.removeEventListener('keydown', closeModelMenuWithKeyboard);
    };
  }, []);

  useEffect(() => {
    setAppearanceDialogOpen(false);
    setAppearanceDraft(selectedEmployee ? selectedEmployeeCurrentAppearance(selectedEmployee, selectedEmployeeDirectoryIndex) : '');
  }, [selectedEmployee?.id, selectedEmployee?.appearance, selectedEmployeeDirectoryIndex]);

  useEffect(() => {
    setCapabilityDialogOpen(false);
    setCapabilityTab('tools');
    setToolboxDraft(cloneToolbox(selectedEmployee ? employeeConfiguredToolbox(selectedEmployee) : emptyToolbox()));
  }, [selectedEmployee?.id, selectedEmployee?.runtimeConfig, selectedEmployee?.toolboxOverride, selectedEmployee?.effectiveToolbox]);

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
  const teamContextLayoutStyle = {
    '--employee-team-context-width': `${teamContextWidth}px`,
  } as TeamContextLayoutStyle;
  const employeeDirectoryLayoutStyle = {
    '--employee-directory-width': `${employeeDirectoryCollapsed ? EMPLOYEE_DIRECTORY_COLLAPSED_WIDTH : employeeDirectoryWidth}px`,
  } as EmployeeDirectoryLayoutStyle;
  useEffect(() => {
    if (activeTab !== 'chat') return;
    if (!visibleEmployees.length || !selectedConversationId) return;
    if (selectedAgentId === GROUP_CHAT_ID) {
      setSelectedDirectoryGroupId(selectedConversationId);
      return;
    }
    const preferred = employeePreferredSelectionId(visibleEmployees, selectedConversationId, selectedAgentId);
    if (!preferred) return;
    setSelectedDirectoryGroupId('');
    setSelectedEmployeeId(preferred);
  }, [activeTab, selectedAgentId, selectedConversationId, visibleEmployees]);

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
    const selected = visibleEmployees.find((employee) => employee.id === selectedEmployeeId);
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
  }, [selectedEmployeeId, visibleEmployees]);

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

  function openOwnSecretaryChatFromExternal() {
    const secretary = visibleEmployees.find((employee) => employee.role === 'executive_assistant');
    if (!secretary) return;
    setActiveTab('chat');
    selectDirectoryEmployee(secretary);
    onCommunicationScopeChange?.('internal');
  }

  async function saveEmployeeModelConfig(employee: Employee, modelName: string, reasoningEffort: string) {
    setBusyEmployeeId(employee.id);
    setError('');
    try {
      const updated = await updateEmployeeModelConfig(employee.id, modelName, reasoningEffort);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      onEmployeeUpdated?.(updated);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  function openCapabilityDialog(tab: CapabilityTab) {
    if (!selectedEmployee) return;
    setCapabilityTab(tab);
    setToolboxDraft(cloneToolbox(employeeConfiguredToolbox(selectedEmployee)));
    setCapabilityDialogOpen(true);
    if (tab === 'tools') {
      void listToolOptions().then(setToolOptions).catch(() => {});
    }
  }

  function toggleToolboxItem(kind: CapabilityTab, name: string) {
    const trimmed = name.trim();
    if (!trimmed) return;
    const tool = kind === 'tools' ? toolOptions.find((item) => item.name === trimmed) : undefined;
    if (kind === 'tools' && (!selectedEmployee || !employeeToolConfigurable(selectedEmployee, tool))) return;
    setToolboxDraft((current) => {
      const next = cloneToolbox(current);
      const key = capabilityToolboxKey(kind);
      if (kind === 'tools') {
        const disabled = new Set(next.disabledTools || []);
        const list = next.tools.includes('*') ? capabilityCandidateNames(kind) : next.tools;
        if (employeeToolSelected(next, tool, selectedEmployee)) {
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
      const disabled = new Set(next.disabledMcpServers || []);
      if (disabled.has(trimmed)) disabled.delete(trimmed); else disabled.add(trimmed);
      next.disabledMcpServers = [...disabled];
      return next;
    });
  }

  function toggleToolboxGroup(groupId: string, enabled: boolean) {
    const employee = selectedEmployee;
    if (!employee) return;
    setToolboxDraft((current) => {
      const next = cloneToolbox(current);
      const groups = new Set(next.toolGroups || []);
      const disabled = new Set(next.disabledTools || []);
      const groupTools = toolOptions.filter((tool) => tool.groupId === groupId && employeeToolConfigurable(employee, tool));
      if (enabled) {
        groups.add(groupId);
        groupTools.forEach((tool) => disabled.delete(tool.name));
      } else {
        groups.delete(groupId);
        groupTools.forEach((tool) => disabled.add(tool.name));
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

  async function saveEmployeeToolboxConfig(employee: Employee) {
    setBusyEmployeeId(employee.id);
    setError('');
    try {
      const updated = await updateEmployeeToolbox(employee.id, normalizeToolbox(toolboxDraft));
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

  function openPersonalityDialog(employee: Employee) {
    setPersonalityDraft(employee.personality || '');
    setPersonalityError('');
    setPersonalityDialogOpen(true);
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

  async function saveEmployeePersonality(employee: Employee) {
    const nextPersonality = personalityDraft.trim();
    if (nextPersonality === (employee.personality || '').trim()) {
      setPersonalityDialogOpen(false);
      return;
    }
    setBusyEmployeeId(employee.id);
    setPersonalityError('');
    try {
      const updated = await updateEmployeePersonality(employee.id, nextPersonality);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      onEmployeeUpdated?.(updated);
      setPersonalityDialogOpen(false);
    } catch {
      setPersonalityError('性格没有保存成功，请稍后再试。');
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
    return [employee.id, employee.title || employee.sourceTemplateId, employee.teamName].filter(Boolean).join(' / ');
  }

  function renderCapabilityOption(kind: CapabilityTab, name: string, label: string, description: string, meta?: string) {
    const employee = selectedEmployee;
    if (!employee) return null;
    const key = capabilityToolboxKey(kind);
    const tool = kind === 'tools' ? toolOptions.find((item) => item.name === name) : undefined;
    const values = key === 'skills' ? toolboxDraft.skills : toolboxDraft.tools;
    const configurable = kind !== 'tools' || employeeToolConfigurable(employee, tool);
    const selected = kind === 'mcp'
      ? !(toolboxDraft.disabledMcpServers || []).includes(name)
      : kind === 'tools'
        ? employeeToolSelected(toolboxDraft, tool, employee)
        : values.includes('*') || values.includes(name);
    const toolStatus = kind === 'tools' ? systemToolStatusLabel(tool, employee.role) : '';
    return (
      <button
        key={name}
        type="button"
        className={`employee-capability-option${selected ? ' active' : ''}${!configurable ? ' locked' : ''}`}
        onClick={() => toggleToolboxItem(kind, name)}
        aria-pressed={selected}
        disabled={!configurable}
      >
        <span className="employee-capability-check" aria-hidden="true">{selected ? '✓' : ''}</span>
        <span className="employee-capability-option-copy">
          <strong>{label || name}</strong>
          <em>{description || name}</em>
        </span>
        {(toolStatus || meta) && <span className="employee-capability-meta">{toolStatus || meta}</span>}
      </button>
    );
  }

  function renderEmployeeToolSection(systemManaged: boolean) {
    const employee = selectedEmployee;
    if (!employee) return null;
    const groups: Array<{ id: string; name: string; description: string; tools: ToolOption[] }> = [];
    const index = new Map<string, number>();
    toolOptions.filter((tool) => Boolean(tool.systemManaged) === systemManaged).forEach((tool) => {
      const id = tool.groupId || 'other';
      if (!index.has(id)) {
        index.set(id, groups.length);
        groups.push({ id, name: tool.groupName || '其他工具', description: tool.groupDescription || '', tools: [] });
      }
      groups[index.get(id)!].tools.push(tool);
    });
    groups.forEach((group) => group.tools.sort((left, right) => {
      const leftRank = employeeToolRank(employee, left);
      const rightRank = employeeToolRank(employee, right);
      return leftRank - rightRank;
    }));
    groups.sort((left, right) => {
      const leftRank = Math.min(...left.tools.map((tool) => employeeToolRank(employee, tool)));
      const rightRank = Math.min(...right.tools.map((tool) => employeeToolRank(employee, tool)));
      return leftRank - rightRank;
    });
    if (groups.length === 0) return null;
    const title = systemManaged ? '系统能力' : '工作工具';
    const description = systemManaged
      ? '系统根据员工身份和公司功能开关自动分配，不能在员工工具箱中修改。'
      : '这些工具只对当前员工生效，可以单独调整。';
    return (
      <section className={`toolbox-capability-section${systemManaged ? ' system' : ''}`} aria-label={title}>
        <header className="toolbox-capability-section-header">
          <strong>{title}</strong>
          <span>{description}</span>
        </header>
        {groups.map((group) => {
          const editableTools = group.tools.filter((tool) => employeeToolConfigurable(employee, tool));
          const groupChecked = editableTools.length > 0 && editableTools.every((tool) => employeeToolSelected(toolboxDraft, tool, employee));
          const systemTools = group.tools.filter((tool) => toolAvailable(tool) && toolAllowedForRole(tool, employee.role));
          const systemGroupChecked = systemTools.length > 0 && systemTools.every((tool) => employeeToolSelected(toolboxDraft, tool, employee));
          return (
            <section className="employee-capability-group" key={group.id}>
              <label className="employee-capability-group-header">
                <input type="checkbox" checked={systemManaged ? systemGroupChecked : groupChecked} onChange={(event) => toggleToolboxGroup(group.id, event.target.checked)} disabled={systemManaged || editableTools.length === 0} />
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
        })}
      </section>
    );
  }

  function renderCapabilityDialog() {
    if (!selectedEmployee || !capabilityDialogOpen) return null;
    const dialogCopy: Record<CapabilityTab, { title: string; ariaLabel: string; emptyText: string }> = {
      tools: { title: '配置工具', ariaLabel: '工具选项', emptyText: '还没有可配置工具。' },
      skills: { title: '配置技能', ariaLabel: '技能选项', emptyText: '还没有可配置技能。' },
      mcp: { title: '配置 MCP', ariaLabel: 'MCP 选项', emptyText: '还没有可配置 MCP 服务。' },
    };
    const visibleTools = toolOptions.length > 0
      ? <>{renderEmployeeToolSection(true)}{renderEmployeeToolSection(false)}</>
      : toolboxDraft.tools.map((tool) => renderCapabilityOption('tools', tool, tool, '当前员工已启用的工具'));
    const visibleSkills = skillOptions.length > 0
      ? skillOptions.map((skill) => renderCapabilityOption('skills', skill.name, skill.label || skill.name, skill.description, skill.sourceLabel))
      : toolboxDraft.skills.map((skill) => renderCapabilityOption('skills', skill, skill, '当前员工已启用的技能'));
    const visibleMcpServers = mcpServers
      .filter((server) => server.enabled)
      .map((server) => renderCapabilityOption('mcp', server.name, server.name, server.type, '公司已启用'));
    const visibleOptions = capabilityTab === 'tools'
      ? visibleTools
      : capabilityTab === 'skills'
        ? visibleSkills
        : visibleMcpServers;
    const hasVisibleOptions = capabilityTab === 'tools'
      ? toolOptions.length > 0 || toolboxDraft.tools.length > 0
      : capabilityTab === 'skills'
        ? visibleSkills.length > 0
        : visibleMcpServers.length > 0;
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
              {hasVisibleOptions ? visibleOptions : <div className="team-empty-state">{currentDialogCopy.emptyText}</div>}
            </div>
            <div className="employee-capability-dialog-actions">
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
    <main
      className={detailOnly ? 'settings-page employee-management-page employee-detail-only-page' : 'settings-page employee-management-page'}
      data-decoration-theme={decorationTheme}
    >
      <section className="settings-panel employee-management-shell">
        <header className="settings-header">
          <div className="settings-header-left">
            <h2>{detailOnly ? (initialTab === 'capability' ? '编辑能力' : '员工资料') : scopeConversationId ? `${scopeTitle || '团队'}设置` : communicationMode ? '公司通讯' : '公司成员详情'}</h2>
            <span>{detailOnly ? (initialTab === 'capability' ? '配置员工的模型、工具、技能与 MCP。' : '查看员工基本信息。') : scopeConversationId ? '管理当前团队成员、资料和能力配置。' : communicationMode ? '一边沟通，一边掌握团队进展。' : '查看公司成员目录、聊天和能力配置。'}</span>
          </div>
          <div className="employee-management-header-actions">
            {communicationMode && (
              <div className="employee-communication-switch" role="group" aria-label="通讯范围">
                <button type="button" className={communicationScope === 'internal' ? 'active' : ''} aria-label="切换到公司内通讯" title="公司内：秘书与员工" aria-pressed={communicationScope === 'internal'} onClick={() => onCommunicationScopeChange?.('internal')}>公司内</button>
                <button type="button" className={communicationScope === 'external' ? 'active' : ''} aria-label="切换到公司外通讯" title="公司外：好友与群聊" aria-pressed={communicationScope === 'external'} onClick={() => onCommunicationScopeChange?.('external')}>公司外<NoticeBadge count={externalUnreadCount} /></button>
              </div>
            )}
            <button className="ghost-button" type="button" onClick={onClose}>{detailOnly ? '关闭' : scopeConversationId ? '关闭设置' : '返回办公室'}</button>
          </div>
        </header>
        <div className={communicationMode ? 'employee-communication-layout' : 'employee-management-content'}>
          {communicationMode && communicationScope === 'external' ? (
            <section className="employee-external-communication-pane" aria-label="公司外通讯">
              {externalCommunicationPanel?.({ onOpenOwnSecretaryChat: openOwnSecretaryChatFromExternal }) || <div className="team-empty-state">公司外通讯尚未就绪。</div>}
            </section>
          ) : (
        <div
          className={communicationMode
            ? `employee-communication-workspace ${teamContextOpen ? 'team-context-open' : 'team-context-collapsed'}`
            : 'employee-management-workbench-shell'}
          style={communicationMode ? teamContextLayoutStyle : undefined}
        >
        <section
          className="team-panel team-employees-panel employee-management-panel employee-management-workbench"
          style={employeeDirectoryLayoutStyle}
        >
          {!detailOnly && <aside className={employeeDirectoryCollapsed ? 'employee-directory-pane collapsed' : 'employee-directory-pane'}>
            <div className="team-panel-header">
              <div className="employee-directory-heading">
                <strong>{scopeConversationId ? '团队成员' : '公司成员'}</strong>
                <button
                  type="button"
                  className="employee-directory-create-team"
                  onClick={scopeConversationId ? onCreateEmployee : onCreateTeam}
                  aria-label={scopeConversationId ? '添加员工' : '新建团队'}
                  title={scopeConversationId ? '添加员工' : '新建团队'}
                  disabled={scopeConversationId ? !onCreateEmployee : false}
                >
                  <svg className="employee-directory-create-team-icon" viewBox="0 0 24 24" fill="none" aria-hidden="true">
                    <circle cx="8" cy="8" r="3.25" />
                    <path d="M2.75 19c0-3.15 2.35-5.25 5.25-5.25s5.25 2.1 5.25 5.25" />
                    <path d="M13.75 5.35a3.2 3.2 0 0 1 0 5.3" />
                    <path d="M15.5 14.25c1.75.6 2.9 2 3.15 3.75" />
                    <path d="M19 4.75v6.5M15.75 8h6.5" />
                  </svg>
                </button>
              </div>
              <span>{scopeConversationId ? `${visibleEmployees.length} 人` : `${visibleEmployees.length} / ${employees.length}`}</span>
            </div>
            {!scopeConversationId && clearNoticeButton.visible && (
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
            <div className="employee-directory-list" role="list" aria-label={scopeConversationId ? '团队成员' : '公司成员'}>
              {scopeConversationId && visibleEmployees.slice().sort(employeeDirectorySort).map((employee) => (
                <button
                  key={employee.id}
                  type="button"
                  className={employee.id === selectedEmployeeId ? 'employee-directory-person active' : 'employee-directory-person'}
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
                </button>
              ))}
              {!scopeConversationId && <>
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
              </>}
              {loading && <div className="team-empty-state">正在读取员工目录...</div>}
              {!loading && error && <div className="team-empty-state">读取员工目录失败：{error}</div>}
              {!loading && !error && employees.length === 0 && <div className="team-empty-state">公司员工目录还没有员工。</div>}
              {!loading && !error && employees.length > 0 && visibleEmployees.length === 0 && <div className="team-empty-state">没有符合条件的员工。</div>}
            </div>
            {!employeeDirectoryCollapsed && (
              <div
                className="employee-directory-resizer"
                role="separator"
                aria-label={scopeConversationId ? '调整团队成员列表宽度' : '调整公司成员列表宽度'}
                aria-orientation="vertical"
                aria-valuemin={EMPLOYEE_DIRECTORY_MIN_WIDTH}
                aria-valuemax={employeeDirectoryPanelWidth(EMPLOYEE_DIRECTORY_MAX_WIDTH, window.innerWidth)}
                aria-valuenow={Math.round(employeeDirectoryWidth)}
                tabIndex={0}
                title="拖动调整宽度，双击恢复默认"
                onPointerDown={startEmployeeDirectoryResize}
                onDoubleClick={() => {
                  setEmployeeDirectoryCollapsed(false);
                  setClampedEmployeeDirectoryWidth(EMPLOYEE_DIRECTORY_DEFAULT_WIDTH);
                }}
                onKeyDown={handleEmployeeDirectoryResizeKeyDown}
              />
            )}
            {employeeDirectoryCollapsed && (
              <button
                type="button"
                className="employee-directory-expand"
                onClick={() => setEmployeeDirectoryCollapsed(false)}
                aria-label="展开公司成员列表"
                title="展开公司成员列表"
              >
                <svg viewBox="0 0 24 24" fill="none" aria-hidden="true">
                  <path d="M4 4v16" />
                  <path d="m9 6 6 6-6 6" />
                </svg>
              </button>
            )}
          </aside>}
          <section className="employee-detail-pane" aria-label="员工详情">
            {!selectedEmployee && !groupChatSelected && <div className="team-empty-state">请选择一个员工。</div>}
            {(selectedEmployee || groupChatSelected) && (
              <>
                {!detailOnly && <nav className="employee-detail-tabs" aria-label="员工详情页签">
                  <button type="button" className={activeTab === 'basic' ? 'active' : ''} onClick={() => setActiveTab('basic')}>基本信息</button>
                  {!scopeConversationId && <button type="button" className={activeTab === 'chat' ? 'active' : ''} onClick={openChatTab}>聊天</button>}
                  <button type="button" className={activeTab === 'capability' ? 'active' : ''} onClick={() => setActiveTab('capability')}>能力配置</button>
                </nav>}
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
                          <span>{selectedEmployee.title || selectedEmployee.sourceTemplateId || '-'}</span>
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
                                ) : item.action === 'configure_personality' ? (
                                  <span className="employee-basic-value-row">
                                    <span title={selectedEmployee.personality || '未设置性格'}>{item.value}</span>
                                    <button
                                      className="employee-gender-change-button"
                                      type="button"
                                      onClick={() => openPersonalityDialog(selectedEmployee)}
                                      disabled={busyEmployeeId === selectedEmployee.id}
                                      title="配置员工性格"
                                    >
                                      配置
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
                        <span>员工独立能力：{selectedAgentConfig?.name || selectedEmployee.title || selectedEmployee.sourceTemplateId}</span>
                      </div>
                    </section>
                    <section className="employee-model-inline">
                      <div>
                        <strong>模型与思考</strong>
                        <span>{modelDraft || defaultModelLabel} · 思考：{reasoningEffortSummary}</span>
                      </div>
                      <div className="employee-model-picker" ref={employeeModelPickerRef}>
                        <span className="employee-model-label">模型</span>
                        <button
                          className="employee-model-trigger"
                          type="button"
                          onClick={() => setModelMenuOpen((current) => !current)}
                          onKeyDown={(event) => {
                            if (event.key === 'ArrowDown') {
                              event.preventDefault();
                              setModelMenuOpen(true);
                            }
                          }}
                          disabled={busyEmployeeId === selectedEmployee.id}
                          aria-label={`配置 ${selectedEmployee.name || selectedEmployee.id} 的模型`}
                          aria-haspopup="listbox"
                          aria-expanded={modelMenuOpen}
                        >
                          <span>{modelDraft || defaultModelLabel}</span>
                          <svg viewBox="0 0 16 16" aria-hidden="true">
                            <path d="M4 6l4 4 4-4" />
                          </svg>
                        </button>
                        {modelMenuOpen && modelMenuStyle && createPortal(
                          <div ref={employeeModelMenuRef} className="employee-model-menu" role="listbox" aria-label="可用模型" style={modelMenuStyle}>
                            <button
                              className={!modelDraft ? 'active' : ''}
                              type="button"
                              role="option"
                              aria-selected={!modelDraft}
                              onClick={() => {
                                setModelDraft('');
                                if (!employeeModelSupportsReasoningEffort(modelCatalogOptions, companyDefaultModel)) {
                                  setReasoningEffortDraft('');
                                }
                                setModelMenuOpen(false);
                              }}
                            >
                              {defaultModelLabel}
                            </button>
                            {modelOptions.map((model) => (
                              <button
                                className={modelDraft === model ? 'active' : ''}
                                type="button"
                                key={model}
                                role="option"
                                aria-selected={modelDraft === model}
                                onClick={() => {
                                  setModelDraft(model);
                                  if (!employeeModelSupportsReasoningEffort(modelCatalogOptions, model)) {
                                    setReasoningEffortDraft('');
                                  }
                                  setModelMenuOpen(false);
                                }}
                              >
                                {model}
                              </button>
                            ))}
                            {selectedEmployee.modelName && !modelOptions.includes(selectedEmployee.modelName) && (
                              <button
                                className={modelDraft === selectedEmployee.modelName ? 'active' : ''}
                                type="button"
                                role="option"
                                aria-selected={modelDraft === selectedEmployee.modelName}
                                onClick={() => {
                                  const model = selectedEmployee.modelName || '';
                                  setModelDraft(model);
                                  if (!employeeModelSupportsReasoningEffort(modelCatalogOptions, model)) {
                                    setReasoningEffortDraft('');
                                  }
                                  setModelMenuOpen(false);
                                }}
                              >
                                {selectedEmployee.modelName}
                              </button>
                            )}
                          </div>,
                          document.body,
                        )}
                      </div>
                      <label className="employee-reasoning-picker">
                        <span>思考强度</span>
                        <select
                          aria-label={`配置 ${selectedEmployee.name || selectedEmployee.id} 的思考强度`}
                          value={reasoningEffortSupported ? reasoningEffortDraft : ''}
                          onChange={(event) => setReasoningEffortDraft(event.target.value)}
                          disabled={busyEmployeeId === selectedEmployee.id || !reasoningEffortSupported}
                        >
                          {!reasoningEffortSupported ? (
                            <option value="">当前模型不支持</option>
                          ) : (
                            <>
                              <option value="">{employeeReasoningEffortLabel('', companyDefaultReasoningEffort)}</option>
                              <option value="low">低</option>
                              <option value="medium">中</option>
                              <option value="high">高</option>
                              <option value="xhigh">很高</option>
                            </>
                          )}
                        </select>
                      </label>
                      <button
                        className="team-employee-config-button"
                        type="button"
                        onClick={() => saveEmployeeModelConfig(selectedEmployee, modelDraft, reasoningEffortSupported ? reasoningEffortDraft : '')}
                        disabled={busyEmployeeId === selectedEmployee.id
                          || (modelDraft === (selectedEmployee.modelName || '')
                            && (reasoningEffortSupported ? reasoningEffortDraft : '') === selectedEmployeeReasoningEffort)}
                      >
                        {busyEmployeeId === selectedEmployee.id ? '保存中' : '保存'}
                      </button>
                    </section>
                    <section className="employee-capability-summary" aria-label="能力统计">
                      <article>
                        <div>
                          <span>能力来源</span>
                          <strong>{employeeCapabilitySourceLabel()}</strong>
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
                {selectedEmployee && personalityDialogOpen && (
                  <div className="employee-model-backdrop employee-appearance-backdrop" role="presentation" onMouseDown={(event) => {
                    if (event.target === event.currentTarget && busyEmployeeId !== selectedEmployee.id) setPersonalityDialogOpen(false);
                  }}>
                    <section className="employee-model-dialog employee-personality-dialog" role="dialog" aria-modal="true" aria-labelledby="employee-personality-title">
                      <header className="dialog-header employee-personality-dialog-header">
                        <div>
                          <h2 id="employee-personality-title">员工性格</h2>
                          <span>
                            {selectedEmployee.name || selectedEmployee.id}
                            {' · '}
                            {(selectedEmployee.personality || '').trim() ? '已设置' : '未设置'}
                          </span>
                        </div>
                        <button
                          className="employee-personality-close"
                          type="button"
                          aria-label="关闭性格配置"
                          onClick={() => setPersonalityDialogOpen(false)}
                          disabled={busyEmployeeId === selectedEmployee.id}
                        >
                          ×
                        </button>
                      </header>
                      <div className="employee-model-dialog-body employee-personality-dialog-body">
                        <div className="employee-personality-editor">
                          <textarea
                            aria-label="性格描述"
                            value={personalityDraft}
                            onChange={(event) => setPersonalityDraft(event.target.value)}
                            rows={7}
                            maxLength={EMPLOYEE_PERSONALITY_MAX_LENGTH}
                            placeholder="例如：冷静专业，习惯先给结论，再整理风险和下一步。"
                          />
                          <span className="employee-personality-character-count">
                            {personalityDraft.length}/{EMPLOYEE_PERSONALITY_MAX_LENGTH}
                          </span>
                        </div>
                      </div>
                      <footer className="employee-personality-dialog-actions">
                        <button
                          className="employee-personality-clear-button"
                          type="button"
                          onClick={() => setPersonalityDraft('')}
                          disabled={!personalityDraft || busyEmployeeId === selectedEmployee.id}
                        >
                          清除内容
                        </button>
                        <div>
                          <button className="ghost-button" type="button" onClick={() => setPersonalityDialogOpen(false)} disabled={busyEmployeeId === selectedEmployee.id}>取消</button>
                          <button
                            className="team-employee-config-button"
                            type="button"
                            onClick={() => saveEmployeePersonality(selectedEmployee)}
                            disabled={busyEmployeeId === selectedEmployee.id || personalityDraft.trim() === (selectedEmployee.personality || '').trim()}
                          >
                            {busyEmployeeId === selectedEmployee.id ? '保存中' : '保存性格'}
                          </button>
                        </div>
                      </footer>
                    </section>
                  </div>
                )}
                {personalityError && (
                  <div className="employee-model-backdrop employee-personality-error-backdrop" role="presentation" onMouseDown={(event) => {
                    if (event.target === event.currentTarget) setPersonalityError('');
                  }}>
                    <section className="team-error-dialog employee-personality-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="employee-personality-error-title">
                      <div className="dialog-header">
                        <h2 id="employee-personality-error-title">无法保存性格</h2>
                        <button className="dialog-close" type="button" onClick={() => setPersonalityError('')} aria-label="关闭">×</button>
                      </div>
                      <div className="dialog-body team-error-dialog-body"><p>{personalityError}</p></div>
                      <div className="dialog-actions"><button className="team-error-confirm-button" type="button" onClick={() => setPersonalityError('')}>知道了</button></div>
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
        {communicationMode && teamContextOpen && (
          <aside className="employee-team-context-pane" aria-label="团队工作区">
            <div
              className="employee-team-context-resizer"
              role="separator"
              aria-label="调整团队侧栏宽度"
              aria-orientation="vertical"
              onPointerDown={startTeamContextResize}
            />
            {teamContextAvailable && teamContextPanel ? teamContextPanel : (
              <div className="employee-team-context-empty">
                <img src="/assets/ui-icons/pixel-office-actions/project-management.png" alt="" aria-hidden="true" />
                <strong>选择一个团队</strong>
                <span>团队看板、状态、Git 变更、项目文件和终端会显示在这里。</span>
              </div>
            )}
          </aside>
        )}
        {communicationMode && (
          <aside className="employee-team-context-rail" aria-label="团队工具栏">
            {TEAM_CONTEXT_TOOL_ITEMS.map((item) => {
              const active = teamContextOpen && teamContextActiveTab === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  className={active ? 'active' : ''}
                  aria-pressed={active}
                  onClick={() => toggleTeamContextTab(item.id)}
                  title={active ? `收起${item.label}` : `打开${item.label}`}
                >
                  <img src={item.icon} alt="" aria-hidden="true" />
                  <span>{item.label}</span>
                </button>
              );
            })}
          </aside>
        )}
        </div>
          )}
        </div>
      </section>
    </main>
  );
}

function selectedEmployeeCurrentAppearance(employee: Employee, index: number) {
  return agentOfficeAppearance({
    id: employee.participantId || employee.id,
    type: employee.sourceTemplateId || employee.role || 'employee',
    name: employee.name || employee.id,
    title: employee.title,
    role: employee.role,
    description: employee.description,
    joinedAt: employee.createdAt,
    appearance: employee.appearance,
  }, index);
}

function emptyToolbox(): AgentToolboxConfig {
  return { toolGroups: [], tools: [], disabledTools: [], skills: [], disabledMcpServers: [] };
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
    disabledMcpServers: uniqueStrings(toolbox.disabledMcpServers || []),
  };
}

function employeeEffectiveToolbox(employee: Employee): AgentToolboxConfig {
  return cloneToolbox(employee.effectiveToolbox || employee.runtimeConfig?.toolbox || employee.toolboxOverride || emptyToolbox());
}

function employeeConfiguredToolbox(employee: Employee): AgentToolboxConfig {
  return cloneToolbox(employee.runtimeConfig?.toolbox || employee.toolboxOverride || emptyToolbox());
}

function employeeToolConfigurable(employee: Employee, tool?: ToolOption) {
  if (!tool) return true;
  if ((employee.lockedToolNames || []).includes(tool.name)) return false;
  return toolConfigurableForRole(tool, employee.role);
}

function employeeToolSelected(toolbox: AgentToolboxConfig, tool: ToolOption | undefined, employee: Employee | null) {
  if (!tool || !employee) return false;
  if (!toolAvailable(tool)) return false;
  if ((employee.lockedToolNames || []).includes(tool.name) || toolRequiredForRole(tool, employee.role)) return true;
  if (!toolAllowedForRole(tool, employee.role)) return false;
  return toolboxToolSelected(toolbox, tool);
}

function employeeToolRank(employee: Employee, tool: ToolOption) {
  if ((employee.lockedToolNames || []).includes(tool.name) || toolRequiredForRole(tool, employee.role)) return 0;
  if (toolConfigurableForRole(tool, employee.role)) return 1;
  return 2;
}

function capabilityToolboxKey(kind: CapabilityTab): keyof AgentToolboxConfig {
  if (kind === 'skills') return 'skills';
  if (kind === 'mcp') return 'disabledMcpServers';
  return 'tools';
}

function capabilityCount(values: string[], total: number) {
  return values.includes('*') ? total : values.filter(Boolean).length;
}

function toolboxToolSelected(toolbox: AgentToolboxConfig, tool?: ToolOption) {
  if (!tool) return false;
  if (!toolAvailable(tool)) return false;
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
