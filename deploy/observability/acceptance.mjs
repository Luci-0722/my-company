import { randomBytes } from 'node:crypto';
import { createServer } from 'node:net';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

// 只对全新隔离项目发送合成数据，密码只存在于子进程环境与内存中。
const project = 'nocode-obs-acceptance';
const directory = fileURLToPath(new URL('.', import.meta.url));
const password = randomBytes(24).toString('hex');
const env = { ...process.env, NOCODE_OBS_ADMIN_USER: 'admin', NOCODE_OBS_ADMIN_PASSWORD: password };
const composeArgs = ['compose', '--progress', 'quiet', '-f', `${directory}compose.yaml`, '-p', project];

function docker(args, quiet = false) {
  const result = spawnSync('docker', args, { env, encoding: 'utf8', maxBuffer: 4 * 1024 * 1024 });
  if (result.status !== 0) throw new Error(`Docker 命令失败：${result.stderr || result.error || result.status}`);
  if (!quiet && result.stderr.trim()) process.stdout.write(result.stderr);
  return result.stdout.trim();
}

async function unusedPort() {
  const server = createServer();
  await new Promise((resolve, reject) => { server.once('error', reject); server.listen(0, '127.0.0.1', resolve); });
  const port = server.address().port;
  await new Promise((resolve) => server.close(resolve));
  return port;
}

async function waitUntil(check, label, timeout = 90000) {
  const deadline = Date.now() + timeout;
  let last;
  do {
    try { const result = await check(); if (result) return result; } catch (error) { last = error; }
    await new Promise((resolve) => setTimeout(resolve, 1000));
  } while (Date.now() < deadline);
  throw new Error(`${label} 超时${last ? `：${last.message}` : ''}`);
}

async function jsonRequest(url, options = {}) {
  const response = await fetch(url, { signal: AbortSignal.timeout(5000), ...options });
  if (!response.ok) throw new Error(`HTTP ${response.status}：${new URL(url).pathname}`);
  return response.json();
}

