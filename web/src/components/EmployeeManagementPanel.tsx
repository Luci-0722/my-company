import { useEffect, useState } from 'react';
import { fireEmployee, listAllModelOptions, listEmployees, loadTeamSettings, updateEmployeeModel } from '../api/client';
import type { Employee, ModelOption, TeamConfig } from '../types/events';

function employeeRoleLabel(role: string) {
  switch (role) {
    case 'chairman':
      return '董事长';
    case 'executive_assistant':
      return '董事长助理';
    case 'team_leader':
      return '团队负责人';
    case 'employee':
      return '普通员工';
    default:
      return role || '-';
  }
}

function employeeStatusLabel(status: string) {
  return status === 'active' ? '在职' : status || '-';
}

function employeeCanBeDismissed(employee: Employee) {
  return employee.role !== 'chairman' && employee.role !== 'executive_assistant' && employee.role !== 'team_leader';
}

function modelOptionValue(option: ModelOption) {
  const providerName = option.providerName?.trim();
  const modelName = (option.modelId || option.id)?.trim();
  if (!modelName) return '';
  return providerName && !modelName.includes('/') ? `${providerName}/${modelName}` : modelName;
}

type Props = {
  onClose: () => void;
};

export function EmployeeManagementPanel({ onClose }: Props) {
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [teamFilter, setTeamFilter] = useState('');
  const [roleFilter, setRoleFilter] = useState('');
  const [refreshKey, setRefreshKey] = useState(0);
  const [modelOptions, setModelOptions] = useState<string[]>([]);
  const [busyEmployeeId, setBusyEmployeeId] = useState('');
  const [configuringEmployeeId, setConfiguringEmployeeId] = useState('');
  const [modelDraft, setModelDraft] = useState('');
  const [teamConfigs, setTeamConfigs] = useState<TeamConfig[]>([]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError('');
    listEmployees()
      .then((items) => {
        if (cancelled) return;
        setEmployees(items || []);
      })
      .catch((caught) => {
        if (!cancelled) setError(caught instanceof Error ? caught.message : String(caught));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [refreshKey]);

  useEffect(() => {
    let cancelled = false;
    listAllModelOptions()
      .then((items) => {
        if (cancelled) return;
        setModelOptions([...new Set((items || []).map(modelOptionValue).filter(Boolean))]);
      })
      .catch(() => {
        if (!cancelled) setModelOptions([]);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    let cancelled = false;
    loadTeamSettings()
      .then((settings) => {
        if (cancelled) return;
        setTeamConfigs(settings.items);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  async function saveEmployeeModel(employee: Employee, modelName: string) {
    setBusyEmployeeId(employee.id);
    setError('');
    try {
      const updated = await updateEmployeeModel(employee.id, modelName);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
      setConfiguringEmployeeId('');
      setModelDraft('');
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  async function dismissEmployee(employee: Employee) {
    if (!employeeCanBeDismissed(employee)) {
      return;
    }
    if (!window.confirm(`确定开除“${employee.name || employee.id}”吗？该员工会从当前团队会话中移除。`)) {
      return;
    }
    setBusyEmployeeId(employee.id);
    setError('');
    try {
      const updated = await fireEmployee(employee.id);
      setEmployees((current) => current.map((item) => (item.id === updated.id ? updated : item)));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setBusyEmployeeId('');
    }
  }

  const teamFilterOptions = teamConfigs
    .filter((team) => team.userVisible !== false)
    .map((team) => [team.id, team.name] as const)
    .sort((left, right) => left[1].localeCompare(right[1], 'zh-Hans-CN'));
  const roleFilterOptions = Array.from(new Set(employees.map((employee) => employee.role).filter(Boolean)))
    .sort((left, right) => employeeRoleLabel(left).localeCompare(employeeRoleLabel(right), 'zh-Hans-CN'));
  const visibleEmployees = employees.filter((employee) => {
    if (teamFilter) {
      const employeeTeam = employee.teamId?.trim() || employee.teamName?.trim();
      if (employeeTeam !== teamFilter) return false;
    }
    if (roleFilter && employee.role !== roleFilter) {
      return false;
    }
    const needle = query.trim().toLowerCase();
    if (!needle) return true;
    return [
      employee.name,
      employee.id,
      employee.title,
      employee.role,
      employee.teamName,
      employee.status,
    ].some((value) => value?.toLowerCase().includes(needle));
  });
  const configuringEmployee = employees.find((employee) => employee.id === configuringEmployeeId) || null;

  function openModelConfig(employee: Employee) {
    setConfiguringEmployeeId(employee.id);
    setModelDraft(employee.modelName || '');
    setError('');
  }

  function closeModelConfig() {
    if (busyEmployeeId) {
      return;
    }
    setConfiguringEmployeeId('');
    setModelDraft('');
  }

  return (
    <main className="settings-page employee-management-page">
      <section className="settings-panel employee-management-shell">
        <header className="settings-header">
          <div className="settings-header-left">
            <h2>员工管理</h2>
            <span>查看公司员工目录、工号、岗位和团队归属。</span>
          </div>
          <button className="ghost-button" type="button" onClick={onClose}>返回办公室</button>
        </header>
        <section className="team-panel team-employees-panel employee-management-panel">
          <div className="team-panel-header">
            <strong>员工目录</strong>
            <span>{visibleEmployees.length} / {employees.length} 名员工</span>
          </div>
          <div className="team-employee-toolbar">
            <input
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="搜索姓名、工号、岗位或团队"
              aria-label="搜索员工"
            />
            <select value={teamFilter} onChange={(event) => setTeamFilter(event.target.value)} aria-label="按团队筛选员工">
              <option value="">全部团队模版</option>
              {teamFilterOptions.map(([teamId, teamName]) => (
                <option key={teamId} value={teamId}>{teamName}</option>
              ))}
            </select>
            <select value={roleFilter} onChange={(event) => setRoleFilter(event.target.value)} aria-label="按 Role 筛选员工">
              <option value="">全部 Role</option>
              {roleFilterOptions.map((role) => (
                <option key={role} value={role}>{employeeRoleLabel(role)}</option>
              ))}
            </select>
            <button type="button" onClick={() => setRefreshKey((value) => value + 1)} disabled={loading}>
              {loading ? '刷新中' : '刷新'}
            </button>
          </div>
          <div className="team-employee-table-wrap">
            <table className="team-employee-table">
              <thead>
                <tr>
                  <th>姓名</th>
                  <th>工号</th>
                  <th>岗位</th>
                  <th>Role</th>
                  <th>团队</th>
                  <th>模型</th>
                  <th>状态</th>
                  <th>操作</th>
                </tr>
              </thead>
              <tbody>
                {visibleEmployees.map((employee) => {
                  const canDismiss = employeeCanBeDismissed(employee);
                  return (
                    <tr key={employee.id}>
                      <td>
                        <strong>{employee.name || '-'}</strong>
                        <span>{employee.description || employee.participantId}</span>
                      </td>
                      <td><code>{employee.id}</code></td>
                      <td>{employee.title || employee.agentType || '-'}</td>
                      <td>{employeeRoleLabel(employee.role)}</td>
                      <td>
                        <strong>{employee.teamName || '-'}</strong>
                        <span>{employee.teamId || '-'}</span>
                      </td>
                      <td>
                        <div className="team-employee-model-cell">
                          <strong>{employee.modelName || '默认模型'}</strong>
                          <button
                            className="team-employee-config-button"
                            type="button"
                            onClick={() => openModelConfig(employee)}
                            disabled={busyEmployeeId === employee.id || employee.status !== 'active'}
                          >
                            配置
                          </button>
                        </div>
                      </td>
                      <td><span className={`team-employee-status ${employee.status === 'active' ? 'active' : ''}`}>{employeeStatusLabel(employee.status)}</span></td>
                      <td>
                        <button
                          className="team-employee-danger-button"
                          type="button"
                          onClick={() => dismissEmployee(employee)}
                          disabled={busyEmployeeId === employee.id || employee.status !== 'active' || !canDismiss}
                          title={canDismiss ? '开除员工' : `${employeeRoleLabel(employee.role)}不能被开除`}
                        >
                          {busyEmployeeId === employee.id ? '处理中' : '开除'}
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
            {loading && <div className="team-empty-state">正在读取员工目录...</div>}
            {!loading && error && <div className="team-empty-state">读取员工目录失败：{error}</div>}
            {!loading && !error && employees.length === 0 && <div className="team-empty-state">公司员工目录还没有员工。</div>}
            {!loading && !error && employees.length > 0 && visibleEmployees.length === 0 && <div className="team-empty-state">没有符合条件的员工。</div>}
          </div>
        </section>
      </section>
      {configuringEmployee && (
        <div
          className="modal-backdrop employee-model-backdrop"
          role="presentation"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) {
              closeModelConfig();
            }
          }}
        >
          <section className="employee-model-dialog" role="dialog" aria-modal="true" aria-labelledby="employee-model-title">
            <div className="dialog-header">
              <h2 id="employee-model-title">配置员工模型</h2>
              <button className="dialog-close" type="button" onClick={closeModelConfig} aria-label="关闭">×</button>
            </div>
            <div className="dialog-body employee-model-dialog-body">
              <div className="employee-model-target">
                <strong>{configuringEmployee.name || configuringEmployee.id}</strong>
                <span>{configuringEmployee.title || configuringEmployee.agentType || '-'} / {employeeRoleLabel(configuringEmployee.role)}</span>
              </div>
              <label>
                <span>模型</span>
                <select
                  value={modelDraft}
                  onChange={(event) => setModelDraft(event.target.value)}
                  disabled={busyEmployeeId === configuringEmployee.id}
                  aria-label={`配置 ${configuringEmployee.name || configuringEmployee.id} 的模型`}
                >
                  <option value="">使用岗位或全局默认模型</option>
                  {modelOptions.map((model) => (
                    <option key={model} value={model}>{model}</option>
                  ))}
                  {configuringEmployee.modelName && !modelOptions.includes(configuringEmployee.modelName) && (
                    <option value={configuringEmployee.modelName}>{configuringEmployee.modelName}</option>
                  )}
                </select>
              </label>
              {modelOptions.length === 0 && <p>还没有可选模型，请先在公司管理里配置模型。</p>}
            </div>
            <div className="dialog-actions">
              <button className="secondary-button" type="button" onClick={closeModelConfig} disabled={Boolean(busyEmployeeId)}>取消</button>
              <button
                className="primary-button"
                type="button"
                onClick={() => saveEmployeeModel(configuringEmployee, modelDraft)}
                disabled={busyEmployeeId === configuringEmployee.id}
              >
                {busyEmployeeId === configuringEmployee.id ? '保存中' : '保存配置'}
              </button>
            </div>
          </section>
        </div>
      )}
    </main>
  );
}
