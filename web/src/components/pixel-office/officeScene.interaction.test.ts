import { describeDialogueTarget, isDialogueActorLocked } from './officeScene';

const user = { id: 'user', x: 100, y: 100, isUser: true };
const nearbyEmployee = { id: 'agent-a', x: 150, y: 100, isUser: false };
const fartherEmployee = { id: 'agent-b', x: 210, y: 100, isUser: false };

const target = describeDialogueTarget(user, [nearbyEmployee, fartherEmployee], 118);

if (target?.id !== nearbyEmployee.id) {
  throw new Error('靠近员工时应选中最近的可对话对象');
}

if (!isDialogueActorLocked(nearbyEmployee.id, nearbyEmployee.id)) {
  throw new Error('准备对话的员工应被锁定，不能继续移动');
}

if (describeDialogueTarget(user, [fartherEmployee], 80) !== null) {
  throw new Error('距离过远时不应保留对话对象');
}
