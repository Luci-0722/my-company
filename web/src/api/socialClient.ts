const SOCIAL_BASE = '/api/social';

export type VisitorAccessLevel = 'view' | 'message' | 'full';

export type SocialManagedCompany = {
  id: string;
  name: string;
  role: string;
  status: string;
};

export type SocialProfile = {
  user_id: string;
  email?: string;
  display_name: string;
  chairman_appearance: string;
  friend_code?: string;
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

export type VisitorGrant = {
  company_id: string;
  company_name: string;
  visitor: SocialProfile;
  access_level: VisitorAccessLevel;
  status: string;
  node_id?: string;
  node_online: boolean;
  reception_open: boolean;
  updated_at: string;
};

export type VisitorInvitation = {
  id: string;
  company_id: string;
  company_name: string;
  inviter: SocialProfile;
  access_level: VisitorAccessLevel;
  status: string;
  created_at: string;
};

export type VisitorConversation = {
  id: string;
  title: string;
  kind?: string;
  teamId?: string;
  groupId?: string;
  workspacePath: string;
  participants?: Array<{ id: string; name: string; title?: string; appearance?: string }>;
};

export type VisitorEmployee = {
  id: string;
  name: string;
  title: string;
  teamName: string;
  conversationId: string;
  participantId: string;
  appearance?: string;
};

export type VisitorRawMessage = {
  id: string;
  conversationId: string;
  agentId: string;
  role: string;
  content: Array<{ type: string; text?: string; imageUrl?: string }>;
  reasoningContent?: string;
  toolCalls?: unknown[];
  toolResult?: unknown;
  runId?: string;
  senderKind?: string;
  senderCompanyName?: string;
  senderDisplayName?: string;
  replyAudience?: { companyName: string; displayName: string };
  createdAt: string;
};

export type VisitorCompanySnapshot = {
  companyName: string;
  conversations: VisitorConversation[];
  employees: VisitorEmployee[];
};

export type VisitorConversationSnapshot = {
  conversation: VisitorConversation;
  messages: VisitorRawMessage[];
  runs: Array<Record<string, unknown>>;
  events: Record<string, Array<Record<string, unknown>>>;
};

type Envelope<T> = { data: T };

async function socialRequest<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = new Headers(options?.headers);
  if (options?.body && !headers.has('content-type')) {
    headers.set('content-type', 'application/json');
  }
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

export async function claimCurrentCompany() {
  await socialRequest('/claim-company', { method: 'POST' });
}

export async function loadSocialProfile() {
  const payload = await socialRequest<Envelope<{ profile: SocialProfile }>>('/profile');
  return payload.data.profile;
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

export async function sendFriendRequest(friendCode: string) {
  await socialRequest('/friend-requests', { method: 'POST', body: JSON.stringify({ friend_code: friendCode }) });
}

export async function resolveFriendRequest(requestId: string, action: 'accept' | 'reject') {
  await socialRequest(`/friend-requests/${encodeURIComponent(requestId)}/${action}`, { method: 'POST' });
}

export async function loadVisitorGrants(companyId: string) {
  const payload = await socialRequest<Envelope<{ grants: VisitorGrant[] }>>(`/companies/${encodeURIComponent(companyId)}/visitor-grants`);
  return payload.data.grants;
}

export async function saveVisitorGrant(companyId: string, visitorUserId: string, accessLevel: VisitorAccessLevel) {
  await socialRequest(`/companies/${encodeURIComponent(companyId)}/visitor-grants/${encodeURIComponent(visitorUserId)}`, {
    method: 'PUT', body: JSON.stringify({ access_level: accessLevel }),
  });
}

export async function revokeVisitorGrant(companyId: string, visitorUserId: string) {
  await socialRequest<void>(`/companies/${encodeURIComponent(companyId)}/visitor-grants/${encodeURIComponent(visitorUserId)}`, { method: 'DELETE' });
}

export async function loadVisitorReception(companyId: string) {
  const payload = await socialRequest<Envelope<{ accepting: boolean }>>(`/companies/${encodeURIComponent(companyId)}/visitor-reception`);
  return payload.data.accepting;
}

export async function setVisitorReception(companyId: string, accepting: boolean) {
  await socialRequest(`/companies/${encodeURIComponent(companyId)}/visitor-reception`, {
    method: 'PUT', body: JSON.stringify({ accepting }),
  });
}

export async function loadVisitableCompanies() {
  const payload = await socialRequest<Envelope<{ companies: VisitorGrant[] }>>('/visitable-companies');
  return payload.data.companies;
}

export async function loadVisitorInvitations() {
  const payload = await socialRequest<Envelope<{ invitations: VisitorInvitation[] }>>('/visitor-invitations');
  return payload.data.invitations;
}

export async function createVisitorInvitation(companyId: string, friendUserId: string, accessLevel: VisitorAccessLevel) {
  await socialRequest(`/companies/${encodeURIComponent(companyId)}/visitor-invitations/${encodeURIComponent(friendUserId)}`, {
    method: 'POST', body: JSON.stringify({ access_level: accessLevel }),
  });
}

export async function resolveVisitorInvitation(invitationId: string, action: 'accept' | 'reject') {
  if (action === 'reject') {
    await socialRequest<void>(`/visitor-invitations/${encodeURIComponent(invitationId)}/reject`, { method: 'POST' });
    return undefined;
  }
  const payload = await socialRequest<Envelope<{ grant: VisitorGrant }>>(`/visitor-invitations/${encodeURIComponent(invitationId)}/accept`, { method: 'POST' });
  return payload.data.grant;
}

export async function loadManagedCompanies() {
  const payload = await socialRequest<Envelope<{ companies: SocialManagedCompany[] }>>('/companies');
  return payload.data.companies;
}

export async function loadVisitorCompany(companyId: string) {
  return socialRequest<VisitorCompanySnapshot>(`/visitor/companies/${encodeURIComponent(companyId)}/snapshot`);
}

export async function updateVisitorPresence(companyId: string, present: boolean) {
  await socialRequest<void>(`/visitor/companies/${encodeURIComponent(companyId)}/presence`, {
    method: present ? 'POST' : 'DELETE',
  });
}

export async function loadVisitorConversation(companyId: string, conversationId: string) {
  return socialRequest<VisitorConversationSnapshot>(`/visitor/companies/${encodeURIComponent(companyId)}/conversations/${encodeURIComponent(conversationId)}`);
}

export async function sendVisitorMessage(companyId: string, conversationId: string, targetId: string, content: string, sourceCompanyId: string) {
  return socialRequest(`/visitor/companies/${encodeURIComponent(companyId)}/conversations/${encodeURIComponent(conversationId)}/targets/${encodeURIComponent(targetId)}/messages`, {
    method: 'POST',
    body: JSON.stringify({ content, source_company_id: sourceCompanyId }),
  });
}

export async function loadCloudCompanyId() {
  const response = await fetch('/api/cloud/node-binding');
  if (!response.ok) return '';
  const payload = await response.json() as { company?: { id?: string } };
  return payload.company?.id || '';
}
