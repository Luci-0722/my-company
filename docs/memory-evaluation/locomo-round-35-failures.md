# LoCoMo 失败清单

## 总览

- 报告：docs/memory-evaluation/locomo-round-35.md
- 总体准确率：97/98 98.98%
- 失败题数：1
- run_id：locomo-20260624T060401.565181000Z
- git_commit：5d2314c9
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
- 平均 organize：51.17582576s
- 平均 recall：11638ms
- 平均 judge：1826ms
- 平均总耗时：1m4.641662495s

## 失败模式

- 答案遗漏：1
  - 建议动作：扩展召回线索并强制补全清单项。

## 建议复测过滤

- NOCODE_MEMORY_LOCOMO_SAMPLE_IDS：conv-50
- NOCODE_MEMORY_LOCOMO_QUESTION_REGEX：What\ did\ Calvin\ receive\ as\ a\ gift\ from\ another\ artist\?

## 建议复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-50 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ did\ Calvin\ receive\ as\ a\ gift\ from\ another\ artist\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-35-failures-next.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

## 分类统计

- open-domain：1

## 分类复测命令

### open-domain

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-50 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ did\ Calvin\ receive\ as\ a\ gift\ from\ another\ artist\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-35-failures-next-open-domain.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```


## open-domain

- conv-50 / open-domain / What did Calvin receive as a gift from another artist?
  - 切片题号：96
  - 标准答案：a gold necklace with a diamond pendant
  - 证据原文：- D4:26：[6:24 pm on 1 May, 2023 session_4] Calvin：Thanks, Dave! I got it from another artist as a gift - it's a great reminder of why I keep hustling as a musician!
  - 候选回忆：Calvin received a **necklace** as a gift from another artist.
  - 错误模式：答案遗漏
  - 建议动作：读取命中 raw 的 adjacent_message_ids，并补全证据原文中的具体项。
  - 理由：候选回答仅提到‘necklace’，遗漏了标准答案中的关键修饰‘gold’和‘with a diamond pendant’，未能完整回答问题问的具体礼物内容。
  - 证据：D4:26
