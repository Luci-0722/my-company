import { ChangeEvent, useEffect, useRef, useState } from 'react';
import { importPlugin, installOfficialPlugin, listEmployees, loadAgentSettings, loadPlugins, setPluginGrant, uninstallPlugin } from '../../api/client';
import type { AgentConfig, Employee, OfficialPlugin, PluginGrant, PluginInstallation, PluginSettings } from '../../types/events';

const EMPTY_SETTINGS: PluginSettings = { installations: [], grants: [] };

function userFacingPluginError(reason: unknown) {
  const message = reason instanceof Error ? reason.message.trim() : '';
  if (!message || !/[\u3400-\u9fff]/u.test(message) || /Error:|\/Users\/|\/tmp\/|fork\/exec|no such file|\\[A-Za-z0-9_.-]+\\/i.test(message)) {
    return '插件操作没有完成。请检查插件签名、系统版本和本机权限后重试。';
  }
  return message;
}

function explicitGrant(grants: PluginGrant[], pluginId: string, subjectType: PluginGrant['subjectType'], subjectId: string) {
  return grants.find((grant) => grant.pluginId === pluginId && grant.subjectType === subjectType && grant.subjectId === subjectId);
}

function employeePluginState(settings: PluginSettings, pluginId: string, employee: Employee) {
  const direct = explicitGrant(settings.grants, pluginId, 'employee', employee.id);
  const inherited = explicitGrant(settings.grants, pluginId, 'position', employee.sourceTemplateId || '');
  return { enabled: direct ? direct.enabled : Boolean(inherited?.enabled), direct, inherited: Boolean(inherited?.enabled) };
}

function permissionName(value: string) {
  if (value === 'screen-recording') return '读取屏幕画面';
  if (value === 'accessibility') return '控制鼠标与键盘';
  return value;
}

type PendingGrant = { subjectType: PluginGrant['subjectType']; subjectId: string };

