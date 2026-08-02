import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import {
  findFriendCandidate,
  loadFriendMessages,
  loadFriendRequests,
  loadFriends,
  loadSocialProfile,
  loginSocial,
  logoutSocial,
  registerSocial,
  removeFriend,
  resolveFriendRequest,
  sendFriendMessage,
  sendFriendRequest,
  socialSession,
  type FriendMessage,
  type SocialFriend,
  type SocialFriendCandidate,
  type SocialFriendRequest,
  type SocialProfile,
} from '../api/socialClient';
import { friendComposerShortcutAction } from '../utils/keyboardShortcuts';

type Props = {
  chairmanAppearance: string;
  decorationTheme?: string;
  unreadByFriend: Record<string, number>;
  onAccountChange: (userId: string) => void;
  onActiveFriendChange: (userId: string) => void;
  onConversationRead: (userId: string) => void;
  onClose: () => void;
  onError: (message: string) => void;
};

type UtilityView = 'chat' | 'add' | 'requests';

function friendlyError(caught: unknown) {
  return (caught instanceof Error ? caught.message : String(caught || '操作失败')).replace(/^Error:\s*/i, '');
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

function candidateStatus(candidate: SocialFriendCandidate) {
  switch (candidate.relationship) {
    case 'self': return '这是你自己的账号';
    case 'friend': return '已经是你的好友';
    case 'outgoing_pending': return '好友请求已发送，等待对方确认';
    case 'incoming_pending': return '对方已向你发送好友请求';
    default: return '可以发送好友请求';
  }
}

export function FriendsPanel({
  chairmanAppearance,
  decorationTheme = 'classic',
  unreadByFriend,
  onAccountChange,
  onActiveFriendChange,
  onConversationRead,
  onClose,
  onError,
}: Props) {
  const [sessionLoading, setSessionLoading] = useState(true);
  const [loggedIn, setLoggedIn] = useState(false);
  const [authMode, setAuthMode] = useState<'login' | 'register'>('login');
  const [authBusy, setAuthBusy] = useState(false);
  const [authForm, setAuthForm] = useState({ email: '', password: '', displayName: '' });
  const [profile, setProfile] = useState<SocialProfile | null>(null);
  const [friends, setFriends] = useState<SocialFriend[]>([]);
  const [requests, setRequests] = useState<SocialFriendRequest[]>([]);
  const [selectedFriendId, setSelectedFriendId] = useState('');
  const [messages, setMessages] = useState<FriendMessage[]>([]);
  const [view, setView] = useState<UtilityView>('chat');
  const [search, setSearch] = useState('');
  const [candidateEmail, setCandidateEmail] = useState('');
  const [candidate, setCandidate] = useState<SocialFriendCandidate | null>(null);
  const [draft, setDraft] = useState('');
  const [busy, setBusy] = useState('');
  const [emailCopied, setEmailCopied] = useState(false);
  const [friendToRemove, setFriendToRemove] = useState<SocialFriend | null>(null);
  const removeCancelRef = useRef<HTMLButtonElement>(null);

  const report = useCallback((caught: unknown) => onError(friendlyError(caught)), [onError]);
  const selectedFriend = friends.find((friend) => friend.profile.user_id === selectedFriendId) || null;
  const incomingRequests = requests.filter((request) => request.direction === 'incoming');

  const refreshDirectory = useCallback(async () => {
    const [nextProfile, nextFriends, nextRequests] = await Promise.all([
      loadSocialProfile(), loadFriends(), loadFriendRequests(),
    ]);
    setProfile(nextProfile);
    setFriends(nextFriends);
    setRequests(nextRequests);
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
    onConversationRead(selectedFriendId);
  }, [loggedIn, onConversationRead, refreshMessages, report, selectedFriendId]);

  useEffect(() => {
    if (sessionLoading) return;
    if (!loggedIn) {
      onAccountChange('');
      return;
    }
    if (profile?.user_id) {
      onAccountChange(profile.user_id);
    }
  }, [loggedIn, onAccountChange, profile?.user_id, sessionLoading]);

  useEffect(() => {
    onActiveFriendChange(view === 'chat' ? selectedFriendId : '');
    return () => onActiveFriendChange('');
  }, [onActiveFriendChange, selectedFriendId, view]);

  useEffect(() => {
    if (!friendToRemove) return;
    const trigger = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const focusTimer = window.setTimeout(() => removeCancelRef.current?.focus(), 0);
    return () => {
      window.clearTimeout(focusTimer);
      trigger?.focus();
    };
  }, [friendToRemove]);

  useEffect(() => {
    if (!loggedIn) return;
    const source = new EventSource('/api/social/events');
    source.addEventListener('update', (event) => {
      try {
        const update = JSON.parse((event as MessageEvent<string>).data) as {
          type?: string;
          data?: { user_id?: string; sender?: SocialProfile; friend_user_id?: string; online?: boolean };
        };
        if (update.type === 'friend_message.incoming') {
          const senderId = update.data?.sender?.user_id || '';
          if (senderId === selectedFriendId) refreshMessages(senderId).catch(report);
          return;
        }
        if (update.type === 'friend_message.delivered') {
          if (update.data?.friend_user_id === selectedFriendId) refreshMessages(selectedFriendId).catch(report);
          return;
        }
        if (update.type === 'friend_presence.changed') {
          const userId = update.data?.user_id;
          if (userId) setFriends((current) => current.map((friend) => friend.profile.user_id === userId ? { ...friend, online: Boolean(update.data?.online) } : friend));
          return;
        }
        if (update.type?.startsWith('friend')) refreshDirectory().catch(report);
      } catch {
        // 单条事件无效时保持连接，后续事件仍可继续处理。
      }
    });
    return () => source.close();
  }, [loggedIn, refreshDirectory, refreshMessages, report, selectedFriendId]);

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

  async function searchCandidate(event: FormEvent) {
    event.preventDefault();
    setBusy('candidate-search');
    setCandidate(null);
    try {
      setCandidate(await findFriendCandidate(candidateEmail));
    } catch (caught) {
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

  async function confirmRemoveFriend() {
    if (!friendToRemove) return;
    const friendUserId = friendToRemove.profile.user_id;
    const actionKey = `remove-${friendUserId}`;
    if (busy === actionKey) return;
    setBusy(actionKey);
    try {
      await removeFriend(friendUserId);
      setFriendToRemove(null);
      setSelectedFriendId('');
      await refreshDirectory();
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
    }
  }

  async function copyEmail() {
    if (!profile?.email) return;
    try {
      await navigator.clipboard.writeText(profile.email);
      setEmailCopied(true);
      window.setTimeout(() => setEmailCopied(false), 1600);
    } catch (caught) {
      report(caught);
    }
  }

  if (sessionLoading) {
    return <main className="settings-page social-management-page" data-decoration-theme={decorationTheme}><section className="settings-panel social-management-shell social-loading-shell"><header className="settings-header"><div className="settings-header-left"><strong>好友通讯</strong><span>本机消息 · 在线投递</span></div><button type="button" onClick={onClose}>返回办公室</button></header><div className="social-compact-loading"><img src="/assets/ui-icons/pixel-office-actions/friends-visitors.png" alt="" /><strong>正在连接好友通讯…</strong><span>聊天记录仍保存在这台电脑上</span></div></section></main>;
  }

  if (!loggedIn) {
    return <div className="social-panel-backdrop"><section className="social-auth-panel" aria-label="登录在线好友"><button className="social-close" type="button" onClick={onClose} aria-label="关闭">×</button><div className="social-auth-copy"><span>好友通讯</span><h1>只在彼此在线时聊天</h1><p>聊天正文保存在双方本机，不在云端保存，也不会离线排队。</p><ul><li>通过完整邮箱查找好友</li><li>好友关系需要双方确认</li><li>接收方落盘后才显示已送达</li></ul></div><form className="social-auth-form" onSubmit={submitAuth}><div className="social-auth-switch"><button type="button" className={authMode === 'login' ? 'active' : ''} onClick={() => setAuthMode('login')}>登录</button><button type="button" className={authMode === 'register' ? 'active' : ''} onClick={() => setAuthMode('register')}>注册</button></div>{authMode === 'register' && <label><span>公开昵称</span><input required maxLength={80} value={authForm.displayName} onChange={(event) => setAuthForm({ ...authForm, displayName: event.target.value })} /></label>}<label><span>邮箱</span><input required type="email" value={authForm.email} onChange={(event) => setAuthForm({ ...authForm, email: event.target.value })} /></label><label><span>密码</span><input required type="password" minLength={8} value={authForm.password} onChange={(event) => setAuthForm({ ...authForm, password: event.target.value })} /></label><button className="social-primary" disabled={authBusy}>{authBusy ? '请稍候…' : authMode === 'login' ? '进入好友通讯' : '创建在线账号'}</button></form></section></div>;
  }

  return (
    <main className="settings-page social-management-page" data-decoration-theme={decorationTheme}>
      <section className="settings-panel social-management-shell">
        <header className="settings-header social-workbench-header"><div className="settings-header-left"><img className="friend-header-icon" src="/assets/ui-icons/pixel-office-actions/friends-visitors.png" alt="" /><div><strong>好友通讯</strong><span>添加好友 · 仅在线聊天</span></div></div><div className="settings-header-right"><button type="button" onClick={onClose}>返回办公室</button></div></header>
        <div className="friend-workbench">
          <aside className="friend-sidebar">
            <div className="friend-sidebar-title"><img src="/assets/ui-icons/pixel-office-actions/friends-visitors.png" alt="" /><div><strong>好友列表</strong><span>{friends.filter((friend) => friend.online).length} 位在线 · {friends.length} 位好友</span></div></div>
            <label className="friend-search"><span className="visually-hidden">筛选好友</span><input value={search} onChange={(event) => setSearch(event.target.value)} placeholder="筛选好友" /></label>
            <div className="friend-quick-actions"><button type="button" className={view === 'add' ? 'active' : ''} onClick={() => setView('add')}>添加好友</button><button type="button" className={view === 'requests' ? 'active' : ''} onClick={() => setView('requests')}>好友请求{incomingRequests.length > 0 && <em>{incomingRequests.length}</em>}</button></div>
            <div className="friend-list" aria-label="好友列表">
              {filteredFriends.map((friend) => <button type="button" key={friend.profile.user_id} className={view === 'chat' && selectedFriendId === friend.profile.user_id ? 'active' : ''} onClick={() => { setSelectedFriendId(friend.profile.user_id); setView('chat'); }}><span className="friend-avatar"><img src={profileAvatar(friend.profile)} alt="" /><i className={friend.online ? 'online' : ''} /></span><span><strong>{friend.profile.display_name}</strong><small>{friend.online ? '在线 · 可以聊天' : '离线'}</small></span>{(unreadByFriend[friend.profile.user_id] || 0) > 0 && <em>{unreadByFriend[friend.profile.user_id]}</em>}</button>)}
              {!filteredFriends.length && <p className="friend-list-empty">{friends.length ? '没有匹配的好友' : '还没有好友，先添加一位吧'}</p>}
            </div>
            <div className="friend-self"><span className="friend-avatar"><img src={profileAvatar(profile)} alt="" /><i className="online" /></span><span className="friend-self-profile"><strong>{profile?.display_name}</strong><button type="button" className="friend-email-copy" onClick={copyEmail} title="复制登录邮箱"><span>{profile?.email}</span><em>{emailCopied ? '已复制' : '复制'}</em></button></span><button type="button" className="friend-logout" disabled={busy === 'logout'} onClick={() => runAction('logout', async () => { await logoutSocial(); setLoggedIn(false); })}>{busy === 'logout' ? '退出中…' : '退出登录'}</button></div>
          </aside>
          <section className="friend-main">
            {view === 'chat' && selectedFriend && <><header className="friend-chat-header"><span className="friend-avatar large"><img src={profileAvatar(selectedFriend.profile)} alt="" /><i className={selectedFriend.online ? 'online' : ''} /></span><div><h2>{selectedFriend.profile.display_name}</h2><p>{selectedFriend.online ? '在线 · 消息落盘后显示已送达' : '离线 · 当前不能发送消息'}</p></div><div className="friend-chat-actions"><button type="button" className="danger" onClick={() => setFriendToRemove(selectedFriend)}>删除好友</button></div></header><div className="friend-message-list">{!messages.length && <div className="friend-chat-empty"><img src="/assets/ui-icons/pixel-office-actions/company-communication.png" alt="" /><strong>开始和 {selectedFriend.profile.display_name} 聊天</strong><span>消息只保存在你们各自的电脑上</span></div>}{messages.map((message) => { const outgoing = message.direction === 'outgoing'; const author = outgoing ? profile : selectedFriend.profile; return <article key={message.id} className={`friend-message ${message.direction}`}><span className="friend-message-avatar"><img src={profileAvatar(author)} alt="" /></span><div className="friend-message-content"><strong className="friend-message-author">{author?.display_name || (outgoing ? '我' : '好友')}</strong><div className="friend-message-bubble">{message.content}</div><footer><time>{messageTime(message.created_at)}</time>{outgoing && <span className={message.status}>{message.status === 'sending' ? '发送中' : message.status === 'delivered' ? '已送达' : '发送失败'}</span>}{message.status === 'failed' && <button type="button" disabled={!selectedFriend.online || busy === `retry-${message.id}`} onClick={() => retryMessage(message)}>重试</button>}</footer></div></article>; })}</div><form className="friend-composer" onSubmit={submitMessage}><textarea value={draft} onChange={(event) => setDraft(event.target.value)} onKeyDown={handleComposerKeyDown} maxLength={4000} disabled={!selectedFriend.online} placeholder={selectedFriend.online ? `给 ${selectedFriend.profile.display_name} 发消息…` : '对方当前不在线'} /><div><span>{selectedFriend.online ? 'Enter 发送 · Shift+Enter 换行' : '好友上线后才能发送'}</span><button className="social-primary" disabled={!selectedFriend.online || !draft.trim() || busy === 'message'}>{busy === 'message' ? '发送中…' : '发送'}</button></div></form></>}
            {view === 'chat' && !selectedFriend && <div className="friend-placeholder"><img src="/assets/ui-icons/pixel-office-actions/friends-visitors.png" alt="" /><h2>选择一位好友开始聊天</h2><p>对方在线时才可以发送消息。</p></div>}
            {view === 'add' && <section className="friend-utility"><span>添加好友</span><h2>用完整邮箱查找对方</h2><p>为保护隐私，只支持精确匹配，不提供模糊搜索或通讯录推荐。</p><form onSubmit={searchCandidate}><input type="email" value={candidateEmail} onChange={(event) => { setCandidateEmail(event.target.value); setCandidate(null); }} placeholder="输入对方的完整登录邮箱" required /><button className="social-primary" disabled={busy === 'candidate-search'}>{busy === 'candidate-search' ? '查找中…' : '查找好友'}</button></form>{candidate && <article className="friend-candidate"><span className="friend-avatar large"><img src={profileAvatar(candidate.profile)} alt="" /></span><div><strong>{candidate.profile.display_name}</strong><small>{candidate.profile.email}</small><p>{candidateStatus(candidate)}</p></div>{candidate.relationship === 'none' && <button type="button" className="social-primary compact" disabled={busy === 'candidate-request'} onClick={() => runAction('candidate-request', async () => { await sendFriendRequest(candidate.profile.user_id); setCandidate({ ...candidate, relationship: 'outgoing_pending' }); })}>发送好友请求</button>}{candidate.relationship === 'incoming_pending' && <button type="button" onClick={() => setView('requests')}>去处理请求</button>}</article>}</section>}
            {view === 'requests' && <section className="friend-utility"><span>好友请求</span><h2>等待双方确认</h2><p>接受后可以在彼此在线时聊天。</p><div className="friend-request-list">{requests.map((request) => <article key={request.id}><span className="friend-avatar"><img src={profileAvatar(request.profile)} alt="" /></span><div><strong>{request.profile.display_name}</strong><small>{request.direction === 'incoming' ? '想添加你为好友' : '等待对方确认'}</small></div>{request.direction === 'incoming' && <footer><button type="button" onClick={() => runAction(request.id, () => resolveFriendRequest(request.id, 'reject'))}>拒绝</button><button className="social-primary compact" type="button" onClick={() => runAction(request.id, () => resolveFriendRequest(request.id, 'accept'))}>接受</button></footer>}</article>)}{!requests.length && <div className="social-empty">没有待处理的好友请求。</div>}</div></section>}
          </section>
        </div>
        {friendToRemove && (() => {
          const actionKey = `remove-${friendToRemove.profile.user_id}`;
          const removing = busy === actionKey;
          return <div className="friend-remove-backdrop" role="presentation" onMouseDown={(event) => {
            if (event.target === event.currentTarget && !removing) setFriendToRemove(null);
          }}>
            <section
              className="friend-remove-dialog"
              role="alertdialog"
              aria-modal="true"
              aria-labelledby="friend-remove-title"
              aria-describedby="friend-remove-description"
              onMouseDown={(event) => event.stopPropagation()}
              onKeyDown={(event) => {
                if (event.key === 'Escape' && !removing) {
                  event.stopPropagation();
                  setFriendToRemove(null);
                }
              }}
            >
              <header>
                <h2 id="friend-remove-title">删除好友</h2>
                <button type="button" aria-label="关闭删除确认" disabled={removing} onClick={() => setFriendToRemove(null)}>×</button>
              </header>
              <div className="friend-remove-body">
                <span className="friend-avatar large"><img src={profileAvatar(friendToRemove.profile)} alt="" /></span>
                <div>
                  <strong>确定删除“{friendToRemove.profile.display_name}”吗？</strong>
                  <p id="friend-remove-description">删除后，你们将不能继续聊天或看到彼此的在线状态。双方电脑中已有的聊天记录会保留。</p>
                </div>
              </div>
              <footer>
                <button ref={removeCancelRef} type="button" disabled={removing} onClick={() => setFriendToRemove(null)}>取消</button>
                <button className="friend-remove-confirm" type="button" disabled={removing} onClick={confirmRemoveFriend}>{removing ? '正在删除…' : '确认删除'}</button>
              </footer>
            </section>
          </div>;
        })()}
      </section>
    </main>
  );
}
