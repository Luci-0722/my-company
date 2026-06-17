import { teamAgentAvatarSrc, teamHomeVisibleTabs, teamReviewFileItems } from './TeamHome.helpers';
import type { TimelineItem } from '../types/events';

const visibleTeamHomeTabIds: string[] = teamHomeVisibleTabs().map((tab) => tab.id);

if (visibleTeamHomeTabIds.includes('chat')) {
  throw new Error('团队工作台不应再展示独立聊天页签，聊天统一进入公司级聊天软件');
}

const normalAvatar = teamAgentAvatarSrc({
  id: 'agent-a',
  type: '001',
  name: '夏予',
  joinedAt: '',
  appearance: 'style-01',
}, 1);

if (normalAvatar !== '/assets/office-sprites/characters/style-01/idle/character-style-01-idle-01.png') {
  throw new Error('聊天任务成员头像应使用已入库的 Q 版 idle 帧，不能引用不存在的旧 walking 单图');
}

const assistantAvatar = teamAgentAvatarSrc({
  id: 'assistant-a',
  type: 'executive_assistant',
  role: 'executive_assistant',
  name: '苏晚',
  joinedAt: '',
  appearance: 'assistant-03',
}, 1);

if (assistantAvatar !== '/assets/office-sprites/characters/assistant-03/idle/character-assistant-03-idle-01.png') {
  throw new Error('聊天任务里的董事长助理头像应使用助理自己的 Q 版 idle 帧');
}

const customAvatar = teamAgentAvatarSrc({
  id: 'agent-custom',
  type: '001',
  name: '叶鑫',
  joinedAt: '',
  appearance: 'style-04',
  customAppearanceImage: 'data:image/png;base64,custom-team-avatar',
}, 1);

if (customAvatar !== 'data:image/png;base64,custom-team-avatar') {
  throw new Error('聊天任务成员上传自定义形象后，头像应优先使用自定义图片');
}

const reviewEvents: TimelineItem[] = [
  {
    id: 'first-office-scene',
    kind: 'file',
    path: '/Users/lucheng/Projects/nocode_go/web/src/components/pixel-office/officeScene.ts',
    summary: '第一次修改场景文件',
    changeType: 'modify',
    diff: 'diff --git a/officeScene.ts b/officeScene.ts\n-old\n+new',
    agentId: 'agent-a',
  },
  {
    id: 'filesystem-compat',
    kind: 'file',
    path: '/Users/lucheng/Projects/nocode_go/internal/tools/filesystem_compat.go',
    summary: '修改文件工具',
    changeType: 'modify',
    diff: 'diff --git a/filesystem_compat.go b/filesystem_compat.go\n-before\n+after',
    agentId: 'agent-b',
  },
  {
    id: 'latest-office-scene',
    kind: 'file',
    path: '/Users/lucheng/Projects/nocode_go/web/src/components/pixel-office/officeScene.ts',
    summary: '第二次修改场景文件',
    changeType: 'modify',
    diff: 'diff --git a/officeScene.ts b/officeScene.ts\n-before\n+after',
    agentId: 'agent-c',
  },
];

const reviewFiles = teamReviewFileItems(reviewEvents);

if (reviewFiles.length !== 2) {
  throw new Error(`审查页应按文件路径去重展示被修改文件，实际数量 ${reviewFiles.length}`);
}

if (reviewFiles[0]?.path !== '/Users/lucheng/Projects/nocode_go/web/src/components/pixel-office/officeScene.ts') {
  throw new Error('审查页应按最新修改时间优先展示文件');
}

if (reviewFiles[0]?.summary !== '第二次修改场景文件' || !reviewFiles[0]?.diff?.includes('+after')) {
  throw new Error('审查页同一路径应保留最新一次修改摘要和 diff 对比');
}
