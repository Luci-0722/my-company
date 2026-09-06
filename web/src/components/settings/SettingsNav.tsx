import type { SettingsTab } from './types';

type SettingsNavItem = {
  tab: SettingsTab;
  label: string;
  description: string;
  artworkSrc: string;
};

export const SETTINGS_NAV_ITEMS: SettingsNavItem[] = [
  { tab: 'companyInfo', label: '公司信息', description: '名称、人数和办公室路径', artworkSrc: '/assets/settings-nav/company-info.png' },
  { tab: 'longMemory', label: '长期记忆', description: '查看全公司的知识与偏好', artworkSrc: '/assets/settings-nav/long-memory.png' },
  { tab: 'appearance', label: '公司形象', description: '装修、字体和桌宠', artworkSrc: '/assets/settings-nav/appearance.png' },
  { tab: 'model', label: '模型配置', description: '对话模型、密钥和推理', artworkSrc: '/assets/settings-nav/model.png' },
  { tab: 'speech', label: '语音设置', description: '转写、播报和播放方式', artworkSrc: '/assets/settings-nav/speech.png' },
  { tab: 'agents', label: '岗位配置', description: '岗位职责和工具箱', artworkSrc: '/assets/settings-nav/agents.png' },
  { tab: 'teams', label: '团队模版', description: '项目团队默认编制', artworkSrc: '/assets/settings-nav/teams.png' },
  { tab: 'plugins', label: '插件中心', description: '安装全公司能力包', artworkSrc: '/assets/settings-nav/plugins.png' },
  { tab: 'skillMarket', label: '技能市场', description: '采购和管理技能', artworkSrc: '/assets/settings-nav/skill-market.png' },
  { tab: 'proxy', label: '公司网络', description: '代理和联网出口', artworkSrc: '/assets/settings-nav/proxy.png' },
  { tab: 'channels', label: '远程办公', description: '微信等外部通道', artworkSrc: '/assets/settings-nav/channels.png' },
  { tab: 'mcp', label: 'MCP', description: '连接外部工具服务', artworkSrc: '/assets/settings-nav/mcp.png' },
  { tab: 'observability', label: '运行诊断', description: '执行链路、用量和性能', artworkSrc: '/assets/settings-nav/observability.png' },
];

type Props = {
  tab: SettingsTab;
  onTabChange: (tab: SettingsTab) => void;
  onOpenChannels: () => void;
  onOpenSkillMarket: () => void;
};

export function SettingsNav({ tab, onTabChange, onOpenChannels, onOpenSkillMarket }: Props) {
  function handleClick(item: SettingsNavItem) {
    if (item.tab === 'channels') {
      onOpenChannels();
      return;
    }
    if (item.tab === 'skillMarket') {
      onOpenSkillMarket();
      return;
    }
    onTabChange(item.tab);
  }

  return (
    <nav className="settings-nav">
      {SETTINGS_NAV_ITEMS.map((item) => (
        <button
          key={item.tab}
          className={`settings-nav-item${tab === item.tab ? ' active' : ''}`}
          type="button"
          onClick={() => handleClick(item)}
        >
          <img className="settings-nav-artwork" src={item.artworkSrc} alt="" aria-hidden="true" />
          <span className="settings-nav-copy">
            <strong>{item.label}</strong>
            <em>{item.description}</em>
          </span>
        </button>
      ))}
    </nav>
  );
}
