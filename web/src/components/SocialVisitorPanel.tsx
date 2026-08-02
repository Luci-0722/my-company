import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import {
  claimCurrentCompany,
  loadCloudCompanyId,
  loadFriendRequests,
  loadFriends,
  loadManagedCompanies,
  loadSocialProfile,
  loadVisitableCompanies,
  loadVisitorCompany,
  loadVisitorConversation,
  loadVisitorGrants,
  loadVisitorReception,
  loginSocial,
  logoutSocial,
  registerSocial,
  removeFriend,
  resolveFriendRequest,
  revokeVisitorGrant,
  saveVisitorGrant,
  setVisitorReception,
  sendFriendRequest,
  sendVisitorMessage,
  socialSession,
  updateVisitorPresence,
  type SocialFriend,
  type SocialFriendRequest,
  type SocialProfile,
  type VisitorAccessLevel,
  type VisitorCompanySnapshot,
  type VisitorConversationSnapshot,
  type VisitorGrant,
} from '../api/socialClient';

type Tab = 'friends' | 'requests' | 'visitors' | 'companies' | 'card';

type Props = {
  chairmanAppearance: string;
  decorationTheme?: string;
  onClose: () => void;
  onError: (message: string) => void;
};

const accessLabels: Record<VisitorAccessLevel, string> = {
  view: '只看',
  message: '能发消息',
  full: '完全权限',
};

function friendlyError(caught: unknown) {
  return (caught instanceof Error ? caught.message : String(caught || '操作失败')).replace(/^Error:\s*/i, '');
}

function messageText(content: Array<{ type: string; text?: string }>) {
  return content.filter((block) => block.type === 'text').map((block) => block.text || '').join('\n').trim();
}

function invitedFriendCode() {
  const query = window.location.hash.split('?')[1] || '';
  return new URLSearchParams(query).get('code')?.trim().toUpperCase() || '';
}

