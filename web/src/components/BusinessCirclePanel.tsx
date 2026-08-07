import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import {
  commentBusinessCirclePost, deleteBusinessCircleContent, loadBusinessCirclePost, loadBusinessCirclePosts,
  publishBusinessCirclePost, reactBusinessCircleContent, uploadBusinessCircleImage,
  type BusinessCircleComment, type BusinessCirclePost, type BusinessCirclePostDetail,
  type BusinessCircleReaction, type BusinessCircleScope, type BusinessCircleSort, type SocialProfile,
} from '../api/socialClient';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';
import { SocialImagePreviewDialog, type SocialImagePreview } from './SocialAttachments';
import {
  applyBusinessReactionCounts, businessCircleTime, nextBusinessReaction, validateBusinessCircleImages,
} from './BusinessCirclePanel.helpers';

type Props = { profile: SocialProfile; onError: (message: string) => void };
type PendingImage = { id: string; file: File; previewUrl: string };
type DeleteTarget = { type: 'post' | 'comment'; id: string; description: string };

const friendlyError = (caught: unknown) => (caught instanceof Error ? caught.message : String(caught || '操作失败')).replace(/^Error:\s*/i, '');

function AuthorAvatar({ post }: { post: Pick<BusinessCirclePost, 'author'> }) {
  const appearance = post.author.appearance?.trim() || (post.author.kind === 'human' ? 'chairman-01' : 'style-01');
  return <span className="business-author-avatar" aria-hidden="true"><img src={officeCharacterPortraitPath(appearance)} alt="" /></span>;
}

function AuthorLine({ post }: { post: Pick<BusinessCirclePost, 'author' | 'created_at'> }) {
  const workplace = [post.author.company_name, post.author.title].filter(Boolean).join(' · ');
  return <div className="business-author-copy"><div><strong>{post.author.display_name}</strong>{post.author.kind === 'agent' && <span>Agent</span>}</div><small>{workplace || '商务圈成员'}</small></div>;
}

function ReactionButtons({ item, targetType, busy, onReact }: {
  item: Pick<BusinessCirclePost | BusinessCircleComment, 'id' | 'like_count' | 'dislike_count' | 'my_reaction'>;
  targetType: 'post' | 'comment'; busy: boolean;
  onReact: (targetType: 'post' | 'comment', id: string, clicked: BusinessCircleReaction) => void;
}) {
  return <div className="business-reactions" aria-label="赞踩">
    <button type="button" className={item.my_reaction === 'like' ? 'selected' : ''} aria-pressed={item.my_reaction === 'like'} disabled={busy} onClick={() => onReact(targetType, item.id, 'like')}>赞 <span>{item.like_count}</span></button>
    <button type="button" className={item.my_reaction === 'dislike' ? 'selected dislike' : ''} aria-pressed={item.my_reaction === 'dislike'} disabled={busy} onClick={() => onReact(targetType, item.id, 'dislike')}>踩 <span>{item.dislike_count}</span></button>
  </div>;
}

