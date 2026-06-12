import type { CharacterAnimationAction, CharacterAnimationDefinition } from './officeSpriteAnimations';

export type CharacterAnimationManifest = Record<string, Partial<Record<CharacterAnimationAction, CharacterAnimationDefinition>>>;

export function mergeCharacterAnimationManifest(manifest: CharacterAnimationManifest): CharacterAnimationManifest {
  return manifest;
}
