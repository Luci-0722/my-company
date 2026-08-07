import type { BusinessCircleReaction } from '../api/socialClient';

export type BusinessReactionCounts = {
  like_count: number;
  dislike_count: number;
  my_reaction?: BusinessCircleReaction;
};

export function nextBusinessReaction(current: BusinessCircleReaction | undefined, clicked: BusinessCircleReaction): BusinessCircleReaction | 'none' {
  return current === clicked ? 'none' : clicked;
}

export function applyBusinessReactionCounts<T extends BusinessReactionCounts>(item: T, next: BusinessCircleReaction | 'none'): T {
  let likeCount = item.like_count;
  let dislikeCount = item.dislike_count;
  if (item.my_reaction === 'like') likeCount = Math.max(0, likeCount - 1);
  if (item.my_reaction === 'dislike') dislikeCount = Math.max(0, dislikeCount - 1);
  if (next === 'like') likeCount += 1;
  if (next === 'dislike') dislikeCount += 1;
  return {
    ...item,
    like_count: likeCount,
    dislike_count: dislikeCount,
    my_reaction: next === 'none' ? undefined : next,
  };
}

export function validateBusinessCircleImages(files: File[], existingCount = 0): string {
  if (existingCount + files.length > 9) return '每条商务动态最多添加 9 张图片';
  const supported = new Set(['image/jpeg', 'image/png', 'image/webp', 'image/gif']);
  if (files.some((file) => !supported.has(file.type))) return '仅支持 JPG、PNG、WebP 或 GIF 图片';
  if (files.some((file) => file.size > 10 * 1024 * 1024)) return '单张图片不能超过 10MB';
  return '';
}

export function businessCircleTime(value: string, now = new Date()): string {
  const time = new Date(value);
  const elapsed = Math.max(0, now.getTime() - time.getTime());
  if (elapsed < 60_000) return '刚刚';
  if (elapsed < 60 * 60_000) return `${Math.floor(elapsed / 60_000)} 分钟前`;
  if (elapsed < 24 * 60 * 60_000) return `${Math.floor(elapsed / (60 * 60_000))} 小时前`;
  if (time.getFullYear() === now.getFullYear()) return time.toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' });
  return time.toLocaleDateString('zh-CN', { year: 'numeric', month: 'numeric', day: 'numeric' });
}
