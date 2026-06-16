export type OfficeBackgroundStyle = 'style-01' | 'style-02' | 'style-03';

export const OFFICE_BACKGROUND_STYLES: OfficeBackgroundStyle[] = ['style-01', 'style-02', 'style-03'];

export const OFFICE_BACKGROUND_STYLE_OPTIONS = [
  {
    id: 'style-01',
    name: '经典胡桃木',
    detail: '深木墙面、城市窗景和高管办公室质感。',
    previews: {
      chairman: '/assets/office-backgrounds/time-themes/chairman-style-01-noon.png',
      project: '/assets/office-backgrounds/time-themes/project-style-01-noon.png',
    },
  },
  {
    id: 'style-02',
    name: '森林浅绿',
    detail: '浅色木作、绿植和清爽自然的办公氛围。',
    previews: {
      chairman: '/assets/office-backgrounds/time-themes/chairman-style-02-noon.png',
      project: '/assets/office-backgrounds/time-themes/project-style-02-noon.png',
    },
  },
  {
    id: 'style-03',
    name: '夜色紫灰',
    detail: '深木、紫灰墙面和更沉稳的策略感。',
    previews: {
      chairman: '/assets/office-backgrounds/time-themes/chairman-style-03-noon.png',
      project: '/assets/office-backgrounds/time-themes/project-style-03-noon.png',
    },
  },
] as const satisfies {
  id: OfficeBackgroundStyle;
  name: string;
  detail: string;
  previews: {
    chairman: string;
    project: string;
  };
}[];

export function normalizeOfficeBackgroundStyle(value: string | null | undefined): OfficeBackgroundStyle {
  return OFFICE_BACKGROUND_STYLES.includes(value as OfficeBackgroundStyle) ? value as OfficeBackgroundStyle : 'style-01';
}