export function SocialVisitorPanel({ chairmanAppearance, decorationTheme = 'classic', onClose, onError }: Props) {
  const [sessionLoading, setSessionLoading] = useState(true);
  const [loggedIn, setLoggedIn] = useState(false);
  const [authMode, setAuthMode] = useState<'login' | 'register'>('login');
  const [authBusy, setAuthBusy] = useState(false);
  const [authForm, setAuthForm] = useState({ email: '', password: '', displayName: '' });
  const [tab, setTab] = useState<Tab>('friends');
  const [profile, setProfile] = useState<SocialProfile | null>(null);
  const [friends, setFriends] = useState<SocialFriend[]>([]);
  const [requests, setRequests] = useState<SocialFriendRequest[]>([]);
  const [grants, setGrants] = useState<VisitorGrant[]>([]);
  const [companies, setCompanies] = useState<VisitorGrant[]>([]);
  const [companyId, setCompanyId] = useState('');
  const [friendCode, setFriendCode] = useState(invitedFriendCode);
  const [busy, setBusy] = useState('');
  const [pendingGrant, setPendingGrant] = useState<{ friend: SocialFriend; level: VisitorAccessLevel } | null>(null);
  const [visitedGrant, setVisitedGrant] = useState<VisitorGrant | null>(null);
  const [visitedCompany, setVisitedCompany] = useState<VisitorCompanySnapshot | null>(null);
  const [visitedConversation, setVisitedConversation] = useState<VisitorConversationSnapshot | null>(null);
  const [visitorTarget, setVisitorTarget] = useState('group');
  const [visitorDraft, setVisitorDraft] = useState('');
  const [presentVisitors, setPresentVisitors] = useState<Record<string, SocialProfile>>({});
  const [receptionAccepting, setReceptionAccepting] = useState(true);

  const report = useCallback((caught: unknown) => onError(friendlyError(caught)), [onError]);

  const refresh = useCallback(async () => {
    const [nextProfile, nextFriends, nextRequests, nextCompanies, nextCompanyId, managedCompanies] = await Promise.all([
      loadSocialProfile(),
      loadFriends(),
      loadFriendRequests(),
      loadVisitableCompanies(),
      loadCloudCompanyId(),
      loadManagedCompanies(),
    ]);
    setProfile(nextProfile);
    setFriends(nextFriends);
    setRequests(nextRequests);
    setCompanies(nextCompanies);
    setCompanyId(nextCompanyId);
    if (nextCompanyId) {
      const isOwner = managedCompanies.some((company) => company.id === nextCompanyId && company.role === 'owner');
      if (!isOwner) {
        // 修复已经登录但尚未关联的本地账号，用户不需要再次执行“认领”。
        await claimCurrentCompany();
      }
      const [nextGrants, accepting] = await Promise.all([
        loadVisitorGrants(nextCompanyId),
        loadVisitorReception(nextCompanyId),
      ]);
      setGrants(nextGrants);
      setReceptionAccepting(accepting);
    } else {
      setGrants([]);
      setReceptionAccepting(true);
    }
  }, []);

  useEffect(() => {
    socialSession()
      .then(async (session) => {
        setLoggedIn(session.loggedIn);
        if (session.loggedIn) await refresh();
      })
      .catch(report)
      .finally(() => setSessionLoading(false));
  }, [refresh, report]);

  useEffect(() => {
    if (!loggedIn) return;
    const source = new EventSource('/api/social/events');
    source.addEventListener('update', (event) => {
      try {
        const update = JSON.parse((event as MessageEvent<string>).data) as {
          type?: string;
          data?: { company_id?: string; visitor?: SocialProfile };
        };
        const visitor = update.data?.visitor;
        if (visitor && update.data?.company_id === companyId) {
          setPresentVisitors((current) => {
            const next = { ...current };
            if (update.type === 'visitor.exited') delete next[visitor.user_id];
            else if (update.type === 'visitor.entered' || update.type === 'visitor.activity') next[visitor.user_id] = visitor;
            return next;
          });
        }
        if (update.type?.startsWith('friend') || update.type?.startsWith('visitor_grant')) {
          refresh().catch(report);
        }
        if (update.type === 'visitor_reception.changed' && update.data?.company_id === visitedGrant?.company_id) {
          const accepting = Boolean((update.data as { accepting?: boolean }).accepting);
          if (!accepting) {
            setVisitedGrant(null);
            setVisitedCompany(null);
            setVisitedConversation(null);
            onError('公司主人已暂停接待。');
          }
        }
        if (update.type === 'visitor_grant.revoked' && update.data?.company_id === visitedGrant?.company_id) {
          setVisitedGrant(null);
          setVisitedCompany(null);
          setVisitedConversation(null);
          onError('公司主人已撤销你的访问权限。');
        }
      } catch {
        // 忽略格式无效的单条事件，EventSource 会继续接收后续事件。
      }
    });
    return () => source.close();
  }, [companyId, loggedIn, onError, refresh, report, visitedGrant?.company_id]);

  useEffect(() => {
    if (!visitedGrant || !visitedConversation) return;
    const timer = window.setInterval(() => {
      loadVisitorConversation(visitedGrant.company_id, visitedConversation.conversation.id)
        .then(setVisitedConversation)
        .catch(() => undefined);
    }, 5000);
    return () => window.clearInterval(timer);
  }, [visitedGrant, visitedConversation?.conversation.id]);

  async function submitAuth(event: FormEvent) {
    event.preventDefault();
    setAuthBusy(true);
    try {
      if (authMode === 'register') {
        await registerSocial({
          email: authForm.email,
          password: authForm.password,
          device_name: 'My Company 本机',
          display_name: authForm.displayName,
          chairman_appearance: chairmanAppearance,
        });
      } else {
        await loginSocial({ email: authForm.email, password: authForm.password, device_name: 'My Company 本机' });
      }
      setLoggedIn(true);
      await refresh();
    } catch (caught) {
      report(caught);
    } finally {
      setAuthBusy(false);
    }
  }

  async function runAction(key: string, action: () => Promise<void>) {
    setBusy(key);
    try {
      await action();
      await refresh();
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
    }
  }

  async function openCompany(grant: VisitorGrant) {
    if (!grant.node_online) return;
    setBusy(`company-${grant.company_id}`);
    try {
      const snapshot = await loadVisitorCompany(grant.company_id);
      await updateVisitorPresence(grant.company_id, true);
      setVisitedGrant(grant);
      setVisitedCompany(snapshot);
      setVisitedConversation(null);
      setVisitorTarget('group');
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
    }
  }

  function leaveVisitedCompany() {
    if (visitedGrant) {
      updateVisitorPresence(visitedGrant.company_id, false).catch(() => undefined);
    }
    setVisitedGrant(null);
    setVisitedCompany(null);
    setVisitedConversation(null);
  }

  function closePanel() {
    if (visitedGrant) {
      updateVisitorPresence(visitedGrant.company_id, false).catch(() => undefined);
    }
    onClose();
  }

  async function openConversation(conversationId: string) {
    if (!visitedGrant) return;
    setBusy(`conversation-${conversationId}`);
    try {
      const snapshot = await loadVisitorConversation(visitedGrant.company_id, conversationId);
      setVisitedConversation(snapshot);
      setVisitorTarget('group');
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
    }
  }

  async function submitVisitorMessage(event: FormEvent) {
    event.preventDefault();
    if (!visitedGrant || !visitedConversation || !visitorDraft.trim() || !companyId) return;
    setBusy('visitor-message');
    try {
      await sendVisitorMessage(
        visitedGrant.company_id,
        visitedConversation.conversation.id,
        visitorTarget,
        visitorDraft.trim(),
        companyId,
      );
      setVisitorDraft('');
      setVisitedConversation(await loadVisitorConversation(visitedGrant.company_id, visitedConversation.conversation.id));
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
    }
  }

  const incomingRequests = requests.filter((request) => request.direction === 'incoming');
  const outgoingRequests = requests.filter((request) => request.direction === 'outgoing');
  const visitedEmployees = useMemo(
    () => visitedCompany?.employees.filter((employee) => employee.conversationId === visitedConversation?.conversation.id) || [],
    [visitedCompany, visitedConversation],
  );

  if (sessionLoading) {
    return <div className="social-panel-backdrop"><section className="social-panel"><p className="social-loading">正在打开在线好友服务…</p></section></div>;
  }

  if (!loggedIn) {
    return (
      <div className="social-panel-backdrop">
        <section className="social-auth-panel" aria-label="登录在线好友">
          <button className="social-close" type="button" onClick={closePanel} aria-label="关闭">×</button>
          <div className="social-auth-copy">
            <span>在线模式</span>
            <h1>让好友来你的公司做客</h1>
            <p>未登录时本地公司照常使用。登录后才开启好友、访客授权和公网访问。</p>
            <ul>
              <li>好友关系需要双方确认</li>
              <li>公司授权由主人单向设置</li>
              <li>主人电脑离线时不会上传公司内容</li>
            </ul>
          </div>
          <form className="social-auth-form" onSubmit={submitAuth}>
            <div className="social-auth-switch">
              <button type="button" className={authMode === 'login' ? 'active' : ''} onClick={() => setAuthMode('login')}>登录</button>
              <button type="button" className={authMode === 'register' ? 'active' : ''} onClick={() => setAuthMode('register')}>注册</button>
            </div>
            {authMode === 'register' && (
              <label><span>公开昵称</span><input required maxLength={80} value={authForm.displayName} onChange={(event) => setAuthForm({ ...authForm, displayName: event.target.value })} /></label>
            )}
            <label><span>邮箱</span><input required type="email" autoComplete="email" value={authForm.email} onChange={(event) => setAuthForm({ ...authForm, email: event.target.value })} /></label>
            <label><span>密码</span><input required minLength={8} type="password" autoComplete={authMode === 'login' ? 'current-password' : 'new-password'} value={authForm.password} onChange={(event) => setAuthForm({ ...authForm, password: event.target.value })} /></label>
            <button className="social-primary" type="submit" disabled={authBusy}>{authBusy ? '请稍候…' : authMode === 'login' ? '登录并开启在线模式' : '注册并开启在线模式'}</button>
          </form>
        </section>
      </div>
    );
  }

  if (visitedGrant && visitedCompany) {
    return (
      <div className="social-panel-backdrop">
        <section className="social-panel visitor-company-panel">
          <header className="social-header">
            <button type="button" className="social-back" onClick={leaveVisitedCompany}>← 返回可访问的公司</button>
            <div><span>正在访问</span><h1>{visitedCompany.companyName}</h1></div>
            <div className="social-header-actions"><span className={`social-access ${visitedGrant.access_level}`}>{accessLabels[visitedGrant.access_level]}</span><button className="social-close" type="button" onClick={closePanel}>×</button></div>
          </header>
          <div className="visitor-company-layout">
            <aside className="visitor-company-directory">
              <strong>全部办公室</strong>
              {visitedCompany.conversations.map((conversation) => (
                <button className={visitedConversation?.conversation.id === conversation.id ? 'active' : ''} type="button" key={conversation.id} onClick={() => openConversation(conversation.id)}>
                  <span>{conversation.kind === 'company' ? '董事长办公室' : conversation.title || '未命名团队'}</span>
                  <small>{conversation.participants?.length || 0} 位员工</small>
                </button>
              ))}
              <strong>全部员工</strong>
              {visitedCompany.employees.map((employee) => <div className="visitor-employee-row" key={employee.id}><span>{employee.name}</span><small>{employee.teamName} · {employee.title}</small></div>)}
            </aside>
            <main className="visitor-conversation">
              {!visitedConversation ? (
                <div className="social-empty"><strong>选择一个办公室</strong><p>可查看原始会话、Run、工具执行、Reasoning、事件和工作区路径。</p></div>
              ) : (
                <>
                  <div className="visitor-conversation-heading">
                    <div><h2>{visitedConversation.conversation.title}</h2><code>{visitedConversation.conversation.workspacePath || '未设置工作区'}</code></div>
                    <span>{visitedConversation.messages.length} 消息 · {visitedConversation.runs.length} Runs · {Object.values(visitedConversation.events).flat().length} 事件</span>
                  </div>
                  <div className="visitor-message-list">
                    {visitedConversation.messages.map((message) => (
                      <article className={`visitor-message ${message.role}`} key={message.id}>
                        <header><strong>{message.role}</strong><span>{message.agentId}</span><time>{new Date(message.createdAt).toLocaleString()}</time></header>
                        {message.senderKind === 'external_chairman' && <div className="message-source-badge">来自：{message.senderCompanyName}董事长 {message.senderDisplayName}</div>}
                        {message.replyAudience && <div className="message-source-badge reply">回复给：{message.replyAudience.companyName}董事长 {message.replyAudience.displayName}</div>}
                        <p>{messageText(message.content) || '（无文本正文）'}</p>
                        {message.reasoningContent && <details><summary>Reasoning</summary><pre>{message.reasoningContent}</pre></details>}
                        {Boolean(message.toolCalls?.length || message.toolResult) && <details><summary>Tool 原始字段</summary><pre>{JSON.stringify({ toolCalls: message.toolCalls, toolResult: message.toolResult }, null, 2)}</pre></details>}
                      </article>
                    ))}
                  </div>
                  <details className="visitor-raw-events"><summary>查看完整 Runs 与内部事件</summary><pre>{JSON.stringify({ runs: visitedConversation.runs, events: visitedConversation.events }, null, 2)}</pre></details>
                  {visitedGrant.access_level === 'view' ? (
                    <div className="visitor-readonly">当前权限为“只看”，可以查看完整会话，但不能发送消息。</div>
                  ) : (
                    <form className="visitor-composer" onSubmit={submitVisitorMessage}>
                      <select value={visitorTarget} onChange={(event) => setVisitorTarget(event.target.value)}>
                        <option value="group">发送到团队群聊</option>
                        {visitedEmployees.map((employee) => <option value={employee.participantId} key={employee.id}>发送给 {employee.name}</option>)}
                      </select>
                      <textarea value={visitorDraft} onChange={(event) => setVisitorDraft(event.target.value)} placeholder="消息将直接写入对方公司的原会话" />
                      <button className="social-primary" disabled={busy === 'visitor-message'}>{busy === 'visitor-message' ? '发送中…' : '发送消息'}</button>
                    </form>
                  )}
                </>
              )}
            </main>
          </div>
        </section>
      </div>
    );
  }

  return (
    <main className="settings-page employee-management-page social-management-page" data-decoration-theme={decorationTheme}>
      <section className="settings-panel employee-management-shell social-management-shell">
        <header className="settings-header">
          <div className="settings-header-left">
            <h2>好友与访客</h2>
            <span>管理好友关系、公司访问授权和个人名片。</span>
          </div>
          <div className="social-management-header-actions">
            <button type="button" className="ghost-button" onClick={() => runAction('logout', async () => { await logoutSocial(); setLoggedIn(false); })}>退出在线模式</button>
            <button type="button" className="ghost-button" onClick={closePanel}>返回办公室</button>
          </div>
        </header>
        <section className="team-panel social-management-workbench">
          <aside className="social-directory-pane">
            <div className="team-panel-header">
              <strong>好友通讯录</strong>
              <span>{friends.length} 位好友</span>
            </div>
            <nav className="social-directory-list" aria-label="好友与访客功能">
              {([
                ['friends', '好友', '添加与管理好友', friends.length],
                ['requests', '好友请求', '等待双方确认', incomingRequests.length],
                ['visitors', '我的访客', '管理公司访问权', grants.length],
                ['companies', '可访问的公司', '进入好友的公司', companies.length],
                ['card', '我的名片', '好友码与邀请链接', 0],
              ] as Array<[Tab, string, string, number]>).map(([id, label, description, count]) => (
                <button className={tab === id ? 'active' : ''} type="button" key={id} onClick={() => setTab(id)}>
                  <span className="social-directory-mark" aria-hidden="true">{label.slice(0, 1)}</span>
                  <strong>{label}</strong>
                  <small>{description}</small>
                  {count > 0 && <em>{count}</em>}
                </button>
              ))}
            </nav>
            <div className="social-directory-profile">
              <span className="social-avatar">{profile?.display_name.slice(0, 1)}</span>
              <div><strong>{profile?.display_name}</strong><small>{profile?.friend_code}</small></div>
            </div>
          </aside>
          <section className="social-management-content">
            <div className="social-content">
          {tab === 'friends' && (
            <section>
              <div className="social-section-heading"><div><h2>好友</h2><p>好友关系双向确认；访问哪家公司由公司主人另行授权。</p></div></div>
              <form className="friend-code-form" onSubmit={(event) => { event.preventDefault(); runAction('friend-code', async () => { await sendFriendRequest(friendCode); setFriendCode(''); }); }}>
                <input value={friendCode} onChange={(event) => setFriendCode(event.target.value.toUpperCase())} placeholder="输入 10 位好友码" maxLength={12} required />
                <button className="social-primary" disabled={busy === 'friend-code'}>{busy === 'friend-code' ? '发送中…' : '发送好友请求'}</button>
              </form>
              <div className="social-list">
                {friends.map((friend) => <div className="social-list-row" key={friend.profile.user_id}><div className="social-avatar">{friend.profile.display_name.slice(0, 1)}</div><div><strong>{friend.profile.display_name}</strong><small>{friend.profile.email}</small></div><button type="button" className="social-danger-link" onClick={() => runAction(`remove-${friend.profile.user_id}`, () => removeFriend(friend.profile.user_id))}>删除好友</button></div>)}
                {!friends.length && <div className="social-empty">还没有好友，可以通过好友码、邀请链接或名片二维码添加。</div>}
              </div>
            </section>
          )}
          {tab === 'requests' && (
            <section>
              <div className="social-section-heading"><div><h2>好友请求</h2><p>接受后双方成为好友，但不会自动获得公司访问权。</p></div></div>
              <div className="social-list">
                {incomingRequests.map((request) => <div className="social-list-row" key={request.id}><div className="social-avatar">{request.profile.display_name.slice(0, 1)}</div><div><strong>{request.profile.display_name}</strong><small>请求添加你为好友</small></div><div className="social-row-actions"><button type="button" onClick={() => runAction(request.id, () => resolveFriendRequest(request.id, 'reject'))}>拒绝</button><button className="social-primary compact" type="button" onClick={() => runAction(request.id, () => resolveFriendRequest(request.id, 'accept'))}>接受</button></div></div>)}
                {outgoingRequests.map((request) => <div className="social-list-row muted" key={request.id}><div className="social-avatar">{request.profile.display_name.slice(0, 1)}</div><div><strong>{request.profile.display_name}</strong><small>等待对方接受</small></div></div>)}
                {!requests.length && <div className="social-empty">没有待处理的好友请求。</div>}
              </div>
            </section>
          )}
          {tab === 'visitors' && (
            <section>
              <div className="social-section-heading"><div><h2>我的访客</h2><p>授权范围固定为整家公司，不支持指定员工或团队。</p></div></div>
              {!companyId && <div className="social-warning">当前公司尚未绑定云端节点。请先在公司设置中完成手机二维码连接。</div>}
              {companyId && (
                <>
                  <div className="social-claim-company">
                    <div><strong>当前公司</strong><small>{companyId}</small></div>
                    <div className="social-row-actions">
                      <button type="button" onClick={() => runAction('reception', async () => {
                        await setVisitorReception(companyId, !receptionAccepting);
                        setReceptionAccepting(!receptionAccepting);
                        if (receptionAccepting) setPresentVisitors({});
                      })}>{receptionAccepting ? '暂停接待' : '恢复接待'}</button>
                    </div>
                  </div>
                  <div className="social-list">
                    {grants.map((grant) => <div className="social-list-row" key={grant.visitor.user_id}><div className={`social-avatar ${presentVisitors[grant.visitor.user_id] ? 'present' : ''}`}>{grant.visitor.display_name.slice(0, 1)}</div><div><strong>{grant.visitor.display_name}</strong><small>{accessLabels[grant.access_level]} · {presentVisitors[grant.visitor.user_id] ? '正在公司内' : '未在公司内'}</small></div><select value={grant.access_level} onChange={(event) => setPendingGrant({ friend: { profile: grant.visitor, created_at: grant.updated_at }, level: event.target.value as VisitorAccessLevel })}><option value="view">只看</option><option value="message">能发消息</option><option value="full">完全权限</option></select><button type="button" className="social-danger-link" onClick={() => runAction(`revoke-${grant.visitor.user_id}`, () => revokeVisitorGrant(companyId, grant.visitor.user_id))}>踢出并撤权</button></div>)}
                  </div>
                  <h3 className="social-subheading">给好友授权</h3>
                  <div className="social-list">
                    {friends.filter((friend) => !grants.some((grant) => grant.visitor.user_id === friend.profile.user_id)).map((friend) => <div className="social-list-row" key={friend.profile.user_id}><div className="social-avatar">{friend.profile.display_name.slice(0, 1)}</div><div><strong>{friend.profile.display_name}</strong><small>尚未获得访问权</small></div><div className="social-row-actions">{(['view', 'message', 'full'] as VisitorAccessLevel[]).map((level) => <button type="button" key={level} onClick={() => setPendingGrant({ friend, level })}>{accessLabels[level]}</button>)}</div></div>)}
                  </div>
                </>
              )}
            </section>
          )}
          {tab === 'companies' && (
            <section>
              <div className="social-section-heading"><div><h2>可访问的公司</h2><p>公司内容保存在主人电脑；主人离线时只显示“公司离线”。</p></div></div>
              <div className="social-company-grid">
                {companies.map((company) => <button type="button" key={company.company_id} disabled={!company.node_online || !company.reception_open || busy === `company-${company.company_id}`} onClick={() => openCompany(company)}><span className={`company-online-dot ${company.node_online && company.reception_open ? 'online' : ''}`} /><strong>{company.company_name}</strong><small>{accessLabels[company.access_level]} · {!company.node_online ? '公司离线' : company.reception_open ? '进入公司' : '暂停接待'}</small></button>)}
                {!companies.length && <div className="social-empty">好友还没有向你开放公司访问权。</div>}
              </div>
            </section>
          )}
          {tab === 'card' && (
            <section className="social-card-section">
              <div className="social-business-card"><span>MY COMPANY · CHAIRMAN</span><div className="social-avatar large">{profile?.display_name.slice(0, 1)}</div><h2>{profile?.display_name}</h2><p>{profile?.email}</p><strong>{profile?.friend_code}</strong><small>好友码</small></div>
              <div className="social-card-actions"><h2>分享名片</h2><p>好友确认后仍需由你单独授权公司访问权限。</p><button className="social-primary" type="button" onClick={() => navigator.clipboard.writeText(`${location.origin}/#/friends/add?code=${profile?.friend_code || ''}`).catch(report)}>复制邀请链接</button><img className="social-card-qr" src="/api/social/card-qr" alt="好友码二维码" /><small>扫码后发起好友请求，不会自动获得公司访问权。</small></div>
            </section>
          )}
            </div>
          </section>
        </section>
      </section>
      {pendingGrant && (
        <div className="social-risk-backdrop">
          <section className="social-risk-dialog" role="alertdialog" aria-modal="true">
            <header><span>授权确认</span><h2>给 {pendingGrant.friend.profile.display_name}「{accessLabels[pendingGrant.level]}」权限？</h2></header>
            <div className="social-risk-copy">
              <strong>对方将能查看整家公司全部内容</strong>
              <p>包括全部团队、员工、聊天、Tool Call、Tool Result、Reasoning、Run、工作区路径和内部事件。</p>
              {pendingGrant.level !== 'view' && <p>对方还可以向任意员工或群聊发送消息；{pendingGrant.level === 'full' ? '员工工具以完全权限执行，不需要逐次审批。' : '需要审批的工具仍只能由你批准。'}</p>}
              <p className="danger">撤权只能阻止后续访问，无法收回对方已经查看的数据。</p>
            </div>
            <footer><button type="button" onClick={() => setPendingGrant(null)}>取消</button><button className="social-danger-button" type="button" onClick={() => runAction('save-grant', async () => { await saveVisitorGrant(companyId, pendingGrant.friend.profile.user_id, pendingGrant.level); setPendingGrant(null); })}>确认开放整家公司</button></footer>
          </section>
        </div>
      )}
    </main>
  );
}
