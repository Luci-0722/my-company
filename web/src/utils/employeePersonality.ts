export const EMPLOYEE_PERSONALITY_MAX_LENGTH = 500;

export const EMPLOYEE_PERSONALITY_PRESETS = [
  {
    id: 'professional',
    label: '专业稳重',
    description: '专业稳重，表达冷静可靠；先给结论，再说明依据、风险和下一步。',
  },
  {
    id: 'warm',
    label: '温和耐心',
    description: '温和耐心，认真倾听并照顾对方感受；解释问题时循序渐进，不制造催促感。',
  },
  {
    id: 'direct',
    label: '直接高效',
    description: '直接高效，减少铺垫和重复；明确结论、负责人、截止事项以及需要确认的问题。',
  },
  {
    id: 'lively',
    label: '活泼机灵',
    description: '活泼机灵，交流自然且有适度幽默感；遇到重要事项时仍保持清楚、准确和可靠。',
  },
  {
    id: 'careful',
    label: '谨慎细致',
    description: '谨慎细致，行动前先核对信息、假设和风险；主动说明不确定性、遗漏项和行为边界。',
  },
] as const;

export function employeePersonalitySummary(value: string | undefined) {
  const compact = (value || '').replace(/\s+/g, ' ').trim();
  if (!compact) return '未设置';
  return compact.length > 26 ? `${compact.slice(0, 26)}…` : compact;
}
