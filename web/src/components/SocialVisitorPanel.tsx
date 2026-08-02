import { useCallback, useEffect, useMemo, useState, type FormEvent, type KeyboardEvent } from 'react';
import {
  createVisitorInvitation,
  loadCloudCompanyId,
  loadFriendMessages,
  loadFriendRequests,
  loadFriends,
  loadSocialProfile,
  loadVisitableCompanies,
  loadVisitorInvitations,
  loginSocial,
  logoutSocial,
  registerSocial,
  removeFriend,
  resolveFriendRequest,
  resolveVisitorInvitation,
  sendFriendMessage,
  sendFriendRequest,
  socialSession,
  type FriendMessage,
  type SocialFriend,
  type SocialFriendRequest,
  type SocialProfile,
  type VisitorGrant,
  type VisitorInvitation,
  type VisitorAccessLevel,
} from '../api/socialClient';
import { friendComposerShortcutAction } from '../utils/keyboardShortcuts';
import { VisitorCompanyPanel } from './VisitorCompanyPanel';

type Props = {
  chairmanAppearance: string;
  decorationTheme?: string;
  onClose: () => void;
  onError: (message: string) => void;
};

type UtilityView = 'chat' | 'add' | 'requests' | 'more';

function friendlyError(caught: unknown) {
  return (caught instanceof Error ? caught.message : String(caught || '操作失败')).replace(/^Error:\s*/i, '');
}

function invitedFriendCode() {
  const query = window.location.hash.split('?')[1] || '';
  return new URLSearchParams(query).get('code')?.trim().toUpperCase() || '';
}

function profileAvatar(profile?: SocialProfile | null) {
  const appearance = profile?.chairman_appearance?.trim() || 'chairman-01';
  return `/assets/office-sprites/character-bases/${encodeURIComponent(appearance)}.png`;
}

function messageTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
}

