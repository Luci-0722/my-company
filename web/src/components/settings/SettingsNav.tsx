import type { SettingsTab } from './types';

type Props = {
  tab: SettingsTab;
  onTabChange: (tab: SettingsTab) => void;
  onOpenChannels: () => void;
  onOpenSkillMarket: () => void;
};

export function SettingsNav({ tab, onTabChange, onOpenChannels, onOpenSkillMarket }: Props) {
  return (
    <nav className="settings-nav">
      <button
        className={`settings-nav-item${tab === 'appearance' ? ' active' : ''}`}
        type="button"
        onClick={() => onTabChange('appearance')}
      >
        <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><circle cx="12" cy="12" r="5" strokeLinecap="round" strokeLinejoin="round" strokeWidth="1.8" fill="none" stroke="currentColor"/><path d="M12 1v2M12 21v2M4.22 4.22l1.42 1.42M18.36 18.36l1.42 1.42M1 12h2M21 12h2M4.22 19.78l1.42-1.42M18.36 5.64l1.42-1.42" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round"/></svg>
        <span>公司形象</span>
      </button>
      <button
        className={`settings-nav-item${tab === 'model' ? ' active' : ''}`}
        type="button"
        onClick={() => onTabChange('model')}
      >
        <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M12 2L2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
        <span>模型配置</span>
      </button>
      <button
        className={`settings-nav-item${tab === 'agents' ? ' active' : ''}`}
        type="button"
        onClick={() => onTabChange('agents')}
      >
        <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M8 7a4 4 0 1 0 8 0 4 4 0 0 0-8 0ZM4 21a8 8 0 0 1 16 0" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round"/></svg>
        <span>岗位配置</span>
      </button>
      <button
        className={`settings-nav-item${tab === 'teams' ? ' active' : ''}`}
        type="button"
        onClick={() => onTabChange('teams')}
      >
        <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M8 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM16 13a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7ZM3 21a5 5 0 0 1 10 0M13 21a4 4 0 0 1 8 0" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
        <span>团队模版</span>
      </button>
      <button
        className={`settings-nav-item${tab === 'skillMarket' ? ' active' : ''}`}
        type="button"
        onClick={onOpenSkillMarket}
      >
        <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M4 8.5 12 4l8 4.5-8 4.5-8-4.5Z" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round"/><path d="M4 13.5 12 18l8-4.5M4 18.5 12 23l8-4.5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
        <span>技能市场</span>
      </button>
      <button
        className={`settings-nav-item${tab === 'proxy' ? ' active' : ''}`}
        type="button"
        onClick={() => onTabChange('proxy')}
      >
        <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 17.93c-3.95-.49-7-3.85-7-7.93 0-.62.08-1.21.21-1.79L9 15v1c0 1.1.9 2 2 2v1.93zm6.9-2.54c-.26-.81-1-1.39-1.9-1.39h-1v-3c0-.55-.45-1-1-1H8v-2h2c.55 0 1-.45 1-1V7h2c1.1 0 2-.9 2-2v-.41c2.93 1.19 5 4.06 5 7.41 0 2.08-.8 3.97-2.1 5.39z" fill="currentColor"/></svg>
        <span>公司网络</span>
      </button>
      <button
        className={`settings-nav-item${tab === 'channels' ? ' active' : ''}`}
        type="button"
        onClick={onOpenChannels}
      >
        <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M4 10.2c0-3 2.9-5.4 6.5-5.4s6.5 2.4 6.5 5.4-2.9 5.4-6.5 5.4c-.6 0-1.2-.1-1.8-.2L5.6 17l.8-2.8A5 5 0 0 1 4 10.2Z" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/><path d="M15.4 13.2c2.1.3 3.6 1.8 3.6 3.5 0 1-.5 1.9-1.2 2.5l.5 1.8-2-1.1c-.5.1-1 .2-1.5.2-2.1 0-3.9-1.1-4.3-2.7" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
        <span>远程办公</span>
      </button>
      <button
        className={`settings-nav-item${tab === 'mcp' ? ' active' : ''}`}
        type="button"
        onClick={() => onTabChange('mcp')}
      >
        <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M10 13a5 5 0 0 0 7.07 0l2.12-2.12a5 5 0 0 0-7.07-7.07L11 4.93" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/><path d="M14 11a5 5 0 0 0-7.07 0L4.81 13.12a5 5 0 0 0 7.07 7.07L13 19.07" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
        <span>MCP</span>
      </button>
    </nav>
  );
}
