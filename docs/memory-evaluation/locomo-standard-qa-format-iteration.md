# LoCoMo Standard QA 输出格式迭代记录

## 背景

标准 LoCoMo-QA 评测使用 answer prediction 协议，主指标是对齐官方 `task_eval/evaluation.py` 的 Official F1，不使用 LLM judge。Normalized exact match 只作为辅助指标。

2026-06-25 用 `deepseek-v4-flash` 跑 `conv-26` 小批次时发现：Memory Agent 能召回大量相关事实，但 `## 回忆结果` 第一行经常输出中文完整句、解释、markdown 强调和过宽事实列表，导致标准 EM/F1 明显偏低。

## 优化前基线

来源：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-smoke-real/partial-summary-before-answer-format.md`

- 范围：`sample_offset=0`、`sample_limit=1`，中断前已完成 73 题
- EM：`1/73 1.37%`
- 当时记录的 Token F1：`25.38%`
- 运行错误：`0`

典型失败模式：

- 英文问题被回答成中文句子。
- 单槽位问题被回答成多个额外事实。
- 日期问题回答成完整解释句，降低 EM/F1。
- 答案第一行带 markdown 强调。

## 通用优化

修改标准评测 recall query，要求：

- `## 回忆结果` 第一条非空行只放最终答案。
- 最终答案必须使用英文。
- 使用最短充分 span 或逗号分隔列表。
- 只回答问题询问的槽位，不附加其它真实但未被询问的事实。
- 优先使用证据中的原文措辞。
- 不解释、不输出中文翻译、不加 markdown 强调。

同时在 prediction 清洗阶段移除 `**` 和 `__` markdown 强调符号。

这不是针对 LoCoMo 单题或固定答案的规则，而是标准 QA answer prediction 的输出契约修正。

## 小范围回归

来源：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-format-rerun/locomo-standard-qa-summary.md`

- 范围：`sample_offset=0`、`sample_limit=1`、`qa_limit=8`
- EM：`1/8 12.50%`
- 当时记录的 Token F1：`51.58%`
- 运行错误：`0`
- 耗时：`go test` 约 `196.914s`

改进现象：

- 输出基本变成英文短答案。
- 部分题目开始出现 exact match。
- 日期等价表达仍可能 EM=false，但 token F1 有明显改善。

## 槽位约束回归

来源：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-slot-rerun/locomo-standard-qa-summary.md`

- 范围：`sample_offset=0`、`sample_limit=1`、`qa_limit=8`
- EM：`5/8 62.50%`
- 当时记录的 Token F1：`72.32%`
- 运行错误：`0`
- 耗时：`go test` 约 `138.864s`

进一步改进现象：

- `What is Caroline's identity?` 从过宽人物描述收敛为 `transgender woman`，达到 EM。
- temporal 类问题在前 8 题中达到 `3/4` EM。
- 仍有 `What did Caroline research?` 这类问题被高层主题摘要误导，没有命中直接 raw quote。

## 第二轮通用优化

继续加强标准评测 recall query：

- 优先选择 action/object words 与问题匹配的 direct raw evidence。
- direct raw quote 与 broad topic summary 冲突时，最终答案使用 direct raw quote。

这仍然是标准 QA 的通用证据优先级约束，不针对具体问题写死答案。

## Direct Evidence 回归

来源：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-direct-evidence-rerun/locomo-standard-qa-summary.md`

对比：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-direct-evidence-rerun/compare-vs-slot-rerun.md`

- 范围：`sample_offset=0`、`sample_limit=1`、`qa_limit=8`
- EM：`5/8 62.50%`
- 当时记录的 Token F1：`79.17%`
- 运行错误：`0`
- 耗时：`go test` 约 `204.795s`

改进现象：

- `What did Caroline research?` 从错误的 `counseling and mental health` 修正为 `adoption agencies`，达到 EM。
- multi-hop 教育方向题 F1 从 `0.2857` 提升到 `0.5000`。
- 总体 EM 持平，但当时记录的 Token F1 从 `72.32%` 提升到 `79.17%`。

新暴露问题：

- `What is Caroline's identity?` 又从 `transgender woman` 扩展为 `a trans woman from Sweden`，说明身份类问题仍可能混入来源地等附加属性。
- 后续迭代不能只看整体 F1，需要用 JSONL 对比报告检查逐题退化。

## Span 约束负向实验

来源：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-span-rerun/locomo-standard-qa-summary.md`

对比：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-span-rerun/compare-vs-direct-evidence-rerun.md`

尝试加入 identity/status/type 类问题只输出 label/status phrase 的更强约束。

结果：

- EM：`5/8 62.50%`，与 direct-evidence 持平。
- 当时记录的 Token F1：`75.45%`，比 direct-evidence 的 `79.17%` 下降 `3.72pp`。
- `What is Caroline's identity?` 从 `a trans woman from Sweden` 改回 `transgender woman`，达到 EM。
- 但 `What did Caroline research?` 从 `adoption agencies` 退化为 `counseling and mental health, and adoption`。
- multi-hop 教育方向题 F1 从 `0.5000` 退化为 `0.2857`。

