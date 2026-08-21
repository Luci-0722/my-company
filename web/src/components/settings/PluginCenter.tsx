import { ChangeEvent, useEffect, useMemo, useRef, useState } from 'react';
import { importPlugin, installPlugin, listEmployees, loadAgentSettings, loadPlugins, setPluginGrant, uninstallPlugin } from '../../api/client';
import type { AgentConfig, Employee, PluginCatalogItem, PluginGrant, PluginInstallation, PluginSettings } from '../../types/events';

const EMPTY_SETTINGS: PluginSettings = { installations: [], grants: [] };

function userFacingPluginError(reason: unknown) {
  const message = reason instanceof Error ? reason.message.trim() : '';
  if (!message || !/[\u3400-\u9fff]/u.test(message) || /Error:|\/Users\/|\/tmp\/|fork\/exec|no such file|\\[A-Za-z0-9_.-]+\\/i.test(message)) {
    return '插件操作没有完成。请检查插件包结构、MCP 命令和本机依赖后重试。';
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

function capabilityCount(installation: PluginInstallation | undefined) {
  if (!installation) return 0;
  return installation.skills.length + installation.tools.length + installation.toolGroups.length + installation.mcpToolNames.length;
}

export function PluginCenter() {
  const [catalog, setCatalog] = useState<PluginCatalogItem[]>([]);
  const [settings, setSettings] = useState<PluginSettings>(EMPTY_SETTINGS);
  const [positions, setPositions] = useState<AgentConfig[]>([]);
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [selectedId, setSelectedId] = useState('');
  const [busyKey, setBusyKey] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
	const [removeTarget, setRemoveTarget] = useState<PluginInstallation | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  async function refresh(preferredId = '') {
    const [plugins, agentSettings, employeeItems] = await Promise.all([loadPlugins(), loadAgentSettings(), listEmployees()]);
    setCatalog(plugins.catalog);
    setSettings(plugins.settings);
    setPositions(agentSettings.items.filter((item) => item.enabled && item.userVisible !== false));
    setEmployees(employeeItems.filter((item) => item.status === 'active'));
    const nextId = preferredId || selectedId || plugins.settings.installations[0]?.id || plugins.catalog[0]?.id || '';
    setSelectedId(nextId);
  }

  useEffect(() => {
    refresh().catch((reason) => setError(userFacingPluginError(reason)));
  }, []);

  const selectedCatalog = catalog.find((item) => item.id === selectedId);
  const selectedInstallation = settings.installations.find((item) => item.id === selectedId);
  const installedIds = useMemo(() => new Set(settings.installations.map((item) => item.id)), [settings.installations]);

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

  function install(item: PluginCatalogItem) {
    run(`install:${item.id}`, async () => {
      await installPlugin(item.id);
      await refresh(item.id);
      setNotice(`${item.name} 已安装，请为岗位或员工开启。`);
    });
  }

  function remove(item: PluginInstallation) {
    run(`remove:${item.id}`, async () => {
      await uninstallPlugin(item.id);
		setRemoveTarget(null);
      await refresh();
      setNotice(`${item.name} 已卸载，相关授权已清除。`);
    });
  }

  function updateGrant(subjectType: PluginGrant['subjectType'], subjectId: string, enabled: boolean | null) {
    if (!selectedId) return;
    run(`grant:${subjectType}:${subjectId}`, async () => {
      const next = await setPluginGrant(selectedId, subjectType, subjectId, enabled);
      setSettings(next);
    });
  }

  function chooseImport() {
    fileRef.current?.click();
  }

  function importSelected(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    run('import', async () => {
      const installation = await importPlugin(file);
      await refresh(installation.id);
      setNotice(`${installation.name} 已从 ZIP 安装。`);
    });
  }

  return (
    <div className="plugin-center" onChange={(event) => event.stopPropagation()} onBlur={(event) => event.stopPropagation()} onClick={(event) => event.stopPropagation()}>
      <header className="plugin-center-header">
        <div>
          <h3 className="settings-section-title">插件中心</h3>
          <p className="settings-section-desc">插件把 Skills、MCP 和 NoCode 工具组合成一个可安装、可授权的员工能力包。</p>
        </div>
        <button className="secondary-button" type="button" onClick={chooseImport} disabled={busyKey === 'import'}>{busyKey === 'import' ? '导入中…' : '导入 ZIP'}</button>
        <input ref={fileRef} type="file" accept=".zip,application/zip" hidden onChange={importSelected} />
      </header>

      {notice && <div className="plugin-notice" role="status">{notice}</div>}

      <div className="plugin-layout">
        <section className="plugin-catalog" aria-label="插件列表">
          <div className="plugin-list-heading"><strong>能力包</strong><span>{settings.installations.length} 已安装</span></div>
          {catalog.map((item) => {
            const installed = installedIds.has(item.id);
            return (
              <button key={item.id} className={`plugin-list-item${selectedId === item.id ? ' active' : ''}`} type="button" onClick={() => setSelectedId(item.id)}>
                <span className="plugin-monogram">{item.name.slice(0, 1)}</span>
                <span className="plugin-list-copy"><strong>{item.name}</strong><em>{item.category || '能力插件'} · v{item.version}</em></span>
                <b className={installed ? 'installed' : ''}>{installed ? '已安装' : '可安装'}</b>
              </button>
            );
          })}
          {settings.installations.filter((item) => !catalog.some((catalogItem) => catalogItem.id === item.id)).map((item) => (
            <button key={item.id} className={`plugin-list-item${selectedId === item.id ? ' active' : ''}`} type="button" onClick={() => setSelectedId(item.id)}>
              <span className="plugin-monogram">{item.name.slice(0, 1)}</span>
              <span className="plugin-list-copy"><strong>{item.name}</strong><em>本地导入 · v{item.version}</em></span>
              <b className="installed">已安装</b>
            </button>
          ))}
        </section>

        <section className="plugin-detail" aria-live="polite">
          {(selectedCatalog || selectedInstallation) ? (
            <>
              <div className="plugin-detail-hero">
                <div className="plugin-detail-title">
                  <span className="plugin-monogram large">{(selectedCatalog?.name || selectedInstallation?.name || 'P').slice(0, 1)}</span>
                  <div><h4>{selectedCatalog?.name || selectedInstallation?.name}</h4><p>{selectedCatalog?.description || selectedInstallation?.description}</p></div>
                </div>
                {selectedInstallation ? (
                  <button className="secondary-button danger" type="button" disabled={busyKey === `remove:${selectedId}`} onClick={() => setRemoveTarget(selectedInstallation)}>{busyKey === `remove:${selectedId}` ? '卸载中…' : '卸载'}</button>
                ) : selectedCatalog ? (
                  <button className="primary-button" type="button" disabled={busyKey === `install:${selectedId}`} onClick={() => install(selectedCatalog)}>{busyKey === `install:${selectedId}` ? '安装中…' : '安装插件'}</button>
                ) : null}
              </div>

              {selectedInstallation ? (
                <>
                  <div className="plugin-facts">
                    <span><b>{capabilityCount(selectedInstallation)}</b> 项能力</span>
                    <span><b>{selectedInstallation.skills.length}</b> Skills</span>
                    <span><b>{selectedInstallation.mcpServers.length}</b> MCP</span>
                    <span><b>{selectedInstallation.source === 'zip' ? '本地' : '内置'}</b> 来源</span>
                  </div>

                  <section className="plugin-grants-section">
                    <div className="plugin-section-heading"><div><h5>岗位授权</h5><p>岗位授权会动态应用到该岗位的所有员工。</p></div></div>
                    <div className="plugin-grant-grid">
                      {positions.map((position) => {
                        const grant = explicitGrant(settings.grants, selectedId, 'position', position.id);
                        return <label key={position.id} className="plugin-grant-row"><span><strong>{position.name}</strong><em>{position.description || position.id}</em></span><input type="checkbox" checked={Boolean(grant?.enabled)} disabled={busyKey === `grant:position:${position.id}`} onChange={(event) => updateGrant('position', position.id, event.target.checked)} /></label>;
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
                            <input type="checkbox" checked={state.enabled} disabled={busyKey === `grant:employee:${employee.id}`} onChange={(event) => updateGrant('employee', employee.id, event.target.checked)} />
                          </div>
                        );
                      })}
                    </div>
                  </section>
                </>
              ) : <div className="plugin-install-prompt"><strong>安装后才会进入公司能力库</strong><p>默认不会授权给任何岗位或员工，安装完成后由你明确开启。</p></div>}
            </>
          ) : <div className="plugin-empty">当前没有可用插件。</div>}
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
					<p>插件文件以及它对岗位、员工的授权都会删除。员工将立即失去由这个插件提供的能力。</p>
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
