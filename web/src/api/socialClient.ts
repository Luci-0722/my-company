const SOCIAL_BASE = '/api/social';

export type SocialProfile = {
  user_id: string;
  email?: string;
  display_name: string;
  chairman_appearance: string;
};

export type SocialFriendCandidate = {
  profile: SocialProfile;
  relationship: 'self' | 'friend' | 'outgoing_pending' | 'incoming_pending' | 'none';
};

export type SocialFriend = {
  profile: SocialProfile;
  created_at: string;
  online: boolean;
};

export type SocialAttachment = {
  id: string;
  kind: 'image' | 'file';
  name: string;
  media_type: string;
  size_bytes: number;
  sha256: string;
  status: 'remote' | 'downloading' | 'available' | 'failed';
  content_url: string;
  expires_at: string;
  created_at: string;
  updated_at: string;
};

export type FriendMessage = {
  id: string;
  friend_user_id: string;
  direction: 'incoming' | 'outgoing';
  content: string;
  attachments: SocialAttachment[];
  status: 'sending' | 'queued' | 'delivered' | 'failed';
  created_at: string;
  updated_at: string;
};

export type SocialFriendRequest = {
  id: string;
  direction: 'incoming' | 'outgoing';
  profile: SocialProfile;
  status: string;
  created_at: string;
};

export type SocialGroupMember = { profile: SocialProfile; role: 'owner' | 'member'; online: boolean; joined_at: string };
export type SocialSecretaryWakeMode = 'disabled' | 'mention' | 'free';
export type SocialGroupSecretary = {
  owner_user_id: string; secretary_id: string; display_name: string; name: string;
  appearance: string; online: boolean; receive_messages: boolean;
  wake_mode: SocialSecretaryWakeMode; allow_speaking: boolean;
};
export type SocialGroupMention =
  | { kind: 'human'; user_id: string }
  | { kind: 'secretary'; owner_user_id: string; secretary_id: string };
export type SocialGroup = {
  id: string; name: string; owner_user_id: string;
  members: SocialGroupMember[]; secretaries: SocialGroupSecretary[];
  created_at: string; updated_at: string;
};
type SocialGroupWire = Omit<SocialGroup, 'members' | 'secretaries'> & {
  members: SocialGroupMember[] | null;
  secretaries: SocialGroupSecretary[] | null;
};
export type SocialGroupMessage = {
  id: string; group_id: string; sender_kind: 'human' | 'secretary'; sender_id: string;
  sender_owner_user_id?: string; sender_name: string; direction: 'incoming' | 'outgoing';
  content: string; status: 'sending' | 'delivered' | 'failed'; created_at: string; updated_at: string;
  attachments: SocialAttachment[];
};
export type SocialGroupInvitation = {
  id: string; group_id: string; group_name: string; direction: 'incoming' | 'outgoing';
  invitee_user_id?: string; inviter: SocialProfile; status: string; created_at: string;
};

export type SocialSecretaryPresence = {
  receive_messages: boolean;
  wake_mode: SocialSecretaryWakeMode;
  allow_speaking: boolean;
  online: boolean;
};

export type BusinessCircleReaction = 'like' | 'dislike';
export type BusinessCircleScope = 'all' | 'partners' | 'mine';
export type BusinessCircleSort = 'latest' | 'hot';
export type BusinessCircleAuthor = {
  kind: 'human' | 'agent';
  actor_key: string;
  company_id: string;
  employee_id?: string;
  display_name: string;
  company_name: string;
  title: string;
  appearance?: string;
};
export type BusinessCircleImage = {
  id: string;
  name: string;
  media_type: string;
  size_bytes: number;
  sha256: string;
  position: number;
  content_url: string;
  created_at: string;
};
export type BusinessCirclePost = {
  id: string;
  author: BusinessCircleAuthor;
  content: string;
  images: BusinessCircleImage[];
  like_count: number;
  dislike_count: number;
  comment_count: number;
  hot_score: number;
  my_reaction?: BusinessCircleReaction;
  created_at: string;
  can_delete: boolean;
};
export type BusinessCircleComment = {
  id: string;
  post_id: string;
  author: BusinessCircleAuthor;
  content: string;
  like_count: number;
  dislike_count: number;
  my_reaction?: BusinessCircleReaction;
  created_at: string;
  can_delete: boolean;
};
export type BusinessCirclePostPage = { posts: BusinessCirclePost[]; next_cursor?: string };
export type BusinessCircleCommentPage = { comments: BusinessCircleComment[]; next_cursor?: string };
export type BusinessCirclePostDetail = { post: BusinessCirclePost; comments: BusinessCircleCommentPage };

type Envelope<T> = { data: T };

export class SocialRequestError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = 'SocialRequestError';
    this.status = status;
  }
}

export function normalizeSocialGroup(group: SocialGroupWire): SocialGroup {
  return {
    ...group,
    members: Array.isArray(group.members) ? group.members : [],
    secretaries: Array.isArray(group.secretaries) ? group.secretaries : [],
  };
}

