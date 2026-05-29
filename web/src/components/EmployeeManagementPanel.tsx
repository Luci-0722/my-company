import { useEffect, useState } from 'react';
import { listEmployees } from '../api/client';
import type { Employee } from '../types/events';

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

type Props = {
  onClose: () => void;
};

export function EmployeeManagementPanel({ onClose }: Props) {
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [refreshKey, setRefreshKey] = useState(0);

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

  const visibleEmployees = employees.filter((employee) => {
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
            <span>{employees.length} 名员工</span>
          </div>
          <div className="team-employee-toolbar">
            <input
              value={query}
              onChange={(event) => setQuery(event.target.value)}
              placeholder="搜索姓名、工号、岗位或团队"
              aria-label="搜索员工"
            />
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
                  <th>状态</th>
                </tr>
              </thead>
              <tbody>
                {visibleEmployees.map((employee) => (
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
                    <td><span className={`team-employee-status ${employee.status === 'active' ? 'active' : ''}`}>{employeeStatusLabel(employee.status)}</span></td>
                  </tr>
                ))}
              </tbody>
            </table>
            {loading && <div className="team-empty-state">正在读取员工目录...</div>}
            {!loading && error && <div className="team-empty-state">读取员工目录失败：{error}</div>}
            {!loading && !error && employees.length === 0 && <div className="team-empty-state">公司员工目录还没有员工。</div>}
            {!loading && !error && employees.length > 0 && visibleEmployees.length === 0 && <div className="team-empty-state">没有符合条件的员工。</div>}
          </div>
        </section>
      </section>
    </main>
  );
}
