import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import crypto from 'node:crypto';
import path from 'node:path';

const repoRoot = path.resolve(new URL('..', import.meta.url).pathname, '..');
const assetRoot = path.join(repoRoot, 'web/public/assets/office-sprites');
const portraitRoot = path.join(assetRoot, 'character-bases');
const characterRoot = path.join(assetRoot, 'characters');
const animationManifestPath = path.join(assetRoot, 'character-animation-manifest.json');
const aliasManifestPath = path.join(repoRoot, 'web/src/utils/officeSpritePathAliases.generated.json');
const outputManifestPath = path.join(assetRoot, 'character-asset-manifest.json');
const outputMarkdownPath = path.join(repoRoot, 'docs/character-asset-inventory.md');
const spriteAssetPrefix = '/assets/office-sprites/';
const assetAliases = existsSync(aliasManifestPath)
  ? JSON.parse(readFileSync(aliasManifestPath, 'utf8'))
  : {};

const enforce = process.argv.includes('--enforce');
const writeManifest = process.argv.includes('--write-manifest');
const writeMarkdown = process.argv.includes('--write-markdown');
const failOnCopiedPortrait = process.argv.includes('--fail-on-copied-portrait');
const strictPortraitAppearances = new Set([
  'chairman-04',
  'chairman-05',
  'chairman-06',
  'assistant-05',
  'assistant-06',
  'assistant-07',
]);

const requiredCharacterFrameCounts = {
  standing: 1,
  idle: 4,
  working: 4,
  drowsy: 4,
  scolded: 4,
  'walk-s': 6,
  'walk-w': 6,
  'walk-n': 6,
};

const derivedCharacterActions = {
  'walk-e': 'walk-w',
};