let started = false;
try {
  for (const type of ['container', 'volume', 'network']) {
    const ids = docker([type, 'ls', ...(type === 'container' ? ['-a'] : []), '--filter', `label=com.docker.compose.project=${project}`, '--format', type === 'volume' ? '{{.Name}}' : '{{.ID}}'], true);
    if (ids) throw new Error(`发现已有 ${project} ${type}；为保护已有数据，验收未启动。`);
  }
  for (const name of ['OTLP', 'TEMPO', 'PROMETHEUS', 'GRAFANA']) env[`NOCODE_OBS_${name}_PORT`] = String(await unusedPort());
  const endpoint = (name) => `http://127.0.0.1:${env[`NOCODE_OBS_${name}_PORT`]}`;
  const auth = { Authorization: `Basic ${Buffer.from(`admin:${password}`).toString('base64')}` };
  docker([...composeArgs, 'config', '--quiet']);
  started = true;
  docker([...composeArgs, 'up', '-d', '--wait', '--wait-timeout', '90']);
  await waitUntil(async () => (await fetch(`${endpoint('TEMPO')}/ready`)).ok, 'Tempo 就绪');
  await waitUntil(async () => (await jsonRequest(`${endpoint('GRAFANA')}/api/health`)).database === 'ok', 'Grafana 就绪');
  await waitUntil(async () => (await fetch(`${endpoint('PROMETHEUS')}/-/ready`)).ok, 'Prometheus 就绪');

  const traceId = randomBytes(16).toString('hex');
  const spanId = randomBytes(8).toString('hex');
  const end = BigInt(Date.now()) * 1000000n;
  const begin = end - 1000000000n;
  const attrs = [
    { key: 'purpose', value: { stringValue: 'model_probe' } },
    { key: 'status', value: { stringValue: 'succeeded' } },
    { key: 'model', value: { stringValue: 'fixture-model' } },
  ];
  const resource = { attributes: [{ key: 'service.name', value: { stringValue: 'nocode-acceptance-fixture' } }, { key: 'service.instance.id', value: { stringValue: traceId } }] };
  const trace = { resourceSpans: [{ resource, scopeSpans: [{ scope: { name: 'nocode.acceptance.fixture' }, spans: [{ traceId, spanId, name: 'fixture.run.execute', kind: 1, startTimeUnixNano: begin.toString(), endTimeUnixNano: end.toString(), attributes: attrs, status: { code: 1 } }] }] }] };
  const point = { attributes: attrs, startTimeUnixNano: begin.toString(), timeUnixNano: end.toString() };
  const metrics = { resourceMetrics: [{ resource, scopeMetrics: [{ scope: { name: 'nocode.acceptance.fixture' }, metrics: [
    { name: 'nocode.run.calls', unit: '{call}', sum: { aggregationTemporality: 2, isMonotonic: true, dataPoints: [{ ...point, asDouble: 8 }] } },
    { name: 'nocode.llm.tokens.input', unit: '{token}', sum: { aggregationTemporality: 2, isMonotonic: true, dataPoints: [{ ...point, asDouble: 100 }] } },
    { name: 'nocode.llm.duration', unit: 's', histogram: { aggregationTemporality: 2, dataPoints: [{ ...point, count: '2', sum: 0.5, explicitBounds: [0.1, 1], bucketCounts: ['1', '1', '0'] }] } },
  ] }] }] };
  const post = (path, body) => jsonRequest(`${endpoint('OTLP')}/v1/${path}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  await waitUntil(async () => { await post('traces', trace); return true; }, 'Collector 接收 Trace');
  await post('metrics', metrics);

  const traceResult = await waitUntil(async () => {
    const result = await jsonRequest(`${endpoint('TEMPO')}/api/traces/${traceId}`, { headers: { Accept: 'application/json' } });
    return JSON.stringify(result).includes('fixture.run.execute') && result;
  }, 'Tempo 查询合成 Trace');
  const expression = 'sum(nocode_run_calls_total{job="nocode-acceptance-fixture"})';
  await waitUntil(async () => {
    const result = await jsonRequest(`${endpoint('PROMETHEUS')}/api/v1/query?query=${encodeURIComponent(expression)}`);
    return Number(result.data?.result?.[0]?.value?.[1]) === 8;
  }, 'Prometheus 查询合成 Counter');
  const namesResult = await jsonRequest(`${endpoint('PROMETHEUS')}/api/v1/label/__name__/values?match[]=${encodeURIComponent('{job="nocode-acceptance-fixture"}')}`);
  for (const expected of ['nocode_run_calls_total', 'nocode_llm_tokens_input_total', 'nocode_llm_duration_seconds_bucket']) {
    if (!namesResult.data.includes(expected)) throw new Error(`指标命名映射不符：缺少 ${expected}`);
  }
  for (const [name, expected] of [['nocode_llm_tokens_input_total', 100], ['nocode_llm_duration_seconds_count', 2], ['nocode_llm_duration_seconds_sum', 0.5]]) {
    const result = await jsonRequest(`${endpoint('PROMETHEUS')}/api/v1/query?query=${encodeURIComponent(`sum(${name}{job="nocode-acceptance-fixture"})`)}`);
    if (Number(result.data?.result?.[0]?.value?.[1]) !== expected) throw new Error(`指标样本值不符：${name}`);
  }
  const query = await jsonRequest(`${endpoint('GRAFANA')}/api/ds/query`, { method: 'POST', headers: { ...auth, 'Content-Type': 'application/json' }, body: JSON.stringify({ from: String(Date.now() - 60000), to: String(Date.now()), queries: [{ refId: 'A', datasource: { type: 'prometheus', uid: 'nocode-prometheus' }, expr: expression, instant: true, range: false, intervalMs: 10000, maxDataPoints: 10 }] }) });
  const values = query.results?.A?.frames?.flatMap((frame) => frame.data?.values?.flat() ?? []) ?? [];
  if (!values.includes(8)) throw new Error('Grafana 数据源查询未返回合成 Counter');
  const proxiedTrace = await jsonRequest(`${endpoint('GRAFANA')}/api/datasources/proxy/uid/nocode-tempo/api/traces/${traceId}`, { headers: { ...auth, Accept: 'application/json' } });
  if (!JSON.stringify(proxiedTrace).includes('fixture.run.execute')) throw new Error('Grafana Tempo 数据源未查询到合成 Trace');
  const dashboard = await jsonRequest(`${endpoint('GRAFANA')}/api/dashboards/uid/nocode-observability`, { headers: auth });
  if (dashboard.dashboard?.panels?.length !== 6) throw new Error('预置 Dashboard 未加载');
  const anonymous = await fetch(`${endpoint('GRAFANA')}/api/dashboards/uid/nocode-observability`);
  if (anonymous.status !== 401) throw new Error('Grafana 允许匿名读取诊断面板');
  console.log(JSON.stringify({ passed: true, fixtureOnly: true, traceId, tempoTrace: Boolean(traceResult), prometheusMetrics: namesResult.data.filter((name) => name.startsWith('nocode_')), grafanaQuery: true, grafanaTraceProxy: true, dashboardPanels: 6, anonymousDenied: true }, null, 2));
} catch (error) {
  if (started) {
    try { console.error(docker([...composeArgs, 'logs', '--no-color', '--tail', '25'], true).replaceAll(password, '[已隐藏]')); } catch { /* 保留原始验收错误。 */ }
  }
  throw error;
} finally {
  // 已预先确认项目不存在，因此这里只删除本次验收创建的容器、网络和专属卷。
  if (started) docker([...composeArgs, 'down', '--volumes', '--remove-orphans']);
}
