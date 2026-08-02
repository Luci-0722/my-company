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

export type FriendMessage = {
  id: string;
  friend_user_id: string;
  direction: 'incoming' | 'outgoing';
  content: string;
  status: 'sending' | 'delivered' | 'failed';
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

type Envelope<T> = { data: T };

async function socialRequest<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = new Headers(options?.headers);
  if (options?.body && !headers.has('content-type')) headers.set('content-type', 'application/json');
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
    throw new Error(message.replace(/^Error:\s*/i, ''));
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

export async function findFriendCandidate(email: string) {
  const payload = await socialRequest<Envelope<{ candidate: SocialFriendCandidate }>>(`/friend-candidates?email=${encodeURIComponent(email.trim())}`);
  return payload.data.candidate;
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

export async function sendFriendMessage(userId: string, id: string, content: string) {
  const payload = await socialRequest<Envelope<{ message: FriendMessage }>>(`/friends/${encodeURIComponent(userId)}/messages`, {
    method: 'POST', body: JSON.stringify({ id, content }),
  });
  return payload.data.message;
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
