import { readdir, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(scriptDir, '../..');
const source = 'web/public/assets/office-sprites/appearance-genders';
const sourceDir = path.join(repoRoot, source);
const targets = [
  path.join(repoRoot, 'web/src/utils/officeAppearance.generated.json'),
  path.join(repoRoot, 'internal/domain/appearance_genders.generated.json'),
];

async function childDirs(dir) {
  const entries = await readdir(dir, { withFileTypes: true });
  return entries
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name)
    .sort((left, right) => left.localeCompare(right));
}

const roles = {};
for (const role of await childDirs(sourceDir)) {
  roles[role] = {};
  for (const gender of await childDirs(path.join(sourceDir, role))) {
    roles[role][gender] = await childDirs(path.join(sourceDir, role, gender));
  }
}

const manifest = {
  source,
  roles,
};
const content = `${JSON.stringify(manifest, null, 2)}\n`;

for (const target of targets) {
  await writeFile(target, content);
}