const requiredWorkstationFrameCounts = {
  idle: 1,
  working: 4,
  thinking: 1,
  sleeping: 4,
  loafing: 4,
  coffee: 4,
  daze: 4,
  tidying: 4,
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

function fromAssetPath(assetPath) {
  return assetPath.startsWith(spriteAssetPrefix) ? assetPath.slice(spriteAssetPrefix.length) : assetPath;
}

function resolveAssetPath(assetPath) {
  let current = assetPath;
  for (let index = 0; index < 8; index += 1) {
    const next = assetAliases[current];
    if (!next || next === current) return current;
    current = next;
  }
  return current;
}

function assetExists(assetPath) {
  return existsSync(path.join(assetRoot, fromAssetPath(resolveAssetPath(assetPath))));
}

function sortedPngAssetFiles(...segments) {
  const dir = path.join(assetRoot, ...segments);
  const physicalFiles = sortedPngFiles(dir);
  const dirAssetPath = relativeAssetPath(...segments);
  const aliasFiles = Object.keys(assetAliases)
    .filter((assetPath) => assetPath.startsWith(`${dirAssetPath}/`))
    .map((assetPath) => path.basename(assetPath));
  return [...new Set([...physicalFiles, ...aliasFiles])]
    .filter((file) => file.endsWith('.png'))
    .sort((left, right) => left.localeCompare(right));
}

function sha256(filePath) {
  return crypto.createHash('sha256').update(readFileSync(filePath)).digest('hex');
}

function portraitSummary(appearance) {
  const portraitFileName = `${appearance}.png`;
  const portraitPath = path.join(portraitRoot, portraitFileName);
  const standingPath = path.join(characterRoot, appearance, 'standing', `character-${appearance}-standing.png`);
  if (!existsSync(portraitPath)) {
    return {
      path: '',
      status: 'missing',
      sameAsStanding: false,
    };
  }
  const sameAsStanding = existsSync(standingPath) && sha256(portraitPath) === sha256(standingPath);
  return {
    path: relativeAssetPath('character-bases', portraitFileName),
    status: sameAsStanding ? 'copied-standing' : 'independent',
    sameAsStanding,
  };
}

function characterActionSummary(appearance, state) {
  if (state === 'standing') {
    const fileName = `character-${appearance}-standing.png`;
    const fullPath = path.join(characterRoot, appearance, 'standing', fileName);
    return {
      state,
      files: existsSync(fullPath) ? [relativeAssetPath('characters', appearance, 'standing', fileName)] : [],
      expectedCount: requiredCharacterFrameCounts[state],
    };
  }
  const dir = path.join(characterRoot, appearance, state);
  return {
    state,
    files: sortedPngAssetFiles('characters', appearance, state)
      .map((fileName) => relativeAssetPath('characters', appearance, state, fileName)),
    expectedCount: requiredCharacterFrameCounts[state],
  };
}

function workstationActionSummary(appearance, state) {
  if (!appearance.startsWith('style-')) {
    return null;
  }
  if (state === 'idle' || state === 'thinking') {
    const fileName = `workstation-person-${appearance}-${state}.png`;
    const assetPath = relativeAssetPath('workstations', appearance, 'person', state, fileName);
    return {
      state,
      files: assetExists(assetPath) ? [assetPath] : [],
      expectedCount: requiredWorkstationFrameCounts[state],
    };
  }
  return {
    state,
    files: sortedPngAssetFiles('workstations', appearance, 'person', state)
      .map((fileName) => relativeAssetPath('workstations', appearance, 'person', state, fileName)),
    expectedCount: requiredWorkstationFrameCounts[state],
  };
}

function appearanceRole(appearance) {
  if (appearance.startsWith('chairman-')) return 'chairman';
  if (appearance.startsWith('assistant-')) return 'executive_assistant';
  return 'employee';
}

function assetSummary(appearance, animationManifest) {
  const portrait = portraitSummary(appearance);
  const characterActions = Object.keys(requiredCharacterFrameCounts).map((state) => characterActionSummary(appearance, state));
  const workstationActions = Object.keys(requiredWorkstationFrameCounts)
    .map((state) => workstationActionSummary(appearance, state))
    .filter(Boolean);
  const manifestActions = animationManifest[appearance] || {};
  const missing = [];

  if (portrait.status === 'missing') {
    missing.push('portrait');
  }

  for (const action of characterActions) {
    if (action.files.length < action.expectedCount) {
      missing.push(`character:${action.state}`);
      continue;
    }
    if (action.state !== 'standing' && !manifestActions[action.state]) {
      missing.push(`character:${action.state}:manifest`);
    }
  }

  if (!manifestActions['walk-e']) {
    missing.push('character:walk-e:manifest');
  }

  for (const action of workstationActions) {
    if (action.files.length < action.expectedCount) {
      missing.push(`workstation:${action.state}`);
    }
  }

  if (strictPortraitAppearances.has(appearance) && portrait.status === 'copied-standing') {
    missing.push('portrait:copied-standing');
  }

  return {
    appearance,
    role: appearanceRole(appearance),
    portrait,
    characterActions: Object.fromEntries(characterActions.map((action) => [action.state, action.files])),
    derivedCharacterActions,
    workstationActions: Object.fromEntries(workstationActions.map((action) => [action.state, action.files])),
    missing,
  };
}

function markdownForSummaries(summaries) {
  const lines = [
    '# 人物形象资产清单',
    '',
    '> 由 `web/scripts/qa-character-assets.mjs` 自动生成。',
    '',
    '## 口径',
    '',
    '- 每个形象必须有 1 张精致图：`character-bases/<appearance>.png`。',
    '- 每个形象必须有角色动作精灵：`standing / idle / working / drowsy / scolded / walk-n / walk-s / walk-w`。',
    '- `walk-e` 继续复用 `walk-w` 镜像，不单独存帧。',
    '- 普通员工 `style-*` 额外要求工位坐姿状态：`idle / working / thinking / sleeping / loafing / coffee / daze / tidying`。',
    '- `portrait:copied-standing` 只约束本轮新增的董事长和秘书形象；普通员工旧形象当前按已有资产接受。',
    '',
    '## 总览',
    '',
    '| 形象 | 角色 | 精致图 | 角色动作 | 工位状态 | 备注 |',
    '| --- | --- | --- | --- | --- | --- |',
  ];

  for (const summary of summaries) {
    const characterCounts = Object.entries(summary.characterActions)
      .map(([state, files]) => `${state}:${files.length}`)
      .join('<br>');
    const workstationCounts = Object.keys(summary.workstationActions).length === 0
      ? '-'
      : Object.entries(summary.workstationActions).map(([state, files]) => `${state}:${files.length}`).join('<br>');
    const notes = summary.missing.length > 0 ? summary.missing.join('<br>') : 'OK';
    lines.push(
      `| ${summary.appearance} | ${summary.role} | ${summary.portrait.status} | ${characterCounts} | ${workstationCounts} | ${notes} |`,
    );
  }

  return `${lines.join('\n')}\n`;
}

function main() {
  const animationManifest = JSON.parse(readFileSync(animationManifestPath, 'utf8'));
  const appearances = Object.keys(animationManifest).sort((left, right) => left.localeCompare(right));
  const summaries = appearances.map((appearance) => assetSummary(appearance, animationManifest));
  const blockingSummaries = summaries.filter((summary) => summary.missing.some((item) => item !== 'portrait:copied-standing'));
  const copiedPortraitSummaries = summaries.filter((summary) => strictPortraitAppearances.has(summary.appearance) && summary.portrait.sameAsStanding);

  console.log(`形象总数: ${summaries.length}`);
  console.log(`本轮新增董事长/秘书精致图仍为 standing 复制品: ${copiedPortraitSummaries.length}`);
  for (const summary of summaries) {
    const characterCounts = Object.entries(summary.characterActions)
      .map(([state, files]) => `${state}:${files.length}`)
      .join(' ');
    const workstationCounts = Object.keys(summary.workstationActions).length === 0
      ? 'workstation:-'
      : `workstation:${Object.entries(summary.workstationActions).map(([state, files]) => `${state}:${files.length}`).join(' ')}`;
    const missingText = summary.missing.length > 0 ? ` 缺失=${summary.missing.join(',')}` : '';
    console.log(`${summary.appearance} portrait=${summary.portrait.status} ${characterCounts} ${workstationCounts}${missingText}`);
  }

  if (writeManifest) {
    writeFileSync(outputManifestPath, `${JSON.stringify({
      source: 'web/scripts/qa-character-assets.mjs',
      generatedAt: new Date().toISOString(),
      appearances: summaries,
    }, null, 2)}\n`, 'utf8');
    console.log(`已写入 ${path.relative(repoRoot, outputManifestPath)}`);
  }

  if (writeMarkdown) {
    writeFileSync(outputMarkdownPath, markdownForSummaries(summaries), 'utf8');
    console.log(`已写入 ${path.relative(repoRoot, outputMarkdownPath)}`);
  }

  if (enforce && blockingSummaries.length > 0) {
    console.error('角色资产校验失败: 存在缺少精致图或动作精灵的形象');
    process.exit(1);
  }

  if (failOnCopiedPortrait && copiedPortraitSummaries.length > 0) {
    console.error('角色资产校验失败: 仍有精致图只是 standing 复制品');
    process.exit(1);
  }
}

main();