export function PluginCenter() {
  const [settings, setSettings] = useState<PluginSettings>(EMPTY_SETTINGS);
  const [official, setOfficial] = useState<OfficialPlugin[]>([]);
  const [positions, setPositions] = useState<AgentConfig[]>([]);
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [busyKey, setBusyKey] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [removeTarget, setRemoveTarget] = useState<PluginInstallation | null>(null);
  const [pendingGrant, setPendingGrant] = useState<PendingGrant | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  async function refresh(preferredId = '') {
    const [plugins, agentSettings, employeeItems] = await Promise.all([loadPlugins(), loadAgentSettings(), listEmployees()]);
    setSettings(plugins.settings);
    setOfficial(plugins.official);
    setPositions(agentSettings.items.filter((item) => item.enabled && item.userVisible !== false));
    setEmployees(employeeItems.filter((item) => item.status === 'active'));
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
      setNotice(`${item.name} 已卸载，插件程序、数据和授权均已删除。`);
    });
  }

  function installOfficial(item: OfficialPlugin) {
    run(`install:${item.id}`, async () => {
      const installation = await installOfficialPlugin(item.id);
      await refresh(installation.id);
      setNotice(`${installation.name} 已作为官方插件安装，默认尚未授权。`);
    });
  }

  function updateGrant(subjectType: PluginGrant['subjectType'], subjectId: string, enabled: boolean | null) {
    if (!selectedId) return;
    run(`grant:${subjectType}:${subjectId}`, async () => {
      const next = await setPluginGrant(selectedId, subjectType, subjectId, enabled);
      setSettings(next);
      setPendingGrant(null);
    });
  }

  function requestGrant(subjectType: PluginGrant['subjectType'], subjectId: string, enabled: boolean) {
    if (enabled && selectedInstallation?.permissions.length) {
      setPendingGrant({ subjectType, subjectId });
      return;
    }
    updateGrant(subjectType, subjectId, enabled);
  }

  function importSelected(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    run('import', async () => {
      const installation = await importPlugin(file);
      await refresh(installation.id);
      setNotice(`${installation.name} 已通过签名验证并安装，默认尚未授权。`);
    });
  }

  return (
    <div className="plugin-center" onChange={(event) => event.stopPropagation()} onBlur={(event) => event.stopPropagation()} onClick={(event) => event.stopPropagation()}>
      <header className="plugin-center-header">
        <div>
          <h3 className="settings-section-title">插件中心</h3>
          <p className="settings-section-desc">插件通过独立 Skill 和 MCP 程序提供能力，不读取 NoCode 内部代码与业务存储。</p>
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

              <section className="plugin-grants-section">
                <div className="plugin-section-heading"><div><h5>MCP 工具</h5><p>以下工具由插件进程独立提供，只能通过插件授权启用。</p></div></div>
                <div className="plugin-grant-grid">
                  {selectedInstallation.mcpToolNames.map((toolName) => <div className="plugin-grant-row" key={toolName}><span><strong>{toolName}</strong></span></div>)}
                </div>
              </section>

              {selectedInstallation.permissions.length > 0 && (
                <section className="plugin-grants-section">
                  <div className="plugin-section-heading"><div><h5>系统权限</h5><p>启用员工授权后，插件可能请求以下 macOS 系统权限。</p></div></div>
                  <div className="plugin-grant-grid">
                    {selectedInstallation.permissions.map((permission) => <div className="plugin-grant-row" key={permission}><span><strong>{permissionName(permission)}</strong><em>{permission}</em></span></div>)}
                  </div>
                </section>
              )}

              <section className="plugin-grants-section">
                <div className="plugin-section-heading"><div><h5>岗位授权</h5><p>授权会动态应用到该岗位的所有员工。</p></div></div>
                <div className="plugin-grant-grid">
                  {positions.map((position) => {
                    const grant = explicitGrant(settings.grants, selectedId, 'position', position.id);
                    return <label key={position.id} className="plugin-grant-row"><span><strong>{position.name}</strong><em>{position.description || position.id}</em></span><input type="checkbox" checked={Boolean(grant?.enabled)} disabled={busyKey === `grant:position:${position.id}`} onChange={(event) => requestGrant('position', position.id, event.target.checked)} /></label>;
                  })}
                </div>
              </section>

              <section className="plugin-grants-section">
                <div className="plugin-section-heading"><div><h5>员工例外</h5><p>员工可覆盖岗位授权，也可以恢复为继承岗位。</p></div></div>
                <div className="plugin-grant-grid">
                  {employees.map((employee) => {
                    const state = employeePluginState(settings, selectedId, employee);
                    return (
                      <div key={employee.id} className="plugin-grant-row employee">
                        <span><strong>{employee.name}</strong><em>{employee.title} · {state.direct ? '员工自定义' : state.inherited ? '继承岗位' : '未启用'}</em></span>
                        {state.direct && <button type="button" disabled={busyKey === `grant:employee:${employee.id}`} onClick={() => updateGrant('employee', employee.id, null)}>恢复继承</button>}
                        <input type="checkbox" checked={state.enabled} disabled={busyKey === `grant:employee:${employee.id}`} onChange={(event) => requestGrant('employee', employee.id, event.target.checked)} />
                      </div>
                    );
                  })}
                </div>
              </section>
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

              <section className="plugin-grants-section">
                <div className="plugin-section-heading"><div><h5>系统权限</h5><p>安装后默认不授权，首次为岗位或员工启用时仍需确认。</p></div></div>
                <div className="plugin-grant-grid">
                  {selectedOfficial.permissions.map((permission) => <div className="plugin-grant-row" key={permission}><span><strong>{permissionName(permission)}</strong><em>{permission}</em></span></div>)}
                </div>
              </section>
            </>
          ) : <div className="plugin-empty">选择一个插件查看详情。</div>}
        </section>
      </div>

      {pendingGrant && selectedInstallation && (
        <div className="dialog-backdrop" role="presentation">
          <section className="dialog-card plugin-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="plugin-grant-title">
            <h3 id="plugin-grant-title">确认启用 {selectedInstallation.name}？</h3>
            <p>授权后，员工调用插件工具时将直接执行。该插件可能{selectedInstallation.permissions.map(permissionName).join('、')}，请只授权给可信岗位或员工。</p>
            <div className="settings-actions">
              <button className="secondary-button" type="button" onClick={() => setPendingGrant(null)}>取消</button>
              <button className="primary-button" type="button" onClick={() => updateGrant(pendingGrant.subjectType, pendingGrant.subjectId, true)}>确认授权</button>
            </div>
          </section>
        </div>
      )}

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
            <p>插件程序、独立数据目录以及岗位和员工授权都会删除，员工将立即失去相关能力。</p>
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
