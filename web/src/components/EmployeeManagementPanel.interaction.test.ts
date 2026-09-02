// @ts-nocheck
import { readFileSync } from 'node:fs';
import { employeeAppearanceOptions, employeeAppearanceSuccessConfirmLabel, employeeAppearanceSuccessTitle, employeeAppearanceUpdateButtonLabel, employeeBasicInfoItems, employeeCapabilitySourceLabel, employeeChatSelectionNeedsSync, employeeCommunicationDirectoryEmployees, employeeDefaultModelLabel, employeeDirectoryAvatarSrc, employeeGenderChangeButtonLabel, employeeModelMenuLayout, employeeModelOptionValue, employeeModelSupportsReasoningEffort, employeeNoticeClearButtonState, employeePreferredSelectionId, employeeReasoningEffortLabel, employeeWithAppearance, employeeWithGender } from './EmployeeManagementPanel.helpers';
import { EMPLOYEE_DIRECTORY_COLLAPSED_WIDTH, EMPLOYEE_DIRECTORY_DEFAULT_WIDTH, employeeDirectoryPanelWidth, employeeDirectoryShouldCollapse, employeeDirectoryTeamKey } from './EmployeeManagementPanel.directory';
import { APPEARANCE_GENDER_MANIFEST_SOURCE } from '../utils/officeAppearance';
import { employeePersonalitySummary } from '../utils/employeePersonality';
import { systemToolStatusLabel, toolConfigurableForRole, toolRequiredForRole } from '../utils/systemToolPolicy';
import appearanceGenderManifest from '../utils/officeAppearance.generated.json';

const employeeManagementPanelSource = readFileSync(new URL('./EmployeeManagementPanel.tsx', import.meta.url), 'utf8');
const settingsPanelSource = readFileSync(new URL('./SettingsPanel.tsx', import.meta.url), 'utf8');
const createEmployeeDialogSource = readFileSync(new URL('./CreateEmployeeDialog.tsx', import.meta.url), 'utf8');
const appSource = readFileSync(new URL('../App.tsx', import.meta.url), 'utf8');
const newConversationDialogSource = readFileSync(new URL('./NewConversationDialog.tsx', import.meta.url), 'utf8');
const teamHomeCssSource = readFileSync(new URL('../styles/team-home.css', import.meta.url), 'utf8');
const appShellCssSource = readFileSync(new URL('../styles/app-shell.css', import.meta.url), 'utf8');

const reminderSystemTool = {
  name: 'register_reminder',
  description: '注册提醒',
  permissionMode: 'none',
  systemManaged: true,
  requiredRoles: ['employee', 'team_leader', 'executive_assistant'],
  allowedRoles: ['employee', 'team_leader', 'executive_assistant'],
};

const disabledMemorySystemTool = {
  name: 'memory_search',
  description: '搜索长期记忆',
  permissionMode: 'readonly',
  systemManaged: true,
  requiredRoles: ['employee', 'team_leader', 'executive_assistant'],
  allowedRoles: ['employee', 'team_leader', 'executive_assistant'],
  available: false,
  unavailableReason: '长期记忆未开启',
};

for (const [role, label] of [['employee', '普通员工能力'], ['team_leader', '负责人能力'], ['executive_assistant', '秘书能力']] as const) {
  if (!toolRequiredForRole(reminderSystemTool, role) || toolConfigurableForRole(reminderSystemTool, role) || systemToolStatusLabel(reminderSystemTool, role) !== label) {
    throw new Error(`提醒管理必须为 ${role} 的锁定系统能力`);
  }
}

if (toolRequiredForRole(disabledMemorySystemTool, 'employee')
  || toolConfigurableForRole(disabledMemorySystemTool, 'employee')
  || systemToolStatusLabel(disabledMemorySystemTool, 'employee') !== '长期记忆未开启') {
  throw new Error('关闭长期记忆后，记忆工具必须保持系统锁定并显示未开启状态');
}

if (!employeeManagementPanelSource.includes('if (!toolAvailable(tool)) return false;')
  || !employeeManagementPanelSource.includes('void listToolOptions().then(setToolOptions).catch(() => {});')
  || !employeeManagementPanelSource.includes('renderEmployeeToolSection(true)')
  || !employeeManagementPanelSource.includes('renderEmployeeToolSection(false)')
  || !settingsPanelSource.includes('void listToolOptions().then(setToolOptions).catch(() => {});')
  || !createEmployeeDialogSource.includes('renderToolSections()')
  || !createEmployeeDialogSource.includes('systemToolStatusLabel(tool, role)')) {
  throw new Error('岗位与员工能力入口必须同步长期记忆工具的系统可用状态');
}

