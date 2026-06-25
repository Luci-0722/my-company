# LoCoMo-QA 标准评测协议

本文定义 NoCode 长期记忆系统的标准 LoCoMo-QA 评测协议。它和现有内部回归评测并行存在，不互相替代。

## 数据集

- 数据源：官方 LoCoMo `locomo10.json`
- 默认 URL：`https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json`
- 报告必须记录 `dataset_source` 和 `dataset_sha256`
- 允许通过 `NOCODE_MEMORY_LOCOMO_DATASET` 指向本地冻结文件
- 当前 `locomo10` 包含 10 个对话、1986 道 QA。各 sample 的 QA 数量分别是 `199, 105, 193, 260, 242, 158, 190, 239, 196, 204`。

## 任务范围

当前标准协议只覆盖 LoCoMo 的 Question Answering 任务。

不包含：

- Event Graph Summarization
- Multi-modal Dialog Generation

这两类任务后续单独补协议和指标。

## 默认运行范围

标准协议默认跑全量 QA：

- `sample_offset=0`
- `sample_limit=0`
- `qa_offset=0`
- `qa_limit=0`
- `message_limit=0`

其中 `0` 表示不裁剪。

如果使用 `sample_ids`、`question_regex`、`offset` 或 `limit`，报告只能称为子集评测，不能称为完整标准分数。

当前 Memory Agent 路径会对每道 QA 执行 recall。完整 `locomo10` 的 1986 道题成本和耗时都很高，不适合作为每次 prompt 或策略调整后的内循环。推荐把评测分成两层：

1. 工程迭代抽样：固定 sample 和 QA 范围，快速比较改动前后 Official F1、失败模式和退化样本。
2. 标准全量评测：抽样集稳定提升后，再用 `--resume` 按 sample 分批跑完整 `locomo10`，只有这个结果可以作为对外标准分数。

## 模型输出

评测仍通过当前 Memory Agent 链路组织记忆并执行 recall。

标准 QA 只取 recall 输出里的 `## 回忆结果` 第一条非空行作为 answer prediction。该行必须是英文短答案，只回答问题询问的槽位，不附加解释、markdown 强调或其它相关事实：

```md
## 回忆结果
gold necklace with a diamond pendant
```

后续 `## 证据`、`## 不确定` 等内容只用于人工排查，不进入主指标。

这样做是为了让标准指标只评价短答案本身，避免解释文字、证据引用或不确定性说明污染 EM/F1。

## 主指标

标准协议不使用 LLM judge。

主指标：

- Official F1：对齐官方 `task_eval/evaluation.py` 的 QA 评分逻辑。

辅助指标：

- Normalized Exact Match，简称 EM，用于观察答案字符串是否完全归一化匹配，不作为官方主分数。

基础归一化方式：

- 转小写
- 删除标点
- 删除英文冠词 `a`、`an`、`the`
- 压缩空白
- 去掉 `and`
- 英文词做 Porter/Snowball stem

不同 category 的 F1 计算：

- category 1：gold answer 和 prediction 都按逗号拆分；每个 gold answer 取 prediction 片段里的最高 F1 后求平均。
- category 2/4：直接计算 prediction 和 gold answer 的 F1。
- category 3：只取 `;` 分隔的第一个 gold answer 计算 F1。
- category 5：prediction 包含 `I don't know` 或 `I do not know` 才记 1，否则记 0。

## 工程指标

报告还记录：

- normalized EM
- category EM/F1
- 运行错误数
- 平均 organize 耗时
- 平均 recall 耗时
- git commit
- dataset SHA

这些指标用于工程分析，不替代主指标。

## 运行命令

```bash
NOCODE_MEMORY_LOCOMO_STANDARD_QA=1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-standard-qa-latest.md \
NOCODE_MEMORY_LOCOMO_RESULTS_JSONL=docs/memory-evaluation/locomo-standard-qa-latest.jsonl \
go test ./internal/memoryruntime -run TestMemoryLoCoMoStandardQAWithConfiguredModel -count=1 -timeout=180m
```

评测会按样本增量刷新 `NOCODE_MEMORY_LOCOMO_REPORT` 指向的 markdown 报告。配置 `NOCODE_MEMORY_LOCOMO_RESULTS_JSONL` 后，每完成一道 QA 会追加一行机器可读结果，方便后续聚合、筛选失败样本和比较优化前后差异。

