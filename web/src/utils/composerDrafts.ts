import type { MessageAttachment } from '../types/events';
import type { PluginMentionBinding } from './pluginMentions';

export type ComposerDraft = {
  text: string;
  attachments: MessageAttachment[];
  pluginMentions: PluginMentionBinding[];
};

const composerDrafts = new Map<string, ComposerDraft>();

export function composerDraftKey(conversationId: string | null | undefined, agentId: string | null | undefined) {
  return `conversation:${conversationId || 'none'}:agent:${agentId || 'group'}`;
}

export function readComposerDraft(draftKey: string | undefined): ComposerDraft {
  const draft = draftKey ? composerDrafts.get(draftKey) : null;
  return {
    text: draft?.text || '',
    attachments: draft?.attachments ? [...draft.attachments] : [],
    pluginMentions: draft?.pluginMentions ? draft.pluginMentions.map((item) => ({ ...item, mention: { ...item.mention } })) : [],
  };
}

export function writeComposerDraft(draftKey: string | undefined, draft: ComposerDraft) {
  if (!draftKey) {
    return;
  }
  const text = draft.text;
  const attachments = [...draft.attachments];
  const pluginMentions = draft.pluginMentions.map((item) => ({ ...item, mention: { ...item.mention } }));
  if (!text && attachments.length === 0 && pluginMentions.length === 0) {
    composerDrafts.delete(draftKey);
    return;
  }
  composerDrafts.set(draftKey, { text, attachments, pluginMentions });
}
