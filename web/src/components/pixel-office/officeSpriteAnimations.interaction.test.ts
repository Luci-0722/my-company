import characterAnimationManifestJson from './characterAnimationManifest.generated.json';
import type { CharacterAnimationManifest } from './characterAnimationManifest';
import { characterAnimationDefinition } from './officeSpriteAnimations';

const manifest = characterAnimationManifestJson as CharacterAnimationManifest;

const assistant02Idle = characterAnimationDefinition('assistant-02', 'idle', manifest);

if (assistant02Idle.keys.join(',') !== 'character-assistant-02-standing') {
  throw new Error('秘书形象 2 的静止正面图应使用完整腿脚的 standing 资源，不能使用缺腿的 idle 帧');
}
