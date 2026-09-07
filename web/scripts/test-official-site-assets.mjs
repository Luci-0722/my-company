import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'

const webRoot = fileURLToPath(new URL('../', import.meta.url))
const packageConfig = JSON.parse(await readFile(`${webRoot}package.json`, 'utf8'))
const releaseVersion = packageConfig.version

const [homepage, docs, sourceStyles, staticStyles] = await Promise.all([
  readFile(`${webRoot}public/my-company/index.html`, 'utf8'),
  readFile(`${webRoot}public/my-company/docs/index.html`, 'utf8'),
  readFile(`${webRoot}src/styles/official-homepage.css`, 'utf8'),
  readFile(`${webRoot}public/assets/official-home/official-homepage.css`, 'utf8'),
])

assert.match(
  homepage,
  new RegExp(`/assets/official-home/official-homepage\\.css\\?v=${releaseVersion}`),
  '官网首页样式必须使用当前版本号刷新浏览器缓存',
)
assert.match(
  homepage,
  new RegExp(`/my-company/official-homepage\\.js\\?v=${releaseVersion}`),
  '官网首页脚本必须使用当前版本号刷新浏览器缓存',
)
assert.match(
  docs,
  new RegExp(`/assets/official-home/official-docs\\.css\\?v=${releaseVersion}`),
  '官网文档样式必须使用当前版本号刷新浏览器缓存',
)

for (const selector of [
  '.official-observability',
  '.official-observability-window',
  '.official-observability-copy',
]) {
  assert.ok(staticStyles.includes(selector), `官网静态样式缺少 ${selector}`)
}

assert.equal(staticStyles, sourceStyles, '官网源码样式与静态发布样式必须保持一致')

console.log(`官网静态资源缓存版本与运行观测样式检查通过：v${releaseVersion}`)