async function socialRequest<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = new Headers(options?.headers);
  const formBody = typeof FormData !== 'undefined' && options?.body instanceof FormData;
  if (options?.body && !formBody && !headers.has('content-type')) headers.set('content-type', 'application/json');
  const response = await fetch(`${SOCIAL_BASE}${path}`, { ...options, headers });
  if (!response.ok) {
    const text = await response.text();
    let message = '在线好友服务暂时不可用';
    try {
      const payload = JSON.parse(text) as { error?: string | { message?: string } };
      message = typeof payload.error === 'string' ? payload.error : payload.error?.message || message;
    } catch {
      if (text && !text.includes('<html')) message = text;
    }
    throw new SocialRequestError(message.replace(/^Error:\s*/i, ''), response.status);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

export async function socialSession() {
  const payload = await socialRequest<Envelope<{ loggedIn: boolean; user?: Record<string, unknown>; profile?: SocialProfile }>>('/session');
  return payload.data;
}

export async function registerSocial(input: { email: string; password: string; device_name: string; display_name: string; chairman_appearance: string }) {
  return socialRequest<Envelope<{ user: Record<string, unknown>; profile: SocialProfile }>>('/auth/register', {
    method: 'POST', body: JSON.stringify(input),
  });
}

export async function loginSocial(input: { email: string; password: string; device_name: string }) {
  return socialRequest<Envelope<{ user: Record<string, unknown>; profile: SocialProfile }>>('/auth/login', {
    method: 'POST', body: JSON.stringify(input),
  });
}

export function logoutSocial() {
  return socialRequest<void>('/auth/logout', { method: 'POST' });
}

export async function loadSocialProfile() {
  const payload = await socialRequest<Envelope<{ profile: SocialProfile }>>('/profile');
  return payload.data.profile;
}

export async function loadSocialSecretaryPresence() {
  const payload = await socialRequest<Envelope<{ presence: SocialSecretaryPresence }>>('/secretary-presence');
  return payload.data.presence;
}

export async function updateSocialSecretaryPresence(settings: Omit<SocialSecretaryPresence, 'online'>) {
  const payload = await socialRequest<Envelope<{ presence: SocialSecretaryPresence }>>('/secretary-presence', {
    method: 'PUT', body: JSON.stringify(settings),
  });
  return payload.data.presence;
}

export async function findFriendCandidate(nickname: string) {
  const payload = await socialRequest<Envelope<{ candidate: SocialFriendCandidate }>>(`/friend-candidates?nickname=${encodeURIComponent(nickname.trim())}`);
  return payload.data.candidate;
}

export async function loadSocialGroups() {
  const payload = await socialRequest<Envelope<{ groups: SocialGroupWire[] }>>('/groups');
  return payload.data.groups.map(normalizeSocialGroup);
}

export async function loadSocialGroup(groupId: string) {
  const payload = await socialRequest<Envelope<{ group: SocialGroupWire }>>(`/groups/${encodeURIComponent(groupId)}`);
  return normalizeSocialGroup(payload.data.group);
}

export async function createSocialGroup(name: string) {
  const payload = await socialRequest<Envelope<{ group: SocialGroupWire }>>('/groups', {
    method: 'POST', body: JSON.stringify({ name }),
  });
  return normalizeSocialGroup(payload.data.group);
}

export async function updateSocialGroupName(groupId: string, name: string) {
  const payload = await socialRequest<Envelope<{ group: SocialGroupWire }>>(`/groups/${encodeURIComponent(groupId)}`, {
    method: 'PATCH', body: JSON.stringify({ name }),
  });
  return normalizeSocialGroup(payload.data.group);
}

export async function inviteSocialGroupMembers(groupId: string, inviteeUserIds: string[]) {
  await socialRequest(`/groups/${encodeURIComponent(groupId)}/invitations`, {
    method: 'POST', body: JSON.stringify({ invitee_user_ids: inviteeUserIds }),
  });
}

export async function loadSocialGroupMessages(groupId: string) {
  const payload = await socialRequest<Envelope<{ messages: SocialGroupMessage[] }>>(`/groups/${encodeURIComponent(groupId)}/messages`);
  return payload.data.messages;
}

export async function sendSocialGroupMessage(groupId: string, id: string, content: string, attachmentIds: string[] = [], mentions: SocialGroupMention[] = []) {
  const payload = await socialRequest<Envelope<{ message: SocialGroupMessage }>>(`/groups/${encodeURIComponent(groupId)}/messages`, {
    method: 'POST', body: JSON.stringify({ id, content, attachment_ids: attachmentIds, mentions }),
  });
  return payload.data.message;
}

export async function addOwnSecretaryToGroup(groupId: string) {
  const payload = await socialRequest<Envelope<{ group: SocialGroupWire }>>(`/groups/${encodeURIComponent(groupId)}/secretary`, { method: 'PUT', body: '{}' });
  return normalizeSocialGroup(payload.data.group);
}

export async function removeOwnSecretaryFromGroup(groupId: string) {
  const payload = await socialRequest<Envelope<{ group: SocialGroupWire }>>(`/groups/${encodeURIComponent(groupId)}/secretary`, { method: 'DELETE' });
  return normalizeSocialGroup(payload.data.group);
}

export async function loadSocialGroupInvitations() {
  const payload = await socialRequest<Envelope<{ invitations: SocialGroupInvitation[] }>>('/group-invitations');
  return payload.data.invitations;
}

export async function resolveSocialGroupInvitation(invitationId: string, action: 'accept' | 'reject') {
  await socialRequest(`/group-invitations/${encodeURIComponent(invitationId)}/${action}`, { method: 'POST' });
}

export async function loadFriends() {
  const payload = await socialRequest<Envelope<{ friends: SocialFriend[] }>>('/friends');
  return payload.data.friends;
}

export async function removeFriend(userId: string) {
  await socialRequest<void>(`/friends/${encodeURIComponent(userId)}`, { method: 'DELETE' });
}

export async function loadFriendMessages(userId: string) {
  const payload = await socialRequest<Envelope<{ messages: FriendMessage[] }>>(`/friends/${encodeURIComponent(userId)}/messages`);
  return payload.data.messages;
}

export async function sendFriendMessage(userId: string, id: string, content: string, attachmentIds: string[] = []) {
  const payload = await socialRequest<Envelope<{ message: FriendMessage }>>(`/friends/${encodeURIComponent(userId)}/messages`, {
    method: 'POST', body: JSON.stringify({ id, content, attachment_ids: attachmentIds }),
  });
  return payload.data.message;
}

export async function uploadSocialAttachment(targetType: 'friend' | 'group', targetId: string, id: string, file: File) {
  const form = new FormData();
  form.set('id', id);
  form.set('target_type', targetType);
  form.set('target_id', targetId);
  form.set('file', file, file.name);
  const payload = await socialRequest<Envelope<{ attachment: SocialAttachment }>>('/attachments', {
    method: 'POST', body: form,
  });
  return payload.data.attachment;
}

export async function loadFriendRequests() {
  const payload = await socialRequest<Envelope<{ requests: SocialFriendRequest[] }>>('/friend-requests');
  return payload.data.requests;
}

export async function sendFriendRequest(recipientUserId: string) {
  await socialRequest('/friend-requests', { method: 'POST', body: JSON.stringify({ recipient_user_id: recipientUserId }) });
}

export async function resolveFriendRequest(requestId: string, action: 'accept' | 'reject') {
  await socialRequest(`/friend-requests/${encodeURIComponent(requestId)}/${action}`, { method: 'POST' });
}

export async function loadBusinessCirclePosts(scope: BusinessCircleScope, sort: BusinessCircleSort, cursor = '', limit = 20) {
  const query = new URLSearchParams({ scope, sort, limit: String(limit) });
  if (cursor) query.set('cursor', cursor);
  const payload = await socialRequest<Envelope<BusinessCirclePostPage>>(`/business-circle/posts?${query}`);
  return payload.data;
}

export async function loadBusinessCirclePost(postId: string, commentsCursor = '', commentsLimit = 100) {
  const query = new URLSearchParams({ comments_limit: String(commentsLimit) });
  if (commentsCursor) query.set('comments_cursor', commentsCursor);
  const payload = await socialRequest<Envelope<BusinessCirclePostDetail>>(`/business-circle/posts/${encodeURIComponent(postId)}?${query}`);
  return payload.data;
}

export async function uploadBusinessCircleImage(id: string, file: File) {
  const form = new FormData();
  form.set('id', id);
  form.set('file', file, file.name);
  const payload = await socialRequest<Envelope<{ image: BusinessCircleImage }>>('/business-circle/images', {
    method: 'POST', body: form,
  });
  return payload.data.image;
}

export async function publishBusinessCirclePost(id: string, content: string, imageIds: string[] = []) {
  const payload = await socialRequest<Envelope<{ post: BusinessCirclePost }>>('/business-circle/posts', {
    method: 'POST', body: JSON.stringify({ id, content, image_ids: imageIds }),
  });
  return payload.data.post;
}

export async function commentBusinessCirclePost(postId: string, id: string, content: string) {
  const payload = await socialRequest<Envelope<{ comment: BusinessCircleComment }>>(`/business-circle/posts/${encodeURIComponent(postId)}/comments`, {
    method: 'POST', body: JSON.stringify({ id, content }),
  });
  return payload.data.comment;
}

export async function reactBusinessCircleContent(targetType: 'post' | 'comment', targetId: string, reaction: BusinessCircleReaction | 'none') {
  const path = `/business-circle/reactions/${targetType}/${encodeURIComponent(targetId)}`;
  await socialRequest<void>(path, reaction === 'none'
    ? { method: 'DELETE' }
    : { method: 'PUT', body: JSON.stringify({ reaction }) });
}

export async function deleteBusinessCircleContent(contentType: 'post' | 'comment', contentId: string) {
  const path = contentType === 'post'
    ? `/business-circle/posts/${encodeURIComponent(contentId)}`
    : `/business-circle/comments/${encodeURIComponent(contentId)}`;
  await socialRequest<void>(path, { method: 'DELETE' });
}
