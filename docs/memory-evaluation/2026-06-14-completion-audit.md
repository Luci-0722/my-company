# 长期记忆评测目标完成审计

## 目标范围

本审计只覆盖本轮长期记忆评测与优化目标：

- 围绕 Memory Agent 目录结构和系统提示词做真实评测与迭代。
- 暂不做 agent 结束后 recall impact review 的评价闭环。
- 至少进行 10 次“评测、观察、优化、再评测”循环。
- 每次循环归档 Markdown 报告，并对独立完成的修改提交一次 commit。
- 从指定指标中选择覆盖保存、证据、召回、current、skill、search metadata 与性能指标。

## 评测集证据

### 真实模型评测集

代码：`internal/memoryruntime/live_eval_dataset_test.go`

- `TestMemoryLiveEvalDatasetCoversRealWorldScenarios` 要求真实评测集至少 6 个场景。
- 场景标签覆盖：
  - `preference`
  - `conflict`
  - `project_rule`
  - `skill`
  - `missing_context`
  - `overbroad`
  - `current`
- `TestMemoryLiveEvaluationWithConfiguredModel` 使用真实模型运行 Memory Agent organize 和 recall。
- 真实评测报告输出：
  - save
  - raw
  - recall_hit
  - recall_precision
  - current
  - skill
  - search_meta
  - organize p50/p95
  - recall p50/p95
  - search p50/p95

### 离线指标评测集

代码：`internal/memory/eval_dataset_test.go`

离线数据集补充覆盖：

- active preference with evidence
- superseded stale preference
- skill candidate from fact
- semantic recall requires embedding
- neutral recall leaves memory unchanged
- misleading memory is excluded from active evidence
- missing context review keeps uncertainty visible
- conflicted memory remains searchable with status
- candidate skill is not ready for skill creator
- paraphrased recall queries keep high baseline
- overbroad fruit recall exposes a precision miss

该评测集用于稳定验证 search、metadata、状态治理、raw_refs、skill candidate 与 current 链接，不依赖外部模型。

## 迭代循环证据

已归档 12 轮循环报告：

- `docs/memory-evaluation/2026-06-14-round-01.md`
- `docs/memory-evaluation/2026-06-14-round-02.md`
- `docs/memory-evaluation/2026-06-14-round-03.md`
- `docs/memory-evaluation/2026-06-14-round-04.md`
- `docs/memory-evaluation/2026-06-14-round-05.md`
- `docs/memory-evaluation/2026-06-14-round-06.md`
- `docs/memory-evaluation/2026-06-14-round-07.md`
- `docs/memory-evaluation/2026-06-14-round-08.md`
- `docs/memory-evaluation/2026-06-14-round-09.md`
- `docs/memory-evaluation/2026-06-14-round-10.md`
- `docs/memory-evaluation/2026-06-14-round-11.md`
- `docs/memory-evaluation/2026-06-14-round-12.md`

已归档 12 轮真实模型输出报告：

- `docs/memory-evaluation/2026-06-14-live-round-01.md`
- `docs/memory-evaluation/2026-06-14-live-round-02.md`
- `docs/memory-evaluation/2026-06-14-live-round-03.md`
- `docs/memory-evaluation/2026-06-14-live-round-04.md`
- `docs/memory-evaluation/2026-06-14-live-round-05.md`
- `docs/memory-evaluation/2026-06-14-live-round-06.md`
- `docs/memory-evaluation/2026-06-14-live-round-07.md`
- `docs/memory-evaluation/2026-06-14-live-round-08.md`
- `docs/memory-evaluation/2026-06-14-live-round-09.md`
- `docs/memory-evaluation/2026-06-14-live-round-10.md`
- `docs/memory-evaluation/2026-06-14-live-round-11.md`
- `docs/memory-evaluation/2026-06-14-live-round-12.md`

与长期记忆评测直接相关的近期提交包括：

- `61aa677f Evaluate memory graph flexibility`
- `78585492 Improve memory recall evidence evaluation`
- `92ba1fe3 Improve memory recall diagnostics`
- `48660125 Tighten memory recall relevance`
- `87c500f0 Add memory quick path safeguards`
- `6997e928 Harden memory evidence handling`
- `e3c75f54 Add memory search scale evaluation`
- `0918af55 Add memory embedding cache evaluation`
- `556f5a94 Add local embedding performance evaluation`

