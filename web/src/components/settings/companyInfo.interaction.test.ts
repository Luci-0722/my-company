import { chairmanAppearanceLabel, chairmanAppearanceSrc, companyEmployeeCountText, companyInfoView, companyNameCanSave, normalizeCompanyName } from './companyInfo';
import type { CompanySettings } from '../../types/events';

const settings: CompanySettings = {
  name: '星河软件',
  decorationTheme: 'seaside',
  desktopPetAutoStart: false,
  longMemory: { enabled: false, extractModelName: '', consolidationModelName: '' },
  owner: {
    name: '陆成',
    title: '董事长',
    description: '最终决策者',
    appearance: 'chairman-03',
    locked: true,
  },
  assistant: {
    agentId: 'assistant',
    name: '苏晚',
    title: '董事长助理',
    age: 24,
    appearance: 'assistant-01',
    personality: {
      summary: '',
      traits: [],
      speakingStyle: '',
      workStyle: '',
      quirks: [],
      boundaries: [],
    },
    modelName: '',
    reasoningEffort: '',
    enabled: true,
    generated: true,
  },
};

const view = companyInfoView(settings, 7);

if (view.companyName !== '星河软件') {
  throw new Error('公司信息栏应显示公司名');
}

if (view.employeeCountText !== '7 人') {
  throw new Error('公司信息栏应显示公司人数');
}

if (view.ownerName !== '陆成' || view.ownerTitle !== '董事长') {
  throw new Error('公司信息栏应显示董事长名和董事长称呼');
}

if (view.ownerAppearance !== 'chairman-03') {
  throw new Error('公司信息栏应显示董事长形象编号');
}

if (view.ownerAppearanceSrc !== '/assets/office-sprites/character-bases/chairman-03.png') {
  throw new Error('公司信息栏应使用董事长形象对应的精致形象图');
}

if (companyInfoView(settings, 7, '/Users/lucheng/Projects/company-office').officeWorkspacePath !== '/Users/lucheng/Projects/company-office') {
  throw new Error('公司信息栏应显示当前秘书的办公室路径');
}

if (companyInfoView(null, null).companyName !== '未填写') {
  throw new Error('公司信息未加载时应使用中文占位文案');
}

if (companyInfoView(settings, 7, '').officeWorkspacePath !== '未设置') {
  throw new Error('办公室路径为空时应使用中文占位文案');
}

if (companyEmployeeCountText(null) !== '统计中') {
  throw new Error('公司人数加载前应显示统计中');
}

if (chairmanAppearanceSrc('') !== '/assets/office-sprites/character-bases/chairman-01.png') {
  throw new Error('董事长形象为空时应回落到默认董事长形象');
}

if (chairmanAppearanceLabel('chairman-02') !== '形象2') {
  throw new Error('董事长形象选项应使用面向用户的中文编号，不应直接显示 chairman-02');
}

if (normalizeCompanyName('  新公司名称  ') !== '新公司名称') {
  throw new Error('保存公司名称前应去除首尾空格');
}

if (companyNameCanSave('星河软件', '   ') || companyNameCanSave('星河软件', '  星河软件  ')) {
  throw new Error('空公司名或未变化的公司名不应允许保存');
}

if (!companyNameCanSave('星河软件', '新公司名称')) {
  throw new Error('修改后的有效公司名应允许保存');
}
