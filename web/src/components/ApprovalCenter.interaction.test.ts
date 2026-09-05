// @ts-nocheck
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('./ApprovalCenter.tsx', import.meta.url), 'utf8');
const styles = readFileSync(new URL('../styles/approval-center.css', import.meta.url), 'utf8');

for (const text of ['审批中心', '待审批', '已处理', '仅本次允许', '当前 Run 允许', '拒绝', '查看工具参数', '申请说明', '申请权限']) {
  if (!source.includes(text)) {
    throw new Error(`审批中心缺少关键交互：${text}`);
  }
}

if (!source.includes('record.context.agentName') || !source.includes('record.context.teamName') || !source.includes('record.request.toolCall.arguments') || !source.includes('record.request.resources')) {
  throw new Error('审批卡片应展示员工、团队、资源范围和结构化工具参数');
}

if (!styles.includes('.approval-center-backdrop') || !styles.includes('.approval-center-tabs') || !styles.includes('.approval-record')) {
  throw new Error('审批中心缺少面板、分类和记录卡片样式');
}
