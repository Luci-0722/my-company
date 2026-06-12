import type { ConversationAgent } from '../types/events';
import { agentOfficeAppearance } from '../utils/officeAppearance';

export function teamAgentAvatarSrc(agent: ConversationAgent, officeIndex: number) {
  return `/assets/office-sprites/character-${agentOfficeAppearance(agent, officeIndex)}-idle-01.png`;
}
