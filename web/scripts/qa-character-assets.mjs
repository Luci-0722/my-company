import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const repoRoot = path.resolve(new URL('..', import.meta.url).pathname, '..');
const assetRoot = path.join(repoRoot, 'web/public/assets/office-sprites');
const portraitRoot = path.join(assetRoot, 'character-bases');
const characterRoot = path.join(assetRoot, 'characters');
const animationManifestPath = path.join(assetRoot, 'character-animation-manifest.json');
const outputManifestPath = path.join(assetRoot, 'character-asset-manifest.json');

const enforce = process.argv.includes('--enforce');
const writeManifest = process.argv.includes('--write-manifest');
const requiredFrameCounts = {
  standing: 1,
  idle: 4,
  working: 4,
  drowsy: 4,
  scolded: 4,
  'walk-s': 6,
  'walk-w': 6,
  'walk-n': 6,
};
const derivedActions = {
  'walk-e': 'walk-w',
};

function sortedPngFiles(dir) {
  if (!existsSync(dir)) return [];
  return readdirSync(dir)
    .filter((file) => file.endsWith('.png'))
    .sort((left, right) => left.localeCompare(right));
}

function relativeAssetPath(...segments) {
  return `/assets/office-sprites/${segments.join('/')}`;
}

function frameInfo(appearance, state) {
  if (state === 'standing') {
    const fileName = `character-${appearance}-standing.png`;
    const fullPath = path.join(characterRoot, appearance, 'standing', fileName);
    return {
      state,
      files: existsSync(fullPath) ? [relativeAssetPath('characters', appearance, 'standing', fileName)] : [],
      expectedCount: requiredFrameCounts[state],
    };
  }
  const dir = path.join(characterRoot, appearance, state);
  return {
    state,
    files: sortedPngFiles(dir).map((fileName) => relativeAssetPath('characters', appearance, state, fileName)),
    expectedCount: requiredFrameCounts[state],
  };
}

function assetSummary(appearance, animationManifest) {
  const portraitFileName = `${appearance}.png`;
  const portraitPath = path.join(portraitRoot, portraitFileName);
  const actions = Object.keys(requiredFrameCounts).map((state) => frameInfo(appearance, state));
  const manifestActions = animationManifest[appearance] || {};
  const missing = [];

  if (!existsSync(portraitPath)) {
    missing.push('portrait');
  }

  for (const action of actions) {
    if (action.files.length < action.expectedCount) {
      missing.push(action.state);
      continue;
    }
    if (action.state !== 'standing' && !manifestActions[action.state]) {
      missing.push(`${action.state}:manifest`);
    }
  }

  if (!manifestActions['walk-e']) {
    missing.push('walk-e:manifest');
  }

  return {
    appearance,
    portrait: existsSync(portraitPath) ? relativeAssetPath('character-bases', portraitFileName) : '',
    actions: Object.fromEntries(actions.map((action) => [action.state, action.files])),
    derivedActions,
    missing,
  };
}

function main() {
  const animationManifest = JSON.parse(readFileSync(animationManifestPath, 'utf8'));
  const appearances = Object.keys(animationManifest).sort((left, right) => left.localeCompare(right));
  const summaries = appearances.map((appearance) => assetSummary(appearance, animationManifest));
  const missingSummaries = summaries.filter((summary) => summary.missing.length > 0);

  console.log(`形象总数: ${summaries.length}`);
  for (const summary of summaries) {
    const coreStates = Object.entries(summary.actions)
      .map(([state, files]) => `${state}:${files.length}`)
      .join(' ');
    const missingText = summary.missing.length > 0 ? ` 缺失=${summary.missing.join(',')}` : '';
    console.log(`${summary.appearance} portrait=${summary.portrait ? '1' : '0'} ${coreStates} walk-e:mirror${missingText}`);
  }

  if (writeManifest) {
    writeFileSync(outputManifestPath, `${JSON.stringify({
      source: 'web/scripts/qa-character-assets.mjs',
      generatedAt: new Date().toISOString(),
      appearances: summaries,
    }, null, 2)}\n`, 'utf8');
    console.log(`已写入 ${path.relative(repoRoot, outputManifestPath)}`);
  }

  if (enforce && missingSummaries.length > 0) {
    console.error('角色资产校验失败: 存在缺少精致图或动作精灵的形象');
    process.exit(1);
  }
}

main();