export function SocialVisitorPanel({ chairmanAppearance, decorationTheme = 'classic', onClose, onError }: Props) {
  const [sessionLoading, setSessionLoading] = useState(true);
  const [loggedIn, setLoggedIn] = useState(false);
  const [authMode, setAuthMode] = useState<'login' | 'register'>('login');
  const [authBusy, setAuthBusy] = useState(false);
  const [authForm, setAuthForm] = useState({ email: '', password: '', displayName: '' });
  const [profile, setProfile] = useState<SocialProfile | null>(null);
  const [friends, setFriends] = useState<SocialFriend[]>([]);
  const [requests, setRequests] = useState<SocialFriendRequest[]>([]);
  const [companies, setCompanies] = useState<VisitorGrant[]>([]);
  const [visitorInvitations, setVisitorInvitations] = useState<VisitorInvitation[]>([]);
  const [companyId, setCompanyId] = useState('');
  const [selectedFriendId, setSelectedFriendId] = useState('');
  const [messages, setMessages] = useState<FriendMessage[]>([]);
  const [view, setView] = useState<UtilityView>('chat');
  const [search, setSearch] = useState('');
  const [friendCode, setFriendCode] = useState(invitedFriendCode);
  const [draft, setDraft] = useState('');
  const [busy, setBusy] = useState('');
  const [unread, setUnread] = useState<Record<string, number>>({});
  const [pendingCompanyInvite, setPendingCompanyInvite] = useState(false);
  const [inviteAccess, setInviteAccess] = useState<VisitorAccessLevel>('message');
  const [friendCodeCopied, setFriendCodeCopied] = useState(false);
  const [visitingCompany, setVisitingCompany] = useState<VisitorGrant | null>(null);

  const report = useCallback((caught: unknown) => onError(friendlyError(caught)), [onError]);
  const selectedFriend = friends.find((friend) => friend.profile.user_id === selectedFriendId) || null;
  const incomingRequests = requests.filter((request) => request.direction === 'incoming');

  const refreshDirectory = useCallback(async () => {
    const [nextProfile, nextFriends, nextRequests, nextCompanies, nextCompanyId] = await Promise.all([
      loadSocialProfile(), loadFriends(), loadFriendRequests(), loadVisitableCompanies(), loadCloudCompanyId(),
    ]);
    setProfile(nextProfile);
    setFriends(nextFriends);
    setRequests(nextRequests);
    setCompanies(nextCompanies);
    setCompanyId(nextCompanyId);
    setSelectedFriendId((current) => current || nextFriends[0]?.profile.user_id || '');
  }, []);

  const refreshMessages = useCallback(async (friendUserId: string) => {
    if (!friendUserId) {
      setMessages([]);
      return;
    }
    setMessages(await loadFriendMessages(friendUserId));
  }, []);

  useEffect(() => {
    socialSession()
      .then(async (session) => {
        setLoggedIn(session.loggedIn);
        if (session.loggedIn) await refreshDirectory();
      })
      .catch(report)
      .finally(() => setSessionLoading(false));
  }, [refreshDirectory, report]);

  useEffect(() => {
    if (!loggedIn || !selectedFriendId) return;
    refreshMessages(selectedFriendId).catch(report);
    setUnread((current) => ({ ...current, [selectedFriendId]: 0 }));
  }, [loggedIn, refreshMessages, report, selectedFriendId]);

  useEffect(() => {
    if (!loggedIn) return;
    const source = new EventSource('/api/social/events');
    source.addEventListener('update', (event) => {
      try {
        const update = JSON.parse((event as MessageEvent<string>).data) as {
          type?: string;
          data?: { id?: string; user_id?: string; sender?: SocialProfile; friend_user_id?: string };
        };
        if (update.type === 'friend_message.incoming') {
          const senderId = update.data?.sender?.user_id || '';
          if (senderId === selectedFriendId) refreshMessages(senderId).catch(report);
          else if (senderId) setUnread((current) => ({ ...current, [senderId]: (current[senderId] || 0) + 1 }));
          return;
        }
        if (update.type === 'friend_message.delivered') {
          if (update.data?.friend_user_id === selectedFriendId) refreshMessages(selectedFriendId).catch(report);
          return;
        }
        if (update.type === 'friend_presence.changed') {
          const userId = update.data?.user_id;
          if (userId) {
            const online = Boolean((update.data as { online?: boolean }).online);
            setFriends((current) => current.map((friend) => friend.profile.user_id === userId ? { ...friend, online } : friend));
          }
          return;
        }
        if (update.type?.startsWith('friend')) refreshDirectory().catch(report);
        if (update.type?.startsWith('visitor_invitation')) loadVisitorInvitations().then(setVisitorInvitations).catch(report);
      } catch {
        // 单条事件无效时保持连接，后续事件仍可继续处理。
      }
    });
    return () => source.close();
  }, [loggedIn, refreshDirectory, refreshMessages, report, selectedFriendId]);

  useEffect(() => {
    if (!loggedIn || view !== 'more') return;
    loadVisitorInvitations().then(setVisitorInvitations).catch(report);
  }, [loggedIn, report, view]);

  const filteredFriends = useMemo(() => {
    const keyword = search.trim().toLowerCase();
    const sorted = [...friends].sort((left, right) => Number(right.online) - Number(left.online));
    if (!keyword) return sorted;
    return sorted.filter((friend) => `${friend.profile.display_name} ${friend.profile.email || ''}`.toLowerCase().includes(keyword));
  }, [friends, search]);

  async function submitAuth(event: FormEvent) {
    event.preventDefault();
    setAuthBusy(true);
    try {
      if (authMode === 'register') {
        await registerSocial({
          email: authForm.email, password: authForm.password, device_name: 'My Company 本机',
          display_name: authForm.displayName, chairman_appearance: chairmanAppearance,
        });
      } else {
        await loginSocial({ email: authForm.email, password: authForm.password, device_name: 'My Company 本机' });
      }
      setLoggedIn(true);
      await refreshDirectory();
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
      await refreshDirectory();
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
    }
  }

  async function resolveCompanyInvitation(invitationId: string, action: 'accept' | 'reject') {
    const actionKey = `${action}-${invitationId}`;
    setBusy(actionKey);
    try {
      const grant = await resolveVisitorInvitation(invitationId, action);
      setVisitorInvitations((current) => current.filter((invitation) => invitation.id !== invitationId));
      const [nextInvitations] = await Promise.all([
        loadVisitorInvitations(),
        refreshDirectory(),
      ]);
      setVisitorInvitations(nextInvitations);
      if (grant) setVisitingCompany(grant);
    } catch (caught) {
      loadVisitorInvitations().then(setVisitorInvitations).catch(() => undefined);
      report(caught);
    } finally {
      setBusy('');
    }
  }

  async function submitMessage(event: FormEvent) {
    event.preventDefault();
    if (!selectedFriend || !selectedFriend.online || !draft.trim() || busy === 'message') return;
    const id = crypto.randomUUID();
    const content = draft.trim();
    const now = new Date().toISOString();
    setMessages((current) => [...current, {
      id, friend_user_id: selectedFriend.profile.user_id, direction: 'outgoing', content,
      status: 'sending', created_at: now, updated_at: now,
    }]);
    setDraft('');
    setBusy('message');
    try {
      await sendFriendMessage(selectedFriend.profile.user_id, id, content);
    } catch (caught) {
      report(caught);
    } finally {
      await refreshMessages(selectedFriend.profile.user_id).catch(() => undefined);
      setBusy('');
    }
  }

  function handleComposerKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    event.stopPropagation();
    const isComposing = event.nativeEvent.isComposing || event.nativeEvent.keyCode === 229;
    if (friendComposerShortcutAction({ key: event.key, shiftKey: event.shiftKey, isComposing }) !== 'send') return;
    event.preventDefault();
    event.currentTarget.form?.requestSubmit();
  }

  async function retryMessage(message: FriendMessage) {
    if (!selectedFriend?.online) return;
    setBusy(`retry-${message.id}`);
    try {
      await sendFriendMessage(selectedFriend.profile.user_id, message.id, message.content);
    } catch (caught) {
      report(caught);
    } finally {
      await refreshMessages(selectedFriend.profile.user_id).catch(() => undefined);
      setBusy('');
    }
  }

  async function copyFriendCode() {
    const code = profile?.friend_code?.trim();
    if (!code) return;
    try {
      await navigator.clipboard.writeText(code);
      setFriendCodeCopied(true);
      window.setTimeout(() => setFriendCodeCopied(false), 1600);
    } catch (caught) {
      report(caught);
    }
  }

  if (sessionLoading) {
    return (
      <main className="settings-page social-management-page" data-decoration-theme={decorationTheme}>
        <section className="settings-panel social-management-shell social-loading-shell">
          <header className="settings-header"><div className="settings-header-left"><strong>好友通讯</strong><span>本机消息 · 在线投递</span></div><button type="button" onClick={onClose}>返回办公室</button></header>
          <div className="social-compact-loading"><img src="/assets/ui-icons/pixel-office-actions/friends-visitors.png" alt="" /><strong>正在连接好友通讯…</strong><span>聊天记录仍保存在这台电脑上</span></div>
        </section>
      </main>
    );
  }

  if (!loggedIn) {
    return (
      <div className="social-panel-backdrop">
        <section className="social-auth-panel" aria-label="登录在线好友">
          <button className="social-close" type="button" onClick={onClose} aria-label="关闭">×</button>
          <div className="social-auth-copy"><span>好友通讯</span><h1>只在彼此在线时聊天</h1><p>聊天正文保存在双方本机，不在云端保存，也不会离线排队。</p><ul><li>好友关系需要双方确认</li><li>接收方落盘后才显示已送达</li><li>公司访问邀请与好友关系分开</li></ul></div>
          <form className="social-auth-form" onSubmit={submitAuth}>
            <div className="social-auth-switch"><button type="button" className={authMode === 'login' ? 'active' : ''} onClick={() => setAuthMode('login')}>登录</button><button type="button" className={authMode === 'register' ? 'active' : ''} onClick={() => setAuthMode('register')}>注册</button></div>
            {authMode === 'register' && <label><span>公开昵称</span><input required maxLength={80} value={authForm.displayName} onChange={(event) => setAuthForm({ ...authForm, displayName: event.target.value })} /></label>}
            <label><span>邮箱</span><input required type="email" value={authForm.email} onChange={(event) => setAuthForm({ ...authForm, email: event.target.value })} /></label>
            <label><span>密码</span><input required type="password" minLength={8} value={authForm.password} onChange={(event) => setAuthForm({ ...authForm, password: event.target.value })} /></label>
            <button className="social-primary" disabled={authBusy}>{authBusy ? '请稍候…' : authMode === 'login' ? '进入好友通讯' : '创建在线账号'}</button>
          </form>
        </section>
      </div>
    );
  }

  if (visitingCompany) {
    return <VisitorCompanyPanel grant={visitingCompany} sourceCompanyId={companyId} visitorProfile={profile!} decorationTheme={decorationTheme} onBack={() => setVisitingCompany(null)} onError={onError} />;
  }

  return (
    <main className="settings-page social-management-page" data-decoration-theme={decorationTheme}>
      <section className="settings-panel social-management-shell">
        <header className="settings-header social-workbench-header">
          <div className="settings-header-left"><img className="friend-header-icon" src="/assets/ui-icons/pixel-office-actions/friends-visitors.png" alt="" /><div><strong>好友通讯</strong><span>搜索好友、聊天和邀请访问公司</span></div></div>
          <div className="settings-header-right"><button type="button" onClick={onClose}>返回办公室</button></div>
        </header>

        <div className="friend-workbench">
          <aside className="friend-sidebar">
            <div className="friend-sidebar-title"><img src="/assets/ui-icons/pixel-office-actions/friends-visitors.png" alt="" /><div><strong>好友列表</strong><span>{friends.filter((friend) => friend.online).length} 位在线 · {friends.length} 位好友</span></div></div>
            <label className="friend-search"><span className="visually-hidden">搜索好友</span><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder="搜索好友" /></label>
            <div className="friend-quick-actions">
              <button type="button" className={view === 'add' ? 'active' : ''} onClick={() => setView('add')}>添加好友</button>
              <button type="button" className={view === 'requests' ? 'active' : ''} onClick={() => setView('requests')}>好友请求{incomingRequests.length > 0 && <em>{incomingRequests.length}</em>}</button>
            </div>
            <div className="friend-list" aria-label="好友列表">
              {filteredFriends.map((friend) => (
                <button type="button" key={friend.profile.user_id} className={view === 'chat' && selectedFriendId === friend.profile.user_id ? 'active' : ''} onClick={() => { setSelectedFriendId(friend.profile.user_id); setView('chat'); }}>
                  <span className="friend-avatar"><img src={profileAvatar(friend.profile)} alt="" /><i className={friend.online ? 'online' : ''} /></span>
                  <span><strong>{friend.profile.display_name}</strong><small>{friend.online ? '在线 · 可以聊天' : '离线'}</small></span>
                  {(unread[friend.profile.user_id] || 0) > 0 && <em>{unread[friend.profile.user_id]}</em>}
                </button>
              ))}
              {!filteredFriends.length && <p className="friend-list-empty">{friends.length ? '没有匹配的好友' : '还没有好友，先添加一位吧'}</p>}
            </div>
            <button type="button" className={`friend-more ${view === 'more' ? 'active' : ''}`} onClick={() => setView('more')}>更多 · 访客与名片</button>
            <div className="friend-self">
              <span className="friend-avatar"><img src={profileAvatar(profile)} alt="" /><i className="online" /></span>
              <span className="friend-self-profile"><strong>{profile?.display_name}</strong><button type="button" className="friend-code-copy" onClick={copyFriendCode} aria-label={`复制好友码 ${profile?.friend_code || ''}`}><code>{profile?.friend_code}</code><em>{friendCodeCopied ? '已复制' : '复制'}</em></button></span>
              <button type="button" className="friend-logout" disabled={busy === 'logout'} onClick={() => runAction('logout', async () => { await logoutSocial(); setLoggedIn(false); })}>{busy === 'logout' ? '退出中…' : '退出登录'}</button>
            </div>
          </aside>

          <section className="friend-main">
            {view === 'chat' && selectedFriend && (
              <><header className="friend-chat-header"><span className="friend-avatar large"><img src={profileAvatar(selectedFriend.profile)} alt="" /><i className={selectedFriend.online ? 'online' : ''} /></span><div><h2>{selectedFriend.profile.display_name}</h2><p>{selectedFriend.online ? '在线 · 消息落盘后显示已送达' : '离线 · 当前不能发送消息'}</p></div><div className="friend-chat-actions">{companyId && <button type="button" onClick={() => setPendingCompanyInvite(true)}>邀请访问公司</button>}<button type="button" className="danger" onClick={() => runAction(`remove-${selectedFriend.profile.user_id}`, async () => { await removeFriend(selectedFriend.profile.user_id); setSelectedFriendId(''); })}>删除好友</button></div></header>
                <div className="friend-message-list">
                  {!messages.length && <div className="friend-chat-empty"><img src="/assets/ui-icons/pixel-office-actions/company-communication.png" alt="" /><strong>开始和 {selectedFriend.profile.display_name} 聊天</strong><span>消息只保存在你们各自的电脑上</span></div>}
                  {messages.map((message) => {
                    const outgoing = message.direction === 'outgoing';
                    const author = outgoing ? profile : selectedFriend.profile;
                    return (
                      <article key={message.id} className={`friend-message ${message.direction}`}>
                        <span className="friend-message-avatar"><img src={profileAvatar(author)} alt="" /></span>
                        <div className="friend-message-content">
                          <strong className="friend-message-author">{author?.display_name || (outgoing ? '我' : '好友')}</strong>
                          <div className="friend-message-bubble">{message.content}</div>
                          <footer><time>{messageTime(message.created_at)}</time>{outgoing && <span className={message.status}>{message.status === 'sending' ? '发送中' : message.status === 'delivered' ? '已送达' : '发送失败'}</span>}{message.status === 'failed' && <button type="button" disabled={!selectedFriend.online || busy === `retry-${message.id}`} onClick={() => retryMessage(message)}>重试</button>}</footer>
                        </div>
                      </article>
                    );
                  })}
                </div>
                <form className="friend-composer" onSubmit={submitMessage}><textarea value={draft} onChange={(event) => setDraft(event.target.value)} onKeyDown={handleComposerKeyDown} maxLength={4000} disabled={!selectedFriend.online} placeholder={selectedFriend.online ? `给 ${selectedFriend.profile.display_name} 发消息…` : '对方当前不在线'} /><div><span>{selectedFriend.online ? 'Enter 发送 · Shift+Enter 换行' : '好友上线后才能发送'}</span><button className="social-primary" disabled={!selectedFriend.online || !draft.trim() || busy === 'message'}>{busy === 'message' ? '发送中…' : '发送'}</button></div></form></>
            )}
            {view === 'chat' && !selectedFriend && <div className="friend-placeholder"><img src="/assets/ui-icons/pixel-office-actions/friends-visitors.png" alt="" /><h2>选择一位好友开始聊天</h2><p>对方在线时才可以发送消息。</p></div>}
            {view === 'add' && <section className="friend-utility"><span>添加好友</span><h2>用好友码找到对方</h2><p>好友关系需要对方确认，不会自动获得任何公司访问权限。</p><form onSubmit={(event) => { event.preventDefault(); runAction('friend-code', async () => { await sendFriendRequest(friendCode); setFriendCode(''); setView('requests'); }); }}><input value={friendCode} onChange={(event) => setFriendCode(event.target.value.toUpperCase())} maxLength={12} placeholder="输入 10 位好友码" required /><button className="social-primary" disabled={busy === 'friend-code'}>发送好友请求</button></form><button type="button" className="friend-copy-invite" onClick={() => navigator.clipboard.writeText(`${location.origin}/#/friends/add?code=${profile?.friend_code || ''}`).catch(report)}>复制我的邀请链接</button></section>}
            {view === 'requests' && <section className="friend-utility"><span>好友请求</span><h2>等待双方确认</h2><p>接受后可以在彼此在线时聊天。</p><div className="friend-request-list">{requests.map((request) => <article key={request.id}><span className="friend-avatar"><img src={profileAvatar(request.profile)} alt="" /></span><div><strong>{request.profile.display_name}</strong><small>{request.direction === 'incoming' ? '想添加你为好友' : '等待对方确认'}</small></div>{request.direction === 'incoming' && <footer><button type="button" onClick={() => runAction(request.id, () => resolveFriendRequest(request.id, 'reject'))}>拒绝</button><button className="social-primary compact" type="button" onClick={() => runAction(request.id, () => resolveFriendRequest(request.id, 'accept'))}>接受</button></footer>}</article>)}{!requests.length && <div className="social-empty">没有待处理的好友请求。</div>}</div></section>}
            {view === 'more' && <section className="friend-utility friend-more-page"><span>更多</span><h2>访客、公司与名片</h2><p>好友关系和公司访问权限彼此独立；只有接受邀请后才会创建访问授权。</p><div className="friend-more-grid"><article><strong>我的名片</strong><img src="/api/social/card-qr" alt="好友码二维码" /><small>好友码 {profile?.friend_code}</small></article><article><strong>公司访问邀请</strong>{visitorInvitations.map((invitation) => { const resolving = busy === `accept-${invitation.id}` || busy === `reject-${invitation.id}`; return <div className="visitor-invitation-row" key={invitation.id}><p>{invitation.company_name}<small>{invitation.inviter.display_name} 邀请你</small></p><footer><button type="button" disabled={resolving} onClick={() => resolveCompanyInvitation(invitation.id, 'reject')}>拒绝</button><button type="button" disabled={resolving} onClick={() => resolveCompanyInvitation(invitation.id, 'accept')}>{busy === `accept-${invitation.id}` ? '接受中…' : '接受'}</button></footer></div>; })}{!visitorInvitations.length && <small>没有待处理的公司邀请</small>}</article><article><strong>可访问的公司</strong>{companies.map((company) => <div className="visitable-company-row" key={company.company_id}><div><strong>{company.company_name}</strong><small>{company.node_online ? '公司在线' : '公司离线'}</small></div><button type="button" disabled={!company.node_online || !company.reception_open} onClick={() => setVisitingCompany(company)}>{!company.reception_open ? '暂停接待' : company.node_online ? '进入公司' : '暂不可用'}</button></div>)}{!companies.length && <small>还没有公司访问权限</small>}</article><article><strong>隐私说明</strong><p>好友消息正文不上传云端数据库。</p><p>换设备或重装后不会自动恢复历史。</p></article></div></section>}
          </section>
        </div>
        {pendingCompanyInvite && selectedFriend && <div className="friend-invite-backdrop"><section className="friend-invite-dialog" role="dialog" aria-modal="true"><span>公司访问邀请</span><h2>邀请 {selectedFriend.profile.display_name} 访问当前公司？</h2><p>对方接受后才会创建授权。好友关系本身不会开放公司内容。</p><label><span>访问权限</span><select value={inviteAccess} onChange={(event) => setInviteAccess(event.target.value as VisitorAccessLevel)}><option value="view">只看</option><option value="message">可发消息</option><option value="full">完全权限</option></select></label><footer><button type="button" onClick={() => setPendingCompanyInvite(false)}>取消</button><button className="social-primary" type="button" onClick={() => runAction('company-invite', async () => { await createVisitorInvitation(companyId, selectedFriend.profile.user_id, inviteAccess); setPendingCompanyInvite(false); })}>发送邀请</button></footer></section></div>}
      </section>
    </main>
  );
}