if (employeeDirectoryPanelWidth(120, 1280) !== 200
  || employeeDirectoryPanelWidth(480, 1280) !== 420
  || employeeDirectoryPanelWidth(420, 600) !== 220
  || EMPLOYEE_DIRECTORY_DEFAULT_WIDTH !== 260) {
  throw new Error('公司成员列表宽度必须限制在安全范围内，并根据小窗口进一步收紧');
}

if (!employeeDirectoryShouldCollapse(176)
  || employeeDirectoryShouldCollapse(177)
  || EMPLOYEE_DIRECTORY_COLLAPSED_WIDTH !== 44) {
  throw new Error('公司成员列表拖过吸附阈值后应折叠成窄栏');
}

if (!employeeManagementPanelSource.includes('className="employee-directory-resizer"')
  || !employeeManagementPanelSource.includes('onPointerDown={startEmployeeDirectoryResize}')
  || !employeeManagementPanelSource.includes('onKeyDown={handleEmployeeDirectoryResizeKeyDown}')
  || !employeeManagementPanelSource.includes("aria-label={scopeConversationId ? '调整团队成员列表宽度' : '调整公司成员列表宽度'}")
  || !employeeManagementPanelSource.includes('aria-label="展开公司成员列表"')
  || !employeeManagementPanelSource.includes('employeeDirectoryShouldCollapse(requestedWidth)')
  || !teamHomeCssSource.includes('grid-template-columns: var(--employee-directory-width, 260px) minmax(0, 1fr);')) {
  throw new Error('公司成员列表应支持鼠标拖动、键盘调整、吸附收起和重新展开');
}

if (!employeeManagementPanelSource.includes('className="employee-directory-create-team"')
  || !employeeManagementPanelSource.includes('onClick={scopeConversationId ? onCreateEmployee : onCreateTeam}')
  || !employeeManagementPanelSource.includes("aria-label={scopeConversationId ? '添加员工' : '新建团队'}")
  || !employeeManagementPanelSource.includes('employee-directory-create-team-icon')
  || !employeeManagementPanelSource.includes('M19 4.75v6.5M15.75 8h6.5')) {
  throw new Error('公司成员与团队设置标题旁应提供对应的新建团队或添加员工按钮');
}

if (!appSource.includes('onCreateTeam={() => setNewConversationOpen(true)}')) {
  throw new Error('公司成员页的新建团队按钮必须打开正式创建团队弹窗');
}

if (!appSource.includes('await refreshWorkspaceOptions();\n    setEmployeeDirectoryRefreshVersion((current) => current + 1);')) {
  throw new Error('页面创建团队成功后必须刷新公司成员目录');
}

if (!newConversationDialogSource.includes('modal-backdrop new-conversation-backdrop')) {
  throw new Error('创建团队弹窗必须覆盖公司成员页，不能被页面内容遮挡');
}

if (!newConversationDialogSource.includes('suggestedTeamName')
  || !newConversationDialogSource.includes("const [teamName, setTeamName] = useState('')")
  || !newConversationDialogSource.includes("setTeamName('')")
  || !newConversationDialogSource.includes('留空后根据第一条消息自动生成（暂用${suggestedTeamName}）')
  || !newConversationDialogSource.includes('onCreate(selectedPath, creationMode, selectedTeamTemplateId, selectedTeamName)')
  || !appSource.includes('suggestedTeamName={nextDefaultTeamName(conversations)}')) {
  throw new Error('创建团队时应仅提示临时顺序名称，名称留空时必须交由首条消息自动命名');
}

if (!appShellCssSource.includes('.team-delete-backdrop {\n  z-index: 1600;')) {
  throw new Error('公司通讯中的解散团队确认弹窗必须显示在通讯页面之上');
}

if (!employeeManagementPanelSource.includes('detailOnly')
  || !employeeManagementPanelSource.includes('employee-detail-only-page')
  || !employeeManagementPanelSource.includes("initialTab === 'capability' ? '编辑能力' : '员工资料'")
  || !employeeManagementPanelSource.includes("initialTab === 'capability' ? '配置员工的模型、工具、技能与 MCP。' : '查看员工基本信息。'")
  || !employeeManagementPanelSource.includes('!detailOnly && <nav className="employee-detail-tabs"')
  || !teamHomeCssSource.includes('width: min(1440px, calc(100% - 28px));')
  || teamHomeCssSource.includes('width: min(720px, 100vw);')) {
  throw new Error('员工资料与能力编辑应分别打开全屏页面，不能共用页签或显示为右侧半屏抽屉');
}

