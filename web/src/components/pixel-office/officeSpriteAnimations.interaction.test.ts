// @ts-nocheck
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import characterAnimationManifestJson from './characterAnimationManifest.generated.json';
import type { CharacterAnimationManifest } from './characterAnimationManifest';
import { characterAnimationDefinition } from './officeSpriteAnimations';

const manifest = characterAnimationManifestJson as CharacterAnimationManifest;

const assistant02Idle = characterAnimationDefinition('assistant-02', 'idle', manifest);

if (assistant02Idle.keys.join(',') !== 'character-assistant-02-idle-01,character-assistant-02-idle-02,character-assistant-02-idle-03,character-assistant-02-idle-04') {
  throw new Error('秘书形象 2 的场景静止正面必须使用自己的 Q 版 idle 多帧，不能回落到精致长身 standing 图');
}

const assistant02IdleFrameHashes = assistant02Idle.keys.map((key) => {
  const frameName = `${key}.png`;
  const frameUrl = new URL(`../../../public/assets/office-sprites/characters/assistant-02/idle/${frameName}`, import.meta.url);
  return createHash('sha256').update(readFileSync(frameUrl)).digest('hex');
});

if (new Set(assistant02IdleFrameHashes).size <= 1) {
  throw new Error('秘书形象 2 的 idle 动画不能使用四张完全相同的 PNG，否则场景里会变成静止图片');
}
