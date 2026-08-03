import { normalizeSocialGroup } from './socialClient';

const group = normalizeSocialGroup({
  id: 'group-1',
  name: '测试群聊',
  owner_user_id: 'owner-1',
  members: null,
  secretaries: null,
  created_at: '2026-08-03T00:00:00Z',
  updated_at: '2026-08-03T00:00:00Z',
});

if (!Array.isArray(group.members) || !Array.isArray(group.secretaries)) {
  throw new Error('群成员和秘书为空时必须规范为空数组，不能让群聊页面渲染失败');
}
