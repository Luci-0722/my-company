import { canStartAutoStroll } from './officeMotionPolicy';

if (!canStartAutoStroll()) {
  throw new Error('前端不应限制同一时间只有一个员工可以移动');
}
