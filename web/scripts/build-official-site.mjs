import { cp, mkdir, rm } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const webRoot = join(dirname(fileURLToPath(import.meta.url)), '..');
const publicRoot = join(webRoot, 'public');
const outputRoot = join(webRoot, 'dist', 'official-site');

const files = [
  ['my-company/index.html', 'index.html'],
  ['my-company/docs/index.html', 'docs/index.html'],
  ['my-company/official-homepage.js', 'my-company/official-homepage.js'],
  ['my-company/robots.txt', 'robots.txt'],
  ['my-company/sitemap.xml', 'sitemap.xml'],
  ['favicon.png', 'favicon.png'],
  ['assets/brand/my-company-logo.png', 'assets/brand/my-company-logo.png'],
  ['assets/official-home', 'assets/official-home'],
  ['assets/office-sprites/characters/chairman-01/standing/character-chairman-01-standing.png', 'assets/office-sprites/characters/chairman-01/standing/character-chairman-01-standing.png'],
  ['assets/office-sprites/characters/assistant-01/standing/character-assistant-01-standing.png', 'assets/office-sprites/characters/assistant-01/standing/character-assistant-01-standing.png'],
  ['assets/office-sprites/characters/style-02/standing/character-style-02-standing.png', 'assets/office-sprites/characters/style-02/standing/character-style-02-standing.png'],
  ['assets/office-sprites/characters/style-04/standing/character-style-04-standing.png', 'assets/office-sprites/characters/style-04/standing/character-style-04-standing.png'],
  ['assets/office-sprites/characters/style-06/standing/character-style-06-standing.png', 'assets/office-sprites/characters/style-06/standing/character-style-06-standing.png'],
  ['assets/office-sprites/characters/style-08/standing/character-style-08-standing.png', 'assets/office-sprites/characters/style-08/standing/character-style-08-standing.png'],
];

await rm(outputRoot, { recursive: true, force: true });

for (const [source, destination] of files) {
  const output = join(outputRoot, destination);
  await mkdir(dirname(output), { recursive: true });
  await cp(join(publicRoot, source), output, { recursive: true });
}

console.log(`官网部署产物已生成：${outputRoot}`);