此外，基础能力在更早提交中完成：

- `57028dad memory: decouple runtime integration`
- `6b681e94 memory: add analyzer for search`
- `cc8b057d memory: return search candidate metadata`
- `558a743f memory: cache embedding search vectors`
- `7c253a4a memory: add search recall metrics`
- `b5a844b8 memory: expand evaluation hard cases`
- `3b80ee70 memory: add local embedding fallback`
- `c172113c memory: enable local embedding without cgo`
- `e6ae3942 memory: prewarm local embedding on startup`

## 指标覆盖

### 正确性指标

| 指标 | 证据 |
| --- | --- |
| 保存正确率 | `live_eval_dataset_test.go` 的 `SaveFactAccuracy`，round 12 为 `1.00` |
| 原始证据精确率 | `RawEvidencePrecision`，要求 active 内容包含正确 `[[raw:...]]`，round 12 为 `1.00` |
| Recall 命中率 | `RecallHitRate`，要求 recall 输出包含目标事实与 raw 证据，round 12 为 `1.00` |
| Recall 精度 | `RecallPrecision`，禁止 overbroad 样本输出无关内容，round 12 为 `1.00` |
| Current 连续性 | `CurrentContinuity`，要求 `current.md` 保留当前任务痕迹和索引，round 12 为 `1.00` |
| Skill 候选识别率 | `SkillCandidateRate`，要求可复用流程形成 skill 页面结构，round 12 为 `1.00` |
| Search metadata 覆盖率 | `SearchMetadataCoverage`，覆盖 `path/category/status/score/snippet/raw_refs`，round 12 为 `1.00` |

### 性能指标

| 指标 | 证据 |
| --- | --- |
| 冷启动初始化耗时 | `docs/memory-evaluation/2026-06-14-local-embedding.md`，本地 embedding 冷启动初始化 `65ms` |
| 单次 search_memory 延迟 p50/p95 | `docs/memory-evaluation/2026-06-14-live-round-12.md`，search p50/p95 为 `6.611833ms / 10.9835ms` |
| embedding 缓存命中率 | `docs/memory-evaluation/2026-06-14-embedding-cache.md`，repeat 阶段 hit rate `1.00` |
| 本地 embedding 首次下载耗时 | `docs/memory-evaluation/2026-06-14-local-embedding.md`，本机已有缓存，本轮为 `0s`；空目录首次下载需单独重跑 |
| 本地 embedding 缓存后推理耗时 | `docs/memory-evaluation/2026-06-14-local-embedding.md`，p50/p95 为 `31ms / 32ms` |
| 本地模型磁盘占用 | `docs/memory-evaluation/2026-06-14-local-embedding.md`，`129.8 MiB` |
| 100/1000 个 Markdown 记忆页检索延迟 | `docs/memory-evaluation/2026-06-14-search-scale.md` |

## 最后一轮真实评测结果

报告：`docs/memory-evaluation/2026-06-14-live-round-12.md`

- 真实模型：`deepseek-v4-flash`
- Case 数：`6`
- 指标：`save=1.00 raw=1.00 recall_hit=1.00 recall_precision=1.00 current=1.00 skill=1.00 search_meta=1.00`
- organize p50/p95：`18.103692458s / 26.748964833s`
- recall p50/p95：`8.072672s / 8.264920458s`
- search p50/p95：`6.611833ms / 10.9835ms`
- 本地 embedding 缓存占用：`129.8 MB`

## 当前结论

截至 round 12，原目标要求已经有当前代码、真实模型报告、性能专项报告和提交记录支撑：

- 已超过 10 次循环。
- 已归档每轮 Markdown 报告。
- 已完成真实模型评测。
- 已覆盖目标列出的核心正确性指标。
- 已覆盖目标列出的主要性能指标。
- 本轮没有纳入 run 结束后 recall impact review 评价，符合目标里的暂缓范围。

唯一需要保留的解释是：本地 embedding 首次下载耗时在本机已有缓存时无法代表首次冷下载真实网络耗时，报告中已明确标注；如需精确下载耗时，需要指定空模型目录重新评测。
