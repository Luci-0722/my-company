import { build } from 'esbuild';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { spawnSync } from 'node:child_process';

// 使用既有交互契约测试，不启动服务、不访问真实供应商，也不在源码目录生成产物。
const root = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const temporary = await mkdtemp(join(tmpdir(), 'nocode-observability-tests-'));
try {
  for (const relative of [
    'src/components/observability/observability.interaction.test.tsx',
    'src/components/settings/settingsNav.interaction.test.ts',
    'src/components/Composer.interaction.test.ts',
    'src/components/ChatTimeline.grouping.interaction.test.tsx',
  ]) {
    const entry = resolve(root, relative);
    const output = join(temporary, 'test.cjs');
    await build({ entryPoints: [entry], bundle: true, platform: 'node', format: 'cjs', jsx: 'automatic', outfile: output, define: { 'import.meta.env': '{}', 'import.meta.url': JSON.stringify(pathToFileURL(entry).href) } });
    const result = spawnSync(process.execPath, [output], { stdio: 'inherit', cwd: root });
    if (result.error || result.status !== 0) throw result.error || new Error(`交互契约测试失败：${relative}`);
    console.log(`通过：${relative}`);
  }
} finally {
  await rm(temporary, { recursive: true, force: true });
}