if (!employeeManagementPanelSource.includes('scopeConversationId')
  || !employeeManagementPanelSource.includes("employees.filter((employee) => employee.conversationId === scopeConversationId)")
  || !employeeManagementPanelSource.includes("scopeConversationId ? '团队成员' : '公司成员'")
  || !employeeManagementPanelSource.includes("scopeConversationId ? `${scopeTitle || '团队'}设置`")) {
  throw new Error('团队设置覆盖层必须按当前会话过滤员工，并使用团队级标题和成员列表');
}

if (APPEARANCE_GENDER_MANIFEST_SOURCE !== 'web/public/assets/office-sprites/appearance-genders') {
  throw new Error('员工形象性别分类必须来自目录 manifest，不能在前端代码里硬编码');
}

const normalOptions = employeeAppearanceOptions({ role: 'employee', sourceTemplateId: '001', gender: 'female', appearance: 'style-02' });

if (employeeAppearanceUpdateButtonLabel() !== '整容') {
  throw new Error('员工基本信息中的更换形象按钮应显示为“整容”');
}

if (employeeGenderChangeButtonLabel('female') !== '变性为男') {
  throw new Error('女性员工基本信息中的变性按钮应显示为“变性为男”');
}

if (employeeCapabilitySourceLabel() !== '员工独立' || employeeDefaultModelLabel() !== '使用公司默认模型') {
  throw new Error('员工能力页不应继续显示继承岗位或恢复岗位默认配置的旧语义');
}

if (employeeDefaultModelLabel('custom/deepseek-v4-flash') !== '公司默认：custom/deepseek-v4-flash') {
  throw new Error('员工模型选择器必须显示公司默认实际对应的模型');
}

if (employeeReasoningEffortLabel('', 'medium') !== '继承默认（中）'
  || employeeReasoningEffortLabel('low') !== '低'
  || employeeReasoningEffortLabel('high') !== '高'
  || employeeReasoningEffortLabel('xhigh') !== '很高') {
  throw new Error('员工思考强度必须提供继承默认、低、中、高的清晰中文标签');
}

const reasoningModels = [
  { id: 'openai/gpt-5.2', display_name: 'gpt-5.2', providerName: 'openai', modelId: 'gpt-5.2', supportsReasoningEffort: true },
  { id: 'openai/gpt-4o', display_name: 'gpt-4o', providerName: 'openai', modelId: 'gpt-4o', supportsReasoningEffort: false },
];
if (!employeeModelSupportsReasoningEffort(reasoningModels, 'openai/gpt-5.2')
  || employeeModelSupportsReasoningEffort(reasoningModels, 'openai/gpt-4o')
  || employeeModelSupportsReasoningEffort(reasoningModels, 'custom/unknown')) {
  throw new Error('员工思考强度必须按模型能力位保守启用');
}

if (!employeeManagementPanelSource.includes('loadModelSettings()')
  || !employeeManagementPanelSource.includes('employeeDefaultModelLabel(companyDefaultModel)')) {
  throw new Error('员工模型选择器必须加载公司默认模型并生成可见标签');
}

if (!employeeManagementPanelSource.includes('className="employee-model-trigger"')
  || !employeeManagementPanelSource.includes('onClick={() => setModelMenuOpen((current) => !current)}')
  || !employeeManagementPanelSource.includes('className="employee-model-menu" role="listbox"')
  || !employeeManagementPanelSource.includes('createPortal(')
  || !teamHomeCssSource.includes('position: fixed;\n  z-index: 1800;')
  || !teamHomeCssSource.includes('.employee-model-menu button.active')) {
  throw new Error('员工模型选择必须使用点击结束后才展开的顶层菜单，避免误选并防止被页面裁剪');
}

if (!employeeManagementPanelSource.includes('employeeModelSupportsReasoningEffort(modelCatalogOptions, effectiveModelDraft)')
  || !employeeManagementPanelSource.includes('updateEmployeeModelConfig(employee.id, modelName, reasoningEffort)')
  || !employeeManagementPanelSource.includes('当前模型不支持')
  || !employeeManagementPanelSource.includes('<option value="low">低</option>')
  || !employeeManagementPanelSource.includes('<option value="medium">中</option>')
  || !employeeManagementPanelSource.includes('<option value="high">高</option>')) {
  throw new Error('员工能力页必须展示思考强度，并根据模型能力动态禁用和保存员工覆盖');
}

