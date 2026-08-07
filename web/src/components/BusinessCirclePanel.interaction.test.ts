import { applyBusinessReactionCounts, businessCircleTime, nextBusinessReaction, validateBusinessCircleImages } from './BusinessCirclePanel.helpers';

function assert(condition: unknown, message: string) {
  if (!condition) throw new Error(message);
}

const liked = applyBusinessReactionCounts({ like_count: 2, dislike_count: 4, my_reaction: undefined }, 'like');
assert(liked.like_count === 3 && liked.dislike_count === 4 && liked.my_reaction === 'like', '点赞应增加点赞数');

const switched = applyBusinessReactionCounts(liked, 'dislike');
assert(switched.like_count === 2 && switched.dislike_count === 5 && switched.my_reaction === 'dislike', '切换点踩应原子更新两个计数');

const cancelled = applyBusinessReactionCounts(switched, 'none');
assert(cancelled.like_count === 2 && cancelled.dislike_count === 4 && !cancelled.my_reaction, '取消反应应恢复计数');
assert(nextBusinessReaction('like', 'like') === 'none', '重复点赞应取消');
assert(nextBusinessReaction('like', 'dislike') === 'dislike', '点赞后点踩应切换');
assert(businessCircleTime('2026-08-07T10:00:00Z', new Date('2026-08-07T10:00:30Z')) === '刚刚', '一分钟内应显示刚刚');
assert(validateBusinessCircleImages([new File(['image'], 'sample.png', { type: 'image/png' })], 8) === '', '第九张合规图片应允许选择');
assert(validateBusinessCircleImages([new File(['a'], 'a.png', { type: 'image/png' }), new File(['b'], 'b.png', { type: 'image/png' })], 8).includes('9 张'), '超过九张图片应拒绝');
assert(validateBusinessCircleImages([new File(['text'], 'notes.txt', { type: 'text/plain' })]).includes('JPG'), '非图片文件应拒绝');

console.log('BusinessCirclePanel interaction tests passed');
