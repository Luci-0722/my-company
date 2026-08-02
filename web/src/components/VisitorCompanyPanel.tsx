import { useEffect, useMemo, useState, type FormEvent, type KeyboardEvent } from 'react';
import {
  loadVisitorCompany,
  sendVisitorMessage,
  updateVisitorPresence,
  type VisitorCompanySnapshot,
  type VisitorEmployee,
  type VisitorGrant,
  type SocialProfile,
} from '../api/socialClient';

type Props = {
  grant: VisitorGrant;
  sourceCompanyId: string;
  visitorProfile: SocialProfile;
  decorationTheme: string;
  onBack: () => void;
  onError: (message: string) => void;
};

function employeeAvatar(employee: VisitorEmployee) {
  const appearance = employee.appearance?.trim() || 'style-01';
  return `/assets/office-sprites/character-bases/${encodeURIComponent(appearance)}.png`;
}

function accessLabel(grant: VisitorGrant) {
  if (grant.access_level === 'full') return '完全权限';
  if (grant.access_level === 'message') return '可发消息';
  return '只看';
}

function userFacingError(caught: unknown) {
  return (caught instanceof Error ? caught.message : String(caught || '读取公司失败')).replace(/^Error:\s*/i, '');
}

export function VisitorCompanyPanel({ grant, sourceCompanyId, visitorProfile, decorationTheme, onBack, onError }: Props) {
  const [snapshot, setSnapshot] = useState<VisitorCompanySnapshot | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [selectedTeam, setSelectedTeam] = useState('');
  const [selectedEmployeeId, setSelectedEmployeeId] = useState('');
  const [draft, setDraft] = useState('');
  const [sending, setSending] = useState(false);
  const [sentNotice, setSentNotice] = useState('');

  async function loadCompany() {
    setLoading(true);
    setLoadError('');
    try {
      const next = await loadVisitorCompany(grant.company_id);
      setSnapshot(next);
      const firstTeam = next.employees[0]?.teamName || next.conversations[0]?.title || '';
      setSelectedTeam((current) => current || firstTeam);
    } catch (caught) {
      setLoadError(userFacingError(caught));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    let stopped = false;
    let pendingPresence = Promise.resolve();
    const announcePresence = () => {
      pendingPresence = pendingPresence.finally(() => {
        if (stopped) return undefined;
        return updateVisitorPresence(grant.company_id, true).catch(() => undefined);
      });
    };
    loadCompany();
    announcePresence();
    const heartbeat = window.setInterval(announcePresence, 15_000);
    return () => {
      stopped = true;
      window.clearInterval(heartbeat);
      pendingPresence.finally(() => updateVisitorPresence(grant.company_id, false).catch(() => undefined));
    };
  }, [grant.company_id]);

  const teams = useMemo(() => {
    const counts = new Map<string, number>();
    snapshot?.employees.forEach((employee) => counts.set(employee.teamName || '未分组', (counts.get(employee.teamName || '未分组') || 0) + 1));
    return Array.from(counts, ([name, count]) => ({ name, count }));
  }, [snapshot]);

  const visibleEmployees = useMemo(
    () => snapshot?.employees.filter((employee) => (employee.teamName || '未分组') === selectedTeam) || [],
    [selectedTeam, snapshot],
  );
  const selectedEmployee = snapshot?.employees.find((employee) => employee.id === selectedEmployeeId) || null;
  const canMessage = grant.access_level === 'message' || grant.access_level === 'full';

  async function submitMessage(event: FormEvent) {
    event.preventDefault();
    if (!selectedEmployee || !canMessage || !sourceCompanyId || !draft.trim() || sending) return;
    setSending(true);
    setSentNotice('');
    try {
      await sendVisitorMessage(
        grant.company_id,
        selectedEmployee.conversationId,
        selectedEmployee.participantId,
        draft.trim(),
        sourceCompanyId,
      );
      setDraft('');
      setSentNotice(`消息已交给 ${selectedEmployee.name}`);
    } catch (caught) {
      onError(userFacingError(caught));
    } finally {
      setSending(false);
    }
  }

  function handleKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing) return;
    event.preventDefault();
    event.currentTarget.form?.requestSubmit();
  }

  return (
    <main className="settings-page social-management-page visitor-company-page" data-decoration-theme={decorationTheme}>
      <section className="settings-panel social-management-shell visitor-company-shell">
        <header className="settings-header social-workbench-header visitor-company-header">
          <div className="settings-header-left">
            <img className="friend-header-icon" src="/assets/ui-icons/pixel-office-actions/company-management.png" alt="" />
            <div><strong>{snapshot?.companyName || grant.company_name}</strong><span>访客访问 · {accessLabel(grant)}</span></div>
          </div>
          <div className="settings-header-right"><button type="button" onClick={onBack}>返回好友通讯</button></div>
        </header>

        <div className="visitor-company-workbench">
          <aside className="visitor-company-directory">
            <div className="visitor-company-directory-title"><strong>公司团队</strong><span>{snapshot?.employees.length || 0} 位员工</span></div>
            <nav aria-label="公司团队列表">
              {teams.map((team) => <button type="button" key={team.name} className={selectedTeam === team.name ? 'active' : ''} onClick={() => { setSelectedTeam(team.name); setSelectedEmployeeId(''); setSentNotice(''); }}><span>{team.name}</span><em>{team.count}</em></button>)}
            </nav>
            <div className="visitor-company-access"><strong>当前权限</strong><span>{accessLabel(grant)}</span><p>{canMessage ? '可以选择员工并发送消息。' : '可以查看公司团队和员工。'}</p></div>
          </aside>

          <section className="visitor-office-stage">
            {loading && <div className="visitor-company-state"><img src="/assets/ui-icons/pixel-office-actions/company-communication.png" alt="" /><strong>正在进入公司…</strong><span>连接对方公司的本地节点</span></div>}
            {!loading && loadError && <div className="visitor-company-state"><strong>暂时无法进入公司</strong><span>{loadError}</span><button type="button" onClick={loadCompany}>重新连接</button></div>}
            {!loading && !loadError && snapshot && <>
              <header><div><strong>{selectedTeam || '公司办公室'}</strong><span>{visibleEmployees.length} 位员工</span></div><span className="visitor-presence-label">访客在线</span></header>
              <div className="visitor-office-floor">
                {visibleEmployees.map((employee) => <button type="button" key={employee.id} className={selectedEmployeeId === employee.id ? 'active' : ''} onClick={() => { setSelectedEmployeeId(employee.id); setSentNotice(''); }}><img src={employeeAvatar(employee)} alt="" /><strong>{employee.name}</strong><span>{employee.title}</span></button>)}
                {!visibleEmployees.length && <div className="visitor-office-empty">这个团队还没有员工</div>}
                <div className="visitor-self-character" aria-label={`${visitorProfile.display_name} 正在访问公司`}><img src={`/assets/office-sprites/character-bases/${encodeURIComponent(visitorProfile.chairman_appearance || 'chairman-01')}.png`} alt="" /><strong>{visitorProfile.display_name} · 来访董事长</strong></div>
              </div>
              <footer className="visitor-employee-contact">
                {selectedEmployee ? <>
                  <div className="visitor-contact-person"><img src={employeeAvatar(selectedEmployee)} alt="" /><div><strong>{selectedEmployee.name}</strong><span>{selectedEmployee.title} · {selectedEmployee.teamName}</span></div></div>
                  <form onSubmit={submitMessage}>
                    <textarea value={draft} onChange={(event) => setDraft(event.target.value)} onKeyDown={handleKeyDown} maxLength={4000} disabled={!canMessage || !sourceCompanyId} placeholder={canMessage ? `给 ${selectedEmployee.name} 发消息…` : '当前权限为只看'} />
                    <div><span>{sentNotice || (!canMessage ? '公司主人未开放发送消息权限' : !sourceCompanyId ? '先把当前公司连接到云端后才能发送' : 'Enter 发送 · Shift+Enter 换行')}</span><button type="submit" disabled={!canMessage || !sourceCompanyId || !draft.trim() || sending}>{sending ? '发送中…' : '发送'}</button></div>
                  </form>
                </> : <div className="visitor-contact-placeholder"><strong>选择一位员工</strong><span>{canMessage ? '可以查看员工信息并发送消息' : '可以查看员工信息'}</span></div>}
              </footer>
            </>}
          </section>
        </div>
      </section>
    </main>
  );
}
