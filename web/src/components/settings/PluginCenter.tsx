import { ChangeEvent, useEffect, useRef, useState } from 'react';
import { importPlugin, installOfficialPlugin, loadPlugins, uninstallPlugin } from '../../api/client';
import type { OfficialPlugin, PluginInstallation, PluginSettings } from '../../types/events';

const EMPTY_SETTINGS: PluginSettings = { installations: [] };

function userFacingPluginError(reason: unknown) {
  const message = reason instanceof Error ? reason.message.trim() : '';
  if (!message || !/[\u3400-\u9fff]/u.test(message) || /Error:|\/Users\/|\/tmp\/|fork\/exec|no such file|\\[A-Za-z0-9_.-]+\\/i.test(message)) {
    return '插件操作没有完成。请检查插件签名、系统版本和本机权限后重试。';
  }
  return message;
}

function permissionName(value: string) {
  if (value === 'screen-recording') return '读取屏幕画面';
  if (value === 'accessibility') return '控制鼠标与键盘';
  return value;
}

export function PluginCenter() {
  const [settings, setSettings] = useState<PluginSettings>(EMPTY_SETTINGS);
  const [official, setOfficial] = useState<OfficialPlugin[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [busyKey, setBusyKey] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [removeTarget, setRemoveTarget] = useState<PluginInstallation | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  async function refresh(preferredId = '') {
    const plugins = await loadPlugins();
    setSettings(plugins.settings);
    setOfficial(plugins.official);
    const nextId = preferredId || selectedId || plugins.official[0]?.id || plugins.settings.installations[0]?.id || '';
    setSelectedId(nextId);
  }

  useEffect(() => {
    refresh().catch((reason) => setError(userFacingPluginError(reason)));
  }, []);

  const selectedInstallation = settings.installations.find((item) => item.id === selectedId);
  const selectedOfficial = official.find((item) => item.id === selectedId);
  const localOnlyInstallations = settings.installations.filter((item) => !official.some((catalogItem) => catalogItem.id === item.id));

  async function run(key: string, action: () => Promise<void>) {
    setBusyKey(key);
    setNotice('');
    try {
      await action();
    } catch (reason) {
      setError(userFacingPluginError(reason));
    } finally {
      setBusyKey('');
    }
  }

  function remove(item: PluginInstallation) {
    run(`remove:${item.id}`, async () => {
      await uninstallPlugin(item.id);
      setRemoveTarget(null);
      await refresh();
      setNotice(`${item.name} 已卸载，插件程序和独立数据均已删除。`);
    });
  }

  function installOfficial(item: OfficialPlugin) {
    run(`install:${item.id}`, async () => {
      const installation = await installOfficialPlugin(item.id);
      await refresh(installation.id);
      setNotice(`${installation.name} 已安装，并应用到全公司员工。`);
    });
  }

  function importSelected(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    run('import', async () => {
      const installation = await importPlugin(file);
      await refresh(installation.id);
      setNotice(`${installation.name} 已通过签名验证，并应用到全公司员工。`);
    });
  }

  return (
    <div className="plugin-center" onChange={(event) => event.stopPropagation()} onBlur={(event) => event.stopPropagation()} onClick={(event) => event.stopPropagation()}>
      <header className="plugin-center-header">
        <div>
          <h3 className="settings-section-title">插件中心</h3>
          <p className="settings-section-desc">安装后的 Skill 和 MCP 工具自动应用到全公司员工，新任务无需逐一配置。</p>
        </div>
        <button className="secondary-button" type="button" onClick={() => fileRef.current?.click()} disabled={busyKey === 'import'}>{busyKey === 'import' ? '验证并安装中…' : '导入签名 ZIP'}</button>
        <input ref={fileRef} type="file" accept=".zip,application/zip" hidden onChange={importSelected} />
      </header>

      {notice && <div className="plugin-notice" role="status">{notice}</div>}

      <div className="plugin-layout">
        <section className="plugin-catalog" aria-label="插件目录">
          <div className="plugin-list-heading"><strong>官方插件</strong><span>{official.length} 个</span></div>
          {official.map((item) => {
            const installed = settings.installations.some((installation) => installation.id === item.id);
            return (
              <button key={item.id} className={`plugin-list-item${selectedId === item.id ? ' active' : ''}`} type="button" onClick={() => setSelectedId(item.id)}>
                <span className="plugin-monogram">{item.name.slice(0, 1)}</span>
                <span className="plugin-list-copy"><strong>{item.name}</strong><em>官方插件 · v{item.version}</em></span>
                <b className={installed ? 'installed' : 'official'}>{installed ? '已安装' : '官方'}</b>
              </button>
            );
          })}
          {localOnlyInstallations.length > 0 && <div className="plugin-list-heading secondary"><strong>本地安装</strong><span>{localOnlyInstallations.length} 个</span></div>}
          {localOnlyInstallations.map((item) => (
            <button key={item.id} className={`plugin-list-item${selectedId === item.id ? ' active' : ''}`} type="button" onClick={() => setSelectedId(item.id)}>
              <span className="plugin-monogram">{item.name.slice(0, 1)}</span>
              <span className="plugin-list-copy"><strong>{item.name}</strong><em>本地签名包 · v{item.version}</em></span>
              <b className="installed">已安装</b>
            </button>
          ))}
          {!official.length && !localOnlyInstallations.length && <div className="plugin-empty">暂无可用插件，也可以导入经过签名的 ZIP 插件包。</div>}
        </section>

        <section className="plugin-detail" aria-live="polite">
          {selectedInstallation ? (
            <>
              <div className="plugin-detail-hero">
                <div className="plugin-detail-title">
                  <span className="plugin-monogram large">{selectedInstallation.name.slice(0, 1)}</span>
                  <div><h4>{selectedInstallation.name}</h4><p>{selectedInstallation.description}</p></div>
                </div>
                <button className="secondary-button danger" type="button" disabled={busyKey === `remove:${selectedId}`} onClick={() => setRemoveTarget(selectedInstallation)}>{busyKey === `remove:${selectedId}` ? '卸载中…' : '卸载'}</button>
              </div>

              <div className="plugin-facts">
                <span><b>{selectedInstallation.mcpToolNames.length}</b> MCP Tools</span>
                <span><b>{selectedInstallation.skills.length}</b> Skills</span>
                <span><b>{selectedInstallation.signatureVerified ? '已验证' : '未验证'}</b> 签名</span>
                <span><b>{selectedInstallation.publisherKeyId}</b> 发布者</span>
                <span><b>{selectedInstallation.platforms.join('、')}</b> 平台</span>
              </div>

              <section className="plugin-capability-section">
                <div className="plugin-section-heading"><div><h5>适用范围</h5><p>公司安装的插件会自动进入所有员工的新任务运行时。</p></div></div>
                <div className="plugin-scope-row">
                  <span><strong>全公司员工</strong><em>安装即生效，无需按岗位或员工重复分配</em></span>
                  <b>已启用</b>
                </div>
              </section>

              <section className="plugin-capability-section">
                <div className="plugin-section-heading"><div><h5>MCP 工具</h5><p>以下工具由插件进程独立提供，员工可在相关任务中调用。</p></div></div>
                <div className="plugin-capability-grid">
                  {selectedInstallation.mcpToolNames.map((toolName) => <div className="plugin-capability-row" key={toolName}><span><strong>{toolName}</strong></span></div>)}
                </div>
              </section>

              {selectedInstallation.permissions.length > 0 && (
                <section className="plugin-capability-section">
                  <div className="plugin-section-heading"><div><h5>系统权限</h5><p>插件首次实际调用相关能力时，由 macOS 请求确认。</p></div></div>
                  <div className="plugin-capability-grid">
                    {selectedInstallation.permissions.map((permission) => <div className="plugin-capability-row" key={permission}><span><strong>{permissionName(permission)}</strong><em>{permission}</em></span></div>)}
                  </div>
                </section>
              )}
            </>
          ) : selectedOfficial ? (
            <>
              <div className="plugin-detail-hero">
                <div className="plugin-detail-title">
                  <span className="plugin-monogram large">{selectedOfficial.name.slice(0, 1)}</span>
                  <div><h4>{selectedOfficial.name}</h4><p>{selectedOfficial.description}</p></div>
                </div>
                <button className="primary-button" type="button" disabled={!selectedOfficial.supported || busyKey === `install:${selectedOfficial.id}`} onClick={() => installOfficial(selectedOfficial)}>
                  {!selectedOfficial.supported ? '当前平台不可安装' : busyKey === `install:${selectedOfficial.id}` ? '验证并安装中…' : '安装官方插件'}
                </button>
              </div>

              <div className="plugin-facts">
                <span><b>v{selectedOfficial.version}</b> 版本</span>
                <span><b>{selectedOfficial.signatureVerified ? '已验证' : '未验证'}</b> 签名</span>
                <span><b>{selectedOfficial.publisherKeyId}</b> 发布者</span>
                <span><b>{selectedOfficial.platforms.join('、')}</b> 平台</span>
              </div>

              <section className="plugin-capability-section">
                <div className="plugin-section-heading"><div><h5>安装范围与系统权限</h5><p>安装后自动应用到全公司员工；系统权限在首次实际调用时由 macOS 确认。</p></div></div>
                <div className="plugin-capability-grid">
                  {selectedOfficial.permissions.map((permission) => <div className="plugin-capability-row" key={permission}><span><strong>{permissionName(permission)}</strong><em>{permission}</em></span></div>)}
                </div>
              </section>
            </>
          ) : <div className="plugin-empty">选择一个插件查看详情。</div>}
        </section>
      </div>

      {error && (
        <div className="dialog-backdrop" role="presentation">
          <section className="dialog-card plugin-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="plugin-error-title">
            <h3 id="plugin-error-title">插件操作没有完成</h3>
            <p>{error}</p>
            <div className="settings-actions"><button className="primary-button" type="button" onClick={() => setError('')}>知道了</button></div>
          </section>
        </div>
      )}

      {removeTarget && (
        <div className="dialog-backdrop" role="presentation">
          <section className="dialog-card plugin-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="plugin-remove-title">
            <h3 id="plugin-remove-title">卸载 {removeTarget.name}？</h3>
            <p>插件程序和独立数据目录都会删除，全公司员工将立即失去相关能力。</p>
            <div className="settings-actions">
              <button className="secondary-button" type="button" onClick={() => setRemoveTarget(null)}>取消</button>
              <button className="primary-button danger" type="button" disabled={busyKey === `remove:${removeTarget.id}`} onClick={() => remove(removeTarget)}>{busyKey === `remove:${removeTarget.id}` ? '卸载中…' : '确认卸载'}</button>
            </div>
          </section>
        </div>
      )}
    </div>
  );
}
