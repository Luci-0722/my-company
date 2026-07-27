export const EMPLOYEE_PERSONALITY_MAX_LENGTH = 500;

export function employeePersonalitySummary(value: string | undefined) {
  const compact = (value || '').replace(/\s+/g, ' ').trim();
  if (!compact) return '未设置';
  return compact.length > 26 ? `${compact.slice(0, 26)}…` : compact;
}