if (!employeeManagementPanelSource.includes('<span className="employee-model-label">模型</span>')
  || !teamHomeCssSource.includes('.employee-model-inline .employee-model-label,')
  || !teamHomeCssSource.includes('align-items: end;')) {
  throw new Error('模型和思考强度控件必须使用一致的顶部标签并底部对齐');
}

const modelMenuBelow = employeeModelMenuLayout(
  { top: 120, right: 620, bottom: 154, left: 340, width: 280 },
  1280,
  900,
  620,
);
const modelMenuAbove = employeeModelMenuLayout(
  { top: 700, right: 1240, bottom: 734, left: 960, width: 280 },
  1200,
  800,
  620,
);
if (modelMenuBelow.top !== 159 || modelMenuBelow.bottom !== undefined || modelMenuBelow.maxHeight !== 620
  || modelMenuAbove.top !== undefined || modelMenuAbove.bottom !== 105 || modelMenuAbove.left !== 912 || modelMenuAbove.maxHeight !== 620) {
  throw new Error('员工模型菜单应优先使用空间更充足的方向，并始终限制在可见视口内');
}

const clearNoticeButton = employeeNoticeClearButtonState({ totalUnread: 41 });

if (!clearNoticeButton.visible || clearNoticeButton.disabled || clearNoticeButton.label !== '清空提醒' || clearNoticeButton.title !== '清空全部 41 条提醒') {
  throw new Error('公司成员下面应显示可点击的一键清空提醒按钮，并标明将清空全部未读提醒');
}

const emptyNoticeButton = employeeNoticeClearButtonState({ totalUnread: 0 });

if (!emptyNoticeButton.visible || !emptyNoticeButton.disabled || emptyNoticeButton.title !== '暂无未读提醒') {
  throw new Error('没有未读提醒时仍应保留清空提醒按钮位置，但按钮不可点击');
}

if (normalOptions.length !== 3) {
  throw new Error('女性普通员工整容弹窗应只提供 3 个女性员工形象');
}

if (normalOptions.map((option) => option.value).join(',') !== appearanceGenderManifest.roles.employee.female.join(',')) {
  throw new Error('女性普通员工整容弹窗应按性别只列出女性形象');
}

if (!normalOptions.some((option) => option.value === 'style-02' && option.selected)) {
  throw new Error('整容弹窗应标记当前员工正在使用的形象');
}

if (!normalOptions.every((option) => option.previewSrc.startsWith('/assets/office-sprites/character-bases/'))) {
  throw new Error('员工整容预览应使用独立精致形象图，不能直接引用场景 Q 版动作图');
}

const maleOptions = employeeAppearanceOptions({ role: 'employee', sourceTemplateId: '001', gender: 'male', appearance: 'style-04' });

if (maleOptions.map((option) => option.value).join(',') !== appearanceGenderManifest.roles.employee.male.join(',')) {
  throw new Error('男性普通员工整容弹窗应按性别只列出男性形象');
}

const assistantOptions = employeeAppearanceOptions({ role: 'executive_assistant', sourceTemplateId: 'executive_assistant', gender: 'female', appearance: 'assistant-03' });

if (assistantOptions.length !== 4 || assistantOptions[0]?.value !== 'assistant-01' || assistantOptions[3]?.value !== 'assistant-04') {
  throw new Error('董事长助理整容弹窗应只提供助理独立形象');
}

if (assistantOptions[2]?.previewSrc !== '/assets/office-sprites/character-bases/assistant-03.png') {
  throw new Error('董事长助理整容预览应使用对应助理的独立精致形象图');
}

const basicItems = employeeBasicInfoItems({
  id: '0007',
  sourceTemplateId: '001',
  participantId: 'agent-a',
  conversationId: 'conv-a',
  workspacePath: '',
  teamId: 'T0002',
  teamName: '开发团队',
  name: '傅舟',
  title: '通用工程师',
  role: 'employee',
  status: 'active',
  gender: 'female',
  personality: '专业稳重，表达冷静可靠；先给结论，再说明依据、风险和下一步。',
  createdAt: '',
  updatedAt: '',
});

if (basicItems.map((item) => item.label).join(',') !== '姓名,工号,性别,性格,岗位,Role,团队,状态') {
  throw new Error('基本信息区应集中展示姓名、工号、性别、性格、岗位、Role、团队和状态');
}

if (basicItems[2]?.value !== '女') {
  throw new Error('基本信息区应展示员工性别');
}

