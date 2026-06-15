import { teamAgentAvatarSrc } from './TeamHome.helpers';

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