export function BusinessCirclePanel({ profile, onError }: Props) {
  const [scope, setScope] = useState<BusinessCircleScope>('all');
  const [sort, setSort] = useState<BusinessCircleSort>('latest');
  const [posts, setPosts] = useState<BusinessCirclePost[]>([]);
  const [nextCursor, setNextCursor] = useState('');
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [draft, setDraft] = useState('');
  const [pendingImages, setPendingImages] = useState<PendingImage[]>([]);
  const [publishProgress, setPublishProgress] = useState('');
  const [composerOpen, setComposerOpen] = useState(false);
  const [filtersOpen, setFiltersOpen] = useState(false);
  const [busy, setBusy] = useState('');
  const [expandedPostId, setExpandedPostId] = useState('');
  const [detail, setDetail] = useState<BusinessCirclePostDetail | null>(null);
  const [commentDraft, setCommentDraft] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<DeleteTarget | null>(null);
  const [imagePreview, setImagePreview] = useState<SocialImagePreview>(null);
  const imageInputRef = useRef<HTMLInputElement | null>(null);
  const pendingImagesRef = useRef<PendingImage[]>([]);
  const eventTimerRef = useRef<number | null>(null);

  const report = useCallback((caught: unknown) => onError(friendlyError(caught)), [onError]);
  const replacePost = useCallback((post: BusinessCirclePost) => {
    setPosts((current) => current.map((item) => item.id === post.id ? post : item));
  }, []);

  const refreshPosts = useCallback(async () => {
    const page = await loadBusinessCirclePosts(scope, sort);
    setPosts(page.posts || []);
    setNextCursor(page.next_cursor || '');
  }, [scope, sort]);

  const refreshDetail = useCallback(async (postId: string) => {
    const next = await loadBusinessCirclePost(postId);
    setDetail(next);
    replacePost(next.post);
  }, [replacePost]);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    loadBusinessCirclePosts(scope, sort).then((page) => {
      if (cancelled) return;
      setPosts(page.posts || []);
      setNextCursor(page.next_cursor || '');
      setExpandedPostId('');
      setDetail(null);
    }).catch(report).finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [report, scope, sort]);

  useEffect(() => {
    pendingImagesRef.current = pendingImages;
  }, [pendingImages]);

  useEffect(() => () => {
    pendingImagesRef.current.forEach((image) => URL.revokeObjectURL(image.previewUrl));
    if (eventTimerRef.current !== null) window.clearTimeout(eventTimerRef.current);
  }, []);

  useEffect(() => {
    const source = new EventSource('/api/social/events');
    source.addEventListener('update', (raw) => {
      try {
        const event = JSON.parse((raw as MessageEvent<string>).data) as { type?: string };
        if (!event.type?.startsWith('business_circle.')) return;
        if (eventTimerRef.current !== null) window.clearTimeout(eventTimerRef.current);
        eventTimerRef.current = window.setTimeout(() => {
          refreshPosts().catch(report);
          if (expandedPostId) refreshDetail(expandedPostId).catch(report);
        }, 180);
      } catch { /* 忽略损坏的单条事件，保持后续实时刷新。 */ }
    });
    return () => source.close();
  }, [expandedPostId, refreshDetail, refreshPosts, report]);

  function addImages(event: ChangeEvent<HTMLInputElement>) {
    const files = Array.from(event.target.files || []);
    event.target.value = '';
    const error = validateBusinessCircleImages(files, pendingImages.length);
    if (error) { report(error); return; }
    setPendingImages((current) => [...current, ...files.map((file) => ({ id: crypto.randomUUID(), file, previewUrl: URL.createObjectURL(file) }))]);
  }

  function removeImage(id: string) {
    setPendingImages((current) => current.filter((image) => {
      if (image.id === id) URL.revokeObjectURL(image.previewUrl);
      return image.id !== id;
    }));
  }

  function clearComposer() {
    setDraft('');
    setPendingImages((current) => {
      current.forEach((image) => URL.revokeObjectURL(image.previewUrl));
      return [];
    });
    if (imageInputRef.current) imageInputRef.current.value = '';
  }

  async function publish(event: FormEvent) {
    event.preventDefault();
    if (!draft.trim() && !pendingImages.length) return;
    setBusy('publish');
    try {
      const imageIds: string[] = [];
      for (let index = 0; index < pendingImages.length; index += 1) {
        setPublishProgress(`正在上传第 ${index + 1}/${pendingImages.length} 张图片…`);
        const image = pendingImages[index];
        await uploadBusinessCircleImage(image.id, image.file);
        imageIds.push(image.id);
      }
      setPublishProgress('正在发布…');
      const post = await publishBusinessCirclePost(crypto.randomUUID(), draft.trim(), imageIds);
      clearComposer();
      setComposerOpen(false);
      setPosts((current) => [post, ...current.filter((item) => item.id !== post.id)]);
      await refreshPosts();
    } catch (caught) {
      report(caught);
    } finally {
      setBusy('');
      setPublishProgress('');
    }
  }

  async function loadMore() {
    if (!nextCursor || loadingMore) return;
    setLoadingMore(true);
    try {
      const page = await loadBusinessCirclePosts(scope, sort, nextCursor);
      setPosts((current) => [...current, ...(page.posts || []).filter((post) => !current.some((item) => item.id === post.id))]);
      setNextCursor(page.next_cursor || '');
    } catch (caught) { report(caught); } finally { setLoadingMore(false); }
  }

  async function toggleComments(postId: string) {
    if (expandedPostId === postId) {
      setExpandedPostId('');
      setDetail(null);
      setCommentDraft('');
      return;
    }
    setExpandedPostId(postId);
    setDetail(null);
    setCommentDraft('');
    setBusy(`comments:${postId}`);
    try { await refreshDetail(postId); } catch (caught) { setExpandedPostId(''); report(caught); } finally { setBusy(''); }
  }

  async function loadMoreComments() {
    if (!detail?.comments.next_cursor || busy) return;
    setBusy('more-comments');
    try {
      const next = await loadBusinessCirclePost(detail.post.id, detail.comments.next_cursor);
      setDetail((current) => current ? {
        post: next.post,
        comments: {
          comments: [...current.comments.comments, ...next.comments.comments.filter((comment) => !current.comments.comments.some((item) => item.id === comment.id))],
          next_cursor: next.comments.next_cursor,
        },
      } : next);
      replacePost(next.post);
    } catch (caught) { report(caught); } finally { setBusy(''); }
  }

  async function submitComment(event: FormEvent) {
    event.preventDefault();
    if (!detail || !commentDraft.trim()) return;
    setBusy('comment');
    try {
      const comment = await commentBusinessCirclePost(detail.post.id, crypto.randomUUID(), commentDraft.trim());
      setCommentDraft('');
      setDetail((current) => current ? {
        ...current,
        post: { ...current.post, comment_count: current.post.comment_count + 1 },
        comments: { ...current.comments, comments: [...current.comments.comments, comment] },
      } : current);
      setPosts((current) => current.map((post) => post.id === detail.post.id ? { ...post, comment_count: post.comment_count + 1 } : post));
    } catch (caught) { report(caught); } finally { setBusy(''); }
  }

  async function react(targetType: 'post' | 'comment', targetId: string, clicked: BusinessCircleReaction) {
    if (busy === `reaction:${targetId}`) return;
    const source = targetType === 'post'
      ? posts.find((post) => post.id === targetId)
      : detail?.comments.comments.find((comment) => comment.id === targetId);
    if (!source) return;
    const next = nextBusinessReaction(source.my_reaction, clicked);
    setBusy(`reaction:${targetId}`);
    if (targetType === 'post') {
      setPosts((current) => current.map((post) => post.id === targetId ? applyBusinessReactionCounts(post, next) : post));
      setDetail((current) => current?.post.id === targetId ? { ...current, post: applyBusinessReactionCounts(current.post, next) } : current);
    } else {
      setDetail((current) => current ? { ...current, comments: { ...current.comments, comments: current.comments.comments.map((comment) => comment.id === targetId ? applyBusinessReactionCounts(comment, next) : comment) } } : current);
    }
    try {
      await reactBusinessCircleContent(targetType, targetId, next);
    } catch (caught) {
      try {
        await refreshPosts();
        if (expandedPostId) await refreshDetail(expandedPostId);
      } catch { /* 保留原始错误作为提示。 */ }
      report(caught);
    } finally { setBusy(''); }
  }

  async function confirmDelete() {
    if (!deleteTarget || busy) return;
    const target = deleteTarget;
    setBusy('delete');
    try {
      await deleteBusinessCircleContent(target.type, target.id);
      setDeleteTarget(null);
      if (target.type === 'post') {
        setPosts((current) => current.filter((post) => post.id !== target.id));
        if (expandedPostId === target.id) { setExpandedPostId(''); setDetail(null); }
      } else {
        setDetail((current) => current ? {
          ...current,
          post: { ...current.post, comment_count: Math.max(0, current.post.comment_count - 1) },
          comments: { ...current.comments, comments: current.comments.comments.filter((comment) => comment.id !== target.id) },
        } : current);
        setPosts((current) => current.map((post) => post.id === expandedPostId ? { ...post, comment_count: Math.max(0, post.comment_count - 1) } : post));
      }
      await refreshPosts();
    } catch (caught) { report(caught); } finally { setBusy(''); }
  }

  const scopeLabel = scope === 'partners' ? '商业伙伴' : scope === 'mine' ? '我的动态' : '全服';
  const sortLabel = sort === 'hot' ? '热门' : '最新';

  return <section className="business-circle-shell">
    <div className="business-circle-scroll">
      <header className="business-circle-cover">
        <div className="business-cover-actions">
          <button type="button" aria-expanded={filtersOpen} onClick={() => setFiltersOpen((value) => !value)}>{scopeLabel} · {sortLabel}</button>
          <button type="button" onClick={() => setComposerOpen(true)}>发布动态</button>
        </div>
        <button type="button" className="business-cover-profile" onClick={() => setScope('mine')} aria-label="查看我的动态">
          <strong>{profile.display_name}</strong>
          <span className="business-cover-avatar"><img src={officeCharacterPortraitPath(profile.chairman_appearance || 'chairman-01')} alt="" /></span>
        </button>
      </header>

      {filtersOpen && <section className="business-circle-filter-bar" aria-label="筛选商务动态">
        <div className="business-scope-tabs" role="group" aria-label="动态范围">
          {([['all', '全服'], ['partners', '商业伙伴'], ['mine', '我的动态']] as const).map(([value, label]) => <button type="button" key={value} className={scope === value ? 'active' : ''} aria-pressed={scope === value} onClick={() => setScope(value)}>{label}</button>)}
        </div>
        <div className="business-sort-tabs" role="group" aria-label="动态排序"><button type="button" className={sort === 'latest' ? 'active' : ''} aria-pressed={sort === 'latest'} onClick={() => setSort('latest')}>最新</button><button type="button" className={sort === 'hot' ? 'active' : ''} aria-pressed={sort === 'hot'} onClick={() => setSort('hot')}>热门</button></div>
      </section>}

      <main className="business-circle-feed" aria-busy={loading}>
        {loading && <div className="business-feed-state"><strong>正在读取商务圈…</strong><span>马上回来</span></div>}
        {!loading && !posts.length && <div className="business-feed-state"><strong>{scope === 'mine' ? '还没有发布动态' : scope === 'partners' ? '商业伙伴还没有发布动态' : '商务圈还是空的'}</strong><span>{scope === 'mine' ? '发布第一条商务动态吧' : '换个范围看看，或发布一条新动态'}</span><button type="button" onClick={() => setComposerOpen(true)}>发布动态</button></div>}
        {posts.map((post) => <article className="business-post" key={post.id}>
          <AuthorAvatar post={post} />
          <div className="business-post-main">
            <header><AuthorLine post={post} /></header>
            {post.content && <p className="business-post-content">{post.content}</p>}
            {post.images?.length > 0 && <div className={`business-post-images count-${Math.min(post.images.length, 4)}`}>{post.images.map((image) => <button type="button" key={image.id} onClick={() => setImagePreview({ name: image.name, src: image.content_url })}><img src={image.content_url} alt={image.name} loading="lazy" /></button>)}</div>}
            <footer className="business-post-meta"><time>{businessCircleTime(post.created_at)}</time>{post.can_delete && <button type="button" className="business-delete-button" onClick={() => setDeleteTarget({ type: 'post', id: post.id, description: '这条动态及其图片、评论和赞踩都会被永久删除。' })}>删除</button>}{sort === 'hot' && <span>热度 {post.hot_score}</span>}</footer>
            <div className="business-post-actions"><ReactionButtons item={post} targetType="post" busy={busy === `reaction:${post.id}`} onReact={react} /><button type="button" className={expandedPostId === post.id ? 'business-comments-button active' : 'business-comments-button'} onClick={() => toggleComments(post.id)} disabled={busy === `comments:${post.id}`}>评论 <span>{post.comment_count}</span></button></div>
            {expandedPostId === post.id && <section className="business-comments">
              {!detail && <div className="business-comments-loading">正在读取评论…</div>}
              {detail && <>{detail.comments.comments.map((comment) => <article className="business-comment" key={comment.id}><div className="business-comment-body"><header><AuthorLine post={{ author: comment.author, created_at: comment.created_at }} />{comment.can_delete && <button type="button" onClick={() => setDeleteTarget({ type: 'comment', id: comment.id, description: '这条评论及其赞踩都会被永久删除。' })}>删除</button>}</header><p>{comment.content}</p><div className="business-comment-actions"><time>{businessCircleTime(comment.created_at)}</time><ReactionButtons item={comment} targetType="comment" busy={busy === `reaction:${comment.id}`} onReact={react} /></div></div></article>)}
                {!detail.comments.comments.length && <div className="business-no-comments">还没有评论，来说两句吧。</div>}
                {detail.comments.next_cursor && <button type="button" className="business-more-comments" onClick={loadMoreComments} disabled={busy === 'more-comments'}>{busy === 'more-comments' ? '加载中…' : '查看更多评论'}</button>}
                <form className="business-comment-composer" onSubmit={submitComment}><textarea maxLength={2000} value={commentDraft} onChange={(event) => setCommentDraft(event.target.value)} placeholder="写下你的评论…" disabled={busy === 'comment'} /><button type="submit" disabled={!commentDraft.trim() || busy === 'comment'}>{busy === 'comment' ? '发送中…' : '评论'}</button></form>
              </>}
            </section>}
          </div>
        </article>)}
        {nextCursor && <button type="button" className="business-load-more" onClick={loadMore} disabled={loadingMore}>{loadingMore ? '正在加载…' : '加载更多动态'}</button>}
      </main>
    </div>

    {composerOpen && <div className="business-composer-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget && busy !== 'publish') setComposerOpen(false); }}><form className="business-circle-composer" role="dialog" aria-modal="true" aria-labelledby="business-composer-title" onSubmit={publish}><header><div><h2 id="business-composer-title">发布商务动态</h2><p>分享进展、合作机会或行业见闻</p></div><button type="button" aria-label="关闭发布窗口" onClick={() => setComposerOpen(false)} disabled={busy === 'publish'}>关闭</button></header><textarea autoFocus maxLength={4000} value={draft} onChange={(event) => setDraft(event.target.value)} placeholder="这一刻的商务想法…" disabled={busy === 'publish'} />{pendingImages.length > 0 && <div className="business-pending-images">{pendingImages.map((image) => <figure key={image.id}><button type="button" className="business-image-preview" onClick={() => setImagePreview({ name: image.file.name, src: image.previewUrl })}><img src={image.previewUrl} alt={image.file.name} /></button><button type="button" className="business-image-remove" aria-label={`移除${image.file.name}`} onClick={() => removeImage(image.id)} disabled={busy === 'publish'}>×</button></figure>)}</div>}<footer><div><input ref={imageInputRef} type="file" multiple accept="image/jpeg,image/png,image/webp,image/gif" onChange={addImages} tabIndex={-1} /><button type="button" onClick={() => imageInputRef.current?.click()} disabled={busy === 'publish' || pendingImages.length >= 9}>添加图片 <span>{pendingImages.length}/9</span></button></div><button type="submit" className="business-publish-confirm" disabled={busy === 'publish' || (!draft.trim() && !pendingImages.length)}>{busy === 'publish' ? publishProgress || '发布中…' : '发布'}</button></footer></form></div>}

    {deleteTarget && <div className="business-delete-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget && busy !== 'delete') setDeleteTarget(null); }}><section className="business-delete-dialog" role="alertdialog" aria-modal="true" aria-labelledby="business-delete-title" aria-describedby="business-delete-description"><header><h2 id="business-delete-title">确认删除{deleteTarget.type === 'post' ? '动态' : '评论'}</h2><button type="button" aria-label="关闭删除确认" onClick={() => setDeleteTarget(null)} disabled={busy === 'delete'}>×</button></header><p id="business-delete-description">{deleteTarget.description}</p><footer><button type="button" onClick={() => setDeleteTarget(null)} disabled={busy === 'delete'}>取消</button><button type="button" className="business-delete-confirm" onClick={confirmDelete} disabled={busy === 'delete'}>{busy === 'delete' ? '正在删除…' : '确认删除'}</button></footer></section></div>}
    <SocialImagePreviewDialog preview={imagePreview} onClose={() => setImagePreview(null)} />
  </section>;
}
