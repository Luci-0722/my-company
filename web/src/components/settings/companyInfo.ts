import type { CompanySettings } from '../../types/events';
import { officeCharacterPortraitPath } from '../../utils/officeSpritePaths';

export type CompanyInfoView = {
  companyName: string;
  employeeCountText: string;
  officeWorkspacePath: string;
  ownerName: string;
  ownerTitle: string;
  ownerAppearance: string;
  ownerAppearanceSrc: string;
};

export function chairmanAppearanceSrc(appearance: string | undefined) {
  const normalized = appearance?.trim() || 'chairman-01';
  return officeCharacterPortraitPath(normalized);
}

export function chairmanAppearanceLabel(appearance: string | undefined) {
  const match = appearance?.trim().match(/-(\d+)$/);
  const index = match ? Number.parseInt(match[1], 10) : 1;
  return `形象${index}`;
}

export function companyEmployeeCountText(count: number | null) {
  return count === null ? '统计中' : `${count} 人`;
}

export function normalizeCompanyName(value: string | undefined) {
  return value?.trim() || '';
}

export function companyNameCanSave(currentName: string | undefined, draftName: string) {
  const current = normalizeCompanyName(currentName);
  const draft = normalizeCompanyName(draftName);
  return draft !== '' && draft !== current;
}

export function companyInfoView(settings: CompanySettings | null, employeeCount: number | null, officeWorkspacePath = ''): CompanyInfoView {
  const owner = settings?.owner;
  const ownerAppearance = owner?.appearance?.trim() || 'chairman-01';
  return {
    companyName: settings?.name?.trim() || '未填写',
    employeeCountText: companyEmployeeCountText(employeeCount),
    officeWorkspacePath: officeWorkspacePath.trim() || '未设置',
    ownerName: owner?.name?.trim() || '未填写',
    ownerTitle: owner?.title?.trim() || '董事长',
    ownerAppearance,
    ownerAppearanceSrc: chairmanAppearanceSrc(ownerAppearance),
  };
}
