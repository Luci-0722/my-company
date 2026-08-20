import type { Conversation } from '../types/events';
import { employeeCreationFailureMessage, isEmptyTeamConversation, teamAgentTemplateVisible, teamComposerSuggestions } from './teamEmployeeUx';

const emptyTeam = {
  id: 'conv-empty',
  kind: 'team',
  participants: [],
} as unknown as Conversation;

if (!isEmptyTeamConversation(emptyTeam)) {
  throw new Error('空团队应该显示创建第一名员工入口');
}

if (teamAgentTemplateVisible({ id: '005', builtInKey: '005', enabled: true })) {
  throw new Error('历史配置缺少 userVisible 时，普通团队也不应展示董事长助理岗位');
}

if (teamAgentTemplateVisible({ id: '001', builtInKey: '001', enabled: true })) {
  throw new Error('内置负责人岗位由系统自动创建，不应出现在自由招聘岗位中');
}

if (!teamAgentTemplateVisible({ id: '004', builtInKey: '004', enabled: true })) {
  throw new Error('普通可用岗位应该显示在团队员工创建入口');
}

const suggestions = teamComposerSuggestions([
  { id: 'leader', name: '林舟', role: 'team_leader', isLeader: true },
  { id: 'worker', name: '沈禾', role: 'employee' },
] as Conversation['participants'], 'leader');

if (suggestions.join('|') !== '帮我招聘一个新员工|给沈禾发个消息，问候一下|让大家在群聊里同步一下当前进度') {
  throw new Error(`团队提示文本不正确: ${suggestions.join('|')}`);
}

if (employeeCreationFailureMessage(new Error('Error: 团队中已存在员工：沈禾')) !== '团队中已存在员工：沈禾') {
  throw new Error('员工创建失败弹窗应保留面向用户的中文错误，并去掉 Error 前缀');
}

if (employeeCreationFailureMessage(new Error('读取 /Users/demo/private.json 失败')) !== '暂时无法添加员工，请稍后再试。') {
  throw new Error('员工创建失败弹窗不应暴露绝对路径');
}

if (employeeCreationFailureMessage(new Error('404 page not found')) !== '暂时无法添加员工，请稍后再试。') {
  throw new Error('员工创建失败弹窗不应暴露后端路由错误');
}
