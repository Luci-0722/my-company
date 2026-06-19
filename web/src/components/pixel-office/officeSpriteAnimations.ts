import type { CharacterPose } from './officeScene';
import type { CharacterAnimationManifest } from './characterAnimationManifest';

export type CharacterAnimationAction =
  | 'idle'
  | 'walk-s'
  | 'walk-e'
  | 'walk-w'
  | 'walk-n'
  | 'working'
  | 'drowsy'
  | 'scolded';

export type CharacterAnimationDefinition = {
  keys: string[];
  fps: number;
  flipX?: boolean;
};

export function characterActionFromPose(pose: CharacterPose): CharacterAnimationAction {
  if (pose === 'scolded') return 'scolded';
  if (pose === 'working') return 'working';
  if (pose === 'drowsy') return 'drowsy';
  if (pose.endsWith('-s')) return 'walk-s';
  if (pose.endsWith('-e')) return 'walk-e';
  if (pose.endsWith('-w')) return 'walk-w';
  if (pose.endsWith('-n')) return 'walk-n';
  if (pose === 'walking' || pose === 'walking-step') return 'walk-s';
  return 'idle';
}

export function characterAnimationTextureKeys(
  appearance: string,
  action: CharacterAnimationAction,
  manifest: CharacterAnimationManifest = {},
) {
  return manifest[appearance]?.[action]?.keys
    ?? [`character-${appearance}-standing`];
}

export function characterAnimationDefinition(
  appearance: string,
  action: CharacterAnimationAction,
  manifest: CharacterAnimationManifest = {},
): CharacterAnimationDefinition {
  // assistant-02 的 Q 版正面 idle 帧缺少完整腿脚，静止时使用已入库的完整正面站立图。
  if (appearance === 'assistant-02' && action === 'idle') {
    return { keys: ['character-assistant-02-standing'], fps: 1 };
  }
  return manifest[appearance]?.[action]
    ?? { keys: characterAnimationTextureKeys(appearance, action, manifest), fps: 6 };
}

export function frameKeyAtTime(keys: string[], time: number, phase: number, frameMs: number) {
  if (keys.length <= 1) return keys[0];
  return keys[Math.floor(time / frameMs + phase) % keys.length];
}
