# LoCoMo Standard QA 输出格式迭代记录

## 背景

标准 LoCoMo-QA 评测使用 answer prediction 协议，主指标是 normalized exact match 和 token F1，不使用 LLM judge。

2026-06-25 用 `deepseek-v4-flash` 跑 `conv-26` 小批次时发现：Memory Agent 能召回大量相关事实，但 `## 回忆结果` 第一行经常输出中文完整句、解释、markdown 强调和过宽事实列表，导致标准 EM/F1 明显偏低。

## 优化前基线

来源：`docs/memory-evaluation/locomo-standard-qa-runs/locomo-standard-qa-smoke-real/partial-summary-before-answer-format.md`

- 范围：`sample_offset=0`、`sample_limit=1`，中断前已完成 73 题
- EM：`1/73 1.37%`
- Token F1：`25.38%`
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
- Token F1：`51.58%`
- 运行错误：`0`
- 耗时：`go test` 约 `196.914s`

改进现象：

- 输出基本变成英文短答案。
- 部分题目开始出现 exact match。
- 日期等价表达仍可能 EM=false，但 token F1 有明显改善。

## 后续问题

- 日期等价表达仍会影响 EM，例如 `May 7, 2023` 与 `7 May 2023` token F1=1 但 EM=false。
- 部分答案仍偏宽，例如 identity/research 类问题会带出额外属性。
- 全量标准分数仍未完成，需要继续用 batch runner 分批跑完整 `locomo10`。