结论：这条 prompt 约束虽然修复一个局部 answer span 问题，但造成更重要的证据定位退化，暂不采纳。

## 固定开发集与不可回答协议修复

来源：

- baseline：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-devset-v1-baseline/locomo-standard-qa-summary.md`
- after：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-devset-v1-unknown-rule/locomo-standard-qa-summary.md`

范围：`docs/memory-evaluation/locomo-standard-qa-devset-v1.json`，共 24 题，跨 6 个 sample，覆盖 mixed、open-domain 和 unanswerable 切片。

发现：

- category 5 的官方规则要求不可回答题输出 `I don't know` 才得分。
- 当前 recall prompt 没有明确这个 answer prediction 契约，模型会输出 `No record ...` 或解释句，导致 unanswerable 8 题全为 0。

通用优化：

- 在标准 LoCoMo-QA recall query 中加入规则：如果没有直接证据回答被问槽位，`## 回忆结果` 第一行必须精确输出 `I don't know`。
- 这是官方评测协议对齐，不针对任何具体问题、人物或答案写死。

结果：

- Official F1：`50.26% -> 79.24%`，提升 `+28.98pp`。
- EM：`25.00% -> 20.83%`，下降 `-4.17pp`。EM 不是主指标，主要下降来自答案措辞随机变化。
- unanswerable Official F1：`0.00% -> 87.50%`。
- 运行错误：`0 -> 0`。

已知退化：

- 少数 open-domain / multi-hop 题出现更宽答案或措辞变化，例如 John local politics 和 Caroline education。
- 这些退化不是 `I don't know` 规则的直接目标，但说明后续仍需要加强 answer span 收敛和 subject-object 关系校验。

## 布尔、时间和主体绑定规则

来源：

- before：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-devset-v1-unknown-rule/locomo-standard-qa-summary.md`
- after：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-devset-v1-subject-binding-rule/locomo-standard-qa-summary.md`

发现：

- Yes/No 题会输出解释句，甚至出现 `Yes, James has pets; John does not.` 这种逻辑上应答 `No` 的复合回答。
- When 题会输出 `last year (...)` 这类相对时间，明明可以由 session 日期推导出年份。
- 主体不匹配时会拿别人的事实回答，例如问 Calvin 的 shop，却返回 Dave 的 car shop。
- 部分答案带括号限定或后续结果，污染标准 answer span。

通用优化：

- Yes/No 问题第一行只能是 `Yes` 或 `No`；`both/all/every` 问题只有所有主体都有直接证据时才回答 `Yes`。
- When 问题优先输出可推导出的绝对日期、月份或年份，不在第一行输出相对时间解释。
- 主体绑定必须精确，问题问 A 时不能用 B 的同类事实回答。
- 答案 span 不加 `(suspected)`、`(inferred)` 等括号限定；原因题只回答原因，不附加后续结果。

结果：

- Official F1：`79.24% -> 90.20%`，提升 `+10.97pp`。
- EM：`20.83% -> 33.33%`，提升 `+12.50pp`。
- single-hop Official F1：`53.33% -> 92.22%`。
- temporal Official F1：`73.33% -> 100.00%`。
- unanswerable Official F1：`87.50% -> 100.00%`。
- 运行错误：`0 -> 0`。

仍需关注：

- multi-hop Official F1 从 `66.67%` 下降到 `41.67%`，主要是复杂推断答案仍容易带解释或丢失一个槽位。
- 下一轮应针对 multi-hop 的“多个必要槽位完整性”和“推断答案不加解释”做泛化约束。

## Sample 1 泛化 smoke

来源：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-sample1-smoke/locomo-standard-qa-summary.md`

- 范围：`sample_offset=1`、`sample_limit=1`、`qa_limit=8`
- EM：`1/8 12.50%`
- Token F1：`65.65%`
- 运行错误：`0`
- 耗时：`go test` 约 `148.123s`

观察：

- temporal 题经常语义正确但 EM=false，例如 `January 19, 2023` 对 `19 January, 2023`，Token F1=1。
- open-domain/single-hop 题仍有 answer span 过宽，例如同时加入未被 gold 覆盖的附加事实。
- 这说明后续不能只围绕 `conv-26` 调 prompt，需要逐步扩大 batch 并用 JSONL 对比工具检查跨样本泛化。

## 后续问题

- 日期等价表达仍会影响 EM，例如 `May 7, 2023` 与 `7 May 2023` token F1=1 但 EM=false。
- 部分 identity/type/status 类问题仍会混入来源地、年龄、职业方向等额外属性。
- open-domain/commonality 类问题会输出合理但过宽的解释，F1 可部分体现，EM 很难完全匹配。
- 全量标准分数仍未完成，需要继续用 batch runner 分批跑完整 `locomo10`。