if (basicItems[2]?.action !== 'change_gender') {
  throw new Error('变性按钮应跟随基本信息里的性别字段展示');
}

if (basicItems[3]?.action !== 'configure_personality' || !basicItems[3]?.value.endsWith('…')) {
  throw new Error('员工基本信息应展示性格摘要并提供独立配置入口');
}

if (basicItems[6]?.value !== '开发团队' || basicItems[6]?.subValue !== 'T0002') {
  throw new Error('团队信息应在基本信息区保留团队名称和团队编号');
}

if (employeePersonalitySummary('') !== '未设置') {
  throw new Error('未配置性格的员工应明确显示“未设置”');
}

const employeeDirectoryPhoto = employeeDirectoryAvatarSrc({
  id: '0001',
  sourceTemplateId: 'executive_assistant',
  participantId: 'assistant',
  conversationId: 'company',
  workspacePath: '',
  teamId: 'T0001',
  teamName: '董事长办公室',
  name: '苏晚',
  title: '董事长助理',
  role: 'executive_assistant',
  status: 'active',
  gender: 'female',
  appearance: 'assistant-01',
  createdAt: '',
  updatedAt: '',
}, 1);

if (employeeDirectoryPhoto !== '/assets/office-sprites/character-bases/assistant-01.png') {
  throw new Error('员工列表和工卡照片应使用独立精致形象图，不能使用场景动作精灵图');
}

const assistantEmployee = {
  id: '0001',
  sourceTemplateId: 'executive_assistant',
  participantId: 'assistant',
  conversationId: 'company',
  workspacePath: '',
  teamId: 'company',
  teamName: '董事长办公室',
  name: '苏晚',
  title: '董事长助理',
  role: 'executive_assistant',
  status: 'active',
  gender: 'female',
  appearance: 'assistant-01',
  createdAt: '',
  updatedAt: '',
};

const chairmanEmployee = {
  ...assistantEmployee,
  id: '0000',
  participantId: 'chairman',
  name: '董事长',
  title: '董事长',
  role: 'chairman',
  appearance: 'chairman-01',
};

const departedEmployee = {
  ...assistantEmployee,
  id: '0099',
  participantId: 'departed-agent',
  conversationId: 'deleted-conversation',
  name: '已离职员工',
  role: 'employee',
  status: 'inactive',
};

const inactiveAssistantEmployee = {
  ...assistantEmployee,
  status: 'inactive',
};

const activeEmployeeWithoutConversation = {
  ...assistantEmployee,
  id: '0100',
  participantId: 'orphan-agent',
  conversationId: 'missing-conversation',
  name: '无会话员工',
  role: 'employee',
};

const inactiveEmployeeInExistingTeam = {
  ...assistantEmployee,
  id: '0101',
  participantId: 'existing-agent',
  conversationId: 'existing-conversation',
  name: '现存团队成员',
  role: 'employee',
  status: 'inactive',
};

const communicationEmployees = employeeCommunicationDirectoryEmployees(
  [inactiveAssistantEmployee, inactiveEmployeeInExistingTeam, departedEmployee, activeEmployeeWithoutConversation],
  [
    {
      id: inactiveAssistantEmployee.conversationId,
      participants: [{ id: inactiveAssistantEmployee.participantId, employeeId: inactiveAssistantEmployee.id }],
    },
    {
      id: inactiveEmployeeInExistingTeam.conversationId,
      participants: [{ id: inactiveEmployeeInExistingTeam.participantId, employeeId: inactiveEmployeeInExistingTeam.id }],
    },
  ],
);

if (communicationEmployees.map((employee) => employee.id).join(',') !== `${inactiveAssistantEmployee.id},${inactiveEmployeeInExistingTeam.id}`) {
  throw new Error('公司通讯应按现存会话成员展示团队，并隐藏已解散团队和缺少会话的僵尸员工');
}

if (employeeBasicInfoItems(chairmanEmployee).some((item) => item.label === '性格')) {
  throw new Error('董事长代表用户本人，不应显示员工性格配置');
}

if (employeePreferredSelectionId([chairmanEmployee, assistantEmployee], '', '') !== '0001') {
  throw new Error('董事长办公室打开聊天页时，未指定联系人应默认选中董事长助理会话');
}

if (!employeeChatSelectionNeedsSync('chat', assistantEmployee, false, '', '')) {
  throw new Error('聊天页自动选中董事长助理后，应通知外层切到该员工会话');
}

