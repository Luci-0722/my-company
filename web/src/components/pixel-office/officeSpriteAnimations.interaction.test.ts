import characterAnimationManifestJson from './characterAnimationManifest.generated.json';
import type { CharacterAnimationManifest } from './characterAnimationManifest';
import { characterAnimationDefinition } from './officeSpriteAnimations';

const manifest = characterAnimationManifestJson as CharacterAnimationManifest;

const assistant02Idle = characterAnimationDefinition('assistant-02', 'idle', manifest);

if (assistant02Idle.keys.join(',') !== 'character-assistant-02-idle-01,character-assistant-02-idle-02,character-assistant-02-idle-03,character-assistant-02-idle-04') {
  throw new Error('秘书形象 2 的场景静止正面必须使用自己的 Q 版 idle 多帧，不能回落到精致长身 standing 图');
}