全量评测耗时较长时，可以直接打开 markdown 报告查看已完成样本；如果运行中断，已经写入 JSONL 的逐题结果不会丢失。

分批评测可使用：

- `NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET`
- `NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT`
- `NOCODE_MEMORY_LOCOMO_QA_OFFSET`
- `NOCODE_MEMORY_LOCOMO_QA_LIMIT`

分批结果只能用于工程排查；完整标准分数必须使用全量默认范围。

工程迭代抽样示例：

```bash
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
python3 scripts/run_locomo_standard_qa_batches.py \
  --run-name locomo-standard-qa-devset-v1 \
  --manifest docs/memory-evaluation/locomo-standard-qa-devset-v1.json
```

`docs/memory-evaluation/locomo-standard-qa-devset-v1.json` 是固定工程开发集，覆盖多个 sample 和多类 question。它只用于比较迭代前后变化，不能替代全量标准分数。

## 分批运行全量评测

推荐用脚本分批跑完整 `locomo10`，每批写独立报告，最后合并 JSONL 并生成汇总：

```bash
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
python3 scripts/run_locomo_standard_qa_batches.py \
  --sample-count 10 \
  --batch-size 1 \
  --run-name locomo-standard-qa-baseline
```

脚本会为每个 batch 设置标准评测环境变量：

- `NOCODE_MEMORY_LOCOMO_STANDARD_QA=1`
- `NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET`
- `NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT`
- `NOCODE_MEMORY_LOCOMO_QA_OFFSET=0`
- `NOCODE_MEMORY_LOCOMO_QA_LIMIT=0`
- `NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0`

输出目录默认是 `docs/memory-evaluation/locomo-standard-qa-runs/<run-name>/`。如果中途失败，修复后可以加 `--resume` 跳过已经生成 JSONL 的 batch。

提交报告前先用 `--dry-run` 检查命令；dry-run 会把 API key 显示成 `$DEEPSEEK_API_KEY`，不会打印真实密钥。

## 汇总 JSONL 结果

真实评测结束后，用下面命令从逐题 JSONL 生成稳定汇总：

```bash
python3 scripts/summarize_locomo_standard_qa.py \
  docs/memory-evaluation/locomo-standard-qa-latest.jsonl \
  --output docs/memory-evaluation/locomo-standard-qa-summary.md
```

汇总报告包含：

- overall EM/F1
- category EM/F1
- 运行错误数
- 低分与失败样本列表

后续优化必须基于这类全量或分批汇总里的失败模式做泛化改进，不能只针对单个问题写死答案。

## 对比优化前后

每次优化后，用 JSONL 对比脚本检查整体提升、分类提升、逐题改进和逐题退化：

```bash
python3 scripts/compare_locomo_standard_qa_jsonl.py \
  docs/memory-evaluation/locomo-standard-qa-runs/before/locomo-standard-qa-results.jsonl \
  docs/memory-evaluation/locomo-standard-qa-runs/after/locomo-standard-qa-results.jsonl \
  --output docs/memory-evaluation/locomo-standard-qa-runs/after/compare-vs-before.md
```

如果总体分数上升但出现逐题退化，必须在迭代记录里说明退化原因；不能只用平均分证明优化有效。

## 和内部回归评测的区别

| 项目 | 标准 LoCoMo-QA | 内部回归评测 |
| --- | --- | --- |
| 入口 | `NOCODE_MEMORY_LOCOMO_STANDARD_QA=1` | `NOCODE_MEMORY_LOCOMO_EVAL=1` |
| 主指标 | Official F1 | LLM judge 0/1 accuracy |
| 辅助指标 | normalized EM | 分类准确率 |
| 默认范围 | 全量 QA | 可配置子集 |
| LLM judge | 不使用 | 使用 |
| 用途 | 对外可比较的 QA 分数 | 内部定位失败与迭代 |

## 禁止过拟合约束

- 不允许为了单个 LoCoMo 问题写死答案。
- 不允许把测试集失败题变成固定字符串匹配。
- 允许做泛化优化，例如更好地读取相邻 raw message、图片描述、列表项、日期表达。
- 每次优化必须记录失败模式和泛化理由。
- 标准分数必须基于固定协议重新跑出，不能把内部回归分数当标准分数。