if (employeeChatSelectionNeedsSync('chat', assistantEmployee, false, assistantEmployee.conversationId, assistantEmployee.participantId)) {
  throw new Error('外层已经选中同一员工会话时，不应重复同步聊天目标');
}

if (employeeChatSelectionNeedsSync('basic', assistantEmployee, false, '', '')) {
  throw new Error('非聊天页自动选中员工时，不应切换外层聊天会话');
}

const customEmployeePhoto = employeeDirectoryAvatarSrc({
  id: '0008',
  sourceTemplateId: '001',
  participantId: 'agent-b',
  conversationId: 'conv-b',
  workspacePath: '',
  teamId: 'T0002',
  teamName: '开发团队',
  name: '叶鑫',
  title: '通用工程师',
  role: 'employee',
  status: 'active',
  gender: 'male',
  appearance: 'style-04',
  customAppearanceImage: 'data:image/png;base64,custom-avatar',
  createdAt: '',
  updatedAt: '',
}, 2);

if (customEmployeePhoto !== 'data:image/png;base64,custom-avatar') {
  throw new Error('员工上传自定义形象后，员工列表和工卡照片应优先使用自定义图片');
}

const ollamaVisionModel = employeeModelOptionValue({
  id: 'openbmb/minicpm-v4.6:latest',
  display_name: 'openbmb/minicpm-v4.6:latest',
  modelId: 'openbmb/minicpm-v4.6:latest',
  providerName: 'ollama',
});

if (ollamaVisionModel !== 'ollama/openbmb/minicpm-v4.6:latest') {
  throw new Error('员工单独配置 Ollama namespaced 模型时，应保留完整模型名并补上 provider 前缀');
}

const updatedAppearanceEmployee = employeeWithAppearance({
  id: '0007',
  sourceTemplateId: '001',
  participantId: 'agent-a',
  conversationId: 'conv-a',
  workspacePath: '',
  teamId: 'T0002',
  teamName: '开发团队',
  name: '傅舟',
  title: '通用工程师',
  role: 'employee',
  status: 'active',
  gender: 'female',
  appearance: 'style-02',
  customAppearanceImage: 'data:image/png;base64,old-custom',
  createdAt: '',
  updatedAt: '',
}, 'style-06');

if (updatedAppearanceEmployee.appearance !== 'style-06') {
  throw new Error('保存整容后应立即更新本地员工形象，不能等刷新页面');
}

if (updatedAppearanceEmployee.customAppearanceImage) {
  throw new Error('保存预设整容后应清空员工自定义形象，避免预设和自定义图片同时生效');
}

const updatedGenderEmployee = employeeWithGender(updatedAppearanceEmployee, 'male', 'style-01');

if (updatedGenderEmployee.gender !== 'male' || updatedGenderEmployee.appearance !== 'style-01') {
  throw new Error('保存变性后应立即更新本地员工性别和对应默认形象');
}

if (employeeAppearanceSuccessTitle() !== '整容成功啦！') {
  throw new Error('整容保存成功后应显示中文成功提示');
}

if (employeeAppearanceSuccessConfirmLabel() !== '知道了') {
  throw new Error('整容成功弹窗关闭按钮应显示为“知道了”');
}

const sameNameTeamInProjectA = {
  id: '0010',
  sourceTemplateId: '001',
  participantId: 'agent-a',
  conversationId: 'conv-project-a',
  workspacePath: '/Users/lucheng/Projects/alpha',
  teamId: 'T0001',
  teamName: '开发团队',
  name: '夏予',
  title: '负责人',
  role: 'team_leader',
  status: 'active',
  createdAt: '',
  updatedAt: '',
};

const sameNameTeamInProjectB = {
  ...sameNameTeamInProjectA,
  id: '0011',
  conversationId: 'conv-project-b',
  workspacePath: '/Users/lucheng/Projects/beta',
};

if (employeeDirectoryTeamKey(sameNameTeamInProjectA) === employeeDirectoryTeamKey(sameNameTeamInProjectB)) {
  throw new Error('公司通讯目录应先按项目路径分组，不同项目里的同名团队不能合并');
}

const sameProjectDifferentTeamId = {
  ...sameNameTeamInProjectA,
  id: '0012',
  conversationId: 'conv-project-a-2',
  teamId: 'T0002',
};

if (employeeDirectoryTeamKey(sameNameTeamInProjectA) === employeeDirectoryTeamKey(sameProjectDifferentTeamId)) {
  throw new Error('公司通讯目录应在项目内按团队名称和团队编号分组，不能只按团队名称合并');
}
