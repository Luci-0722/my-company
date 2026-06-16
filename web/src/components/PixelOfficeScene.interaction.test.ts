import { pixelOfficeDetailActionLabels } from './PixelOfficeScene';

const normalActions = pixelOfficeDetailActionLabels({
  isUser: false,
  usesSeatedWorkstation: false,
});
const normalActionText: readonly string[] = normalActions;

if (normalActionText.includes('查看状态')) {
  throw new Error('员工详情菜单不应展示无效果的“查看状态”按钮');
}

if (normalActions.join(',') !== '休息一下,发送消息') {
  throw new Error('普通员工详情菜单应只保留可执行动作');
}

const seatedActions = pixelOfficeDetailActionLabels({
  isUser: false,
  usesSeatedWorkstation: true,
});

if (seatedActions.join(',') !== '回到座位,休息一下,发送消息') {
  throw new Error('坐席员工详情菜单应保留回到座位、休息和发送消息动作');
}

if (pixelOfficeDetailActionLabels({ isUser: true, usesSeatedWorkstation: true }).length !== 0) {
  throw new Error('用户自己的详情菜单不应展示员工操作按钮');
}
