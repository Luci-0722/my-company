# LoCoMo 失败清单

## 总览

- 报告：docs/memory-evaluation/locomo-round-31.md
- 总体准确率：96/98 97.96%
- 失败题数：2
- run_id：locomo-20260624T022139.496090000Z
- git_commit：0855dd6c
- dataset_source：https://raw.githubusercontent.com/snap-research/locomo/main/data/locomo10.json
- dataset_sha256：79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4
- sample_offset：0
- sample_limit：10
- qa_offset：10
- qa_limit：10
- message_limit：120
- min_accuracy_percent：100
- min_category_accuracy_percent：100
- 运行错误：0
- 平均 organize：50.371254896s
- 平均 recall：11488ms
- 平均 judge：2363ms
- 平均总耗时：1m4.222754896s

## 失败模式

- 其他：2
  - 建议动作：人工检查失败条目并补充更细的模式规则。

## 建议复测过滤

- NOCODE_MEMORY_LOCOMO_SAMPLE_IDS：conv-30,conv-41
- NOCODE_MEMORY_LOCOMO_QUESTION_REGEX：What\ do\ the\ dancers\ in\ the\ photo\ represent\?|What\ type\ of\ workout\ class\ did\ Maria\ start\ doing\ in\ December\ 2023\?

## 建议复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-30,conv-41 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ do\ the\ dancers\ in\ the\ photo\ represent\?|What\ type\ of\ workout\ class\ did\ Maria\ start\ doing\ in\ December\ 2023\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-31-failures.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

## 分类统计

- open-domain：2

## 分类复测命令

### open-domain

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-30,conv-41 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ do\ the\ dancers\ in\ the\ photo\ represent\?|What\ type\ of\ workout\ class\ did\ Maria\ start\ doing\ in\ December\ 2023\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-31-failures-open-domain.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```


## open-domain

- conv-30 / open-domain / What do the dancers in the photo represent?
  - 切片题号：20
  - 标准答案：They are performing at the festival
  - 证据原文：- D1:25：[4:04 pm on 20 January, 2023 session_1] Gina：Wow, it looks awesome! Are they yours at the festival? They're so graceful!
  - 候选回忆：The dancers in the shared photos represent **freedom and self-expression** — dancing without worrying what others think, being true to oneself, and following one's passions. In the conversation, Jon shares two dance-related photos: - A **photo of dancers in white dresses on a stage** — his dance group rehearsing for a festival performance, representing his crew's artistry and dedication. - A **photo of a woman in a tutu** — shared alongside his reflection that "Dance gives me an escape to be myself," representing the personal freedom and authenticity he finds through dance.
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答将舞者解释为“自由和自我表达”，但问题询问的是照片中舞者代表什么，标准答案为“他们在节日上表演”，且证据原文中Gina提及“在节日上”，候选回答未正确回答这一事实性维度，核心答案错误。
  - 证据：D1:25
- conv-41 / open-domain / What type of workout class did Maria start doing in December 2023?
  - 切片题号：22
  - 标准答案：aerial yoga
  - 证据原文：- D1:3：[11:01 am on 17 December, 2022 session_1] Maria：Been busy volunteering at the homeless shelter and keeping fit. Just started doing aerial yoga, it's great. Have you tried any other cool workout classes?
  - 候选回忆：现有记忆图只覆盖 Maria 与 John 的对话（2022-12 至 2023-02），没有包含 2023 年 12 月的数据。在已有的对话中，Maria 在 **2022 年 12 月** 开始的 workout class 是 **空中瑜伽（aerial yoga）**，但无法确认她在 **2023 年 12 月** 开始或参加了什么 workout class。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：候选回答指出记忆中没有2023年12月的数据，无法确认Maria在该月开始的课程类型，而标准答案和证据原文均指向2022年12月。问题明确询问2023年12月，候选回答未给出正确回答。
  - 证据：D1:3
