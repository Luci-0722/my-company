// @ts-nocheck
import { readFileSync } from 'node:fs';

import { parseContextCompressionCommand } from './contextCompressionCommand';

const composerSource = readFileSync(new URL('../components/Composer.tsx', import.meta.url), 'utf8');
if (!composerSource.includes("name: 'compress'") || !composerSource.includes("label: '压缩上下文'")) {
  throw new Error('斜杠菜单必须提供 /compress 命令');
}

if (parseContextCompressionCommand('/compress') !== 'exact' || parseContextCompressionCommand('  /COMPRESS  ') !== 'exact') {
  throw new Error('/compress 应大小写不敏感且允许首尾空白');
}
if (parseContextCompressionCommand('/compress 现在') !== 'invalid' || parseContextCompressionCommand('/compress\tfast') !== 'invalid') {
  throw new Error('/compress 不允许携带参数');
}
if (parseContextCompressionCommand('/compressor') !== 'none') {
  throw new Error('相似普通文本不能误触发 /compress');
}
