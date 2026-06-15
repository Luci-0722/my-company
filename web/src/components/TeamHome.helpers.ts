import type { ConversationAgent } from '../types/events';
import { agentOfficeAppearance } from '../utils/officeAppearance';
import { officeCharacterIdleFramePath } from '../utils/officeSpritePaths';

export function teamAgentAvatarSrc(agent: ConversationAgent, officeIndex: number) {
  if (agent.customAppearanceImage?.trim()) return agent.customAppearanceImage;
  return officeCharacterIdleFramePath(agentOfficeAppearance(agent, officeIndex));
}
