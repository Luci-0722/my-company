import type { ConversationAgent, TimelineItem } from '../types/events';
import { agentOfficeAppearance } from '../utils/officeAppearance';
import { officeCharacterIdleFramePath } from '../utils/officeSpritePaths';

export function teamAgentAvatarSrc(agent: ConversationAgent, officeIndex: number) {
  if (agent.customAppearanceImage?.trim()) return agent.customAppearanceImage;
  return officeCharacterIdleFramePath(agentOfficeAppearance(agent, officeIndex));
}

export type TeamReviewFileItem = Extract<TimelineItem, { kind: 'file' }>;

export function teamReviewFileItems(items: TimelineItem[]): TeamReviewFileItem[] {
  const seen = new Set<string>();
  const reviewed: TeamReviewFileItem[] = [];

  for (let index = items.length - 1; index >= 0; index -= 1) {
    const item = items[index];
    if (item.kind !== 'file' || seen.has(item.path)) continue;
    seen.add(item.path);
    reviewed.push(item);
  }

  return reviewed;
}
