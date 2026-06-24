# LoCoMo 失败清单

## 总览

- 报告：docs/memory-evaluation/locomo-round-34.md
- 总体准确率：97/98 98.98%
- 失败题数：1
- run_id：locomo-20260624T052837.289895000Z
- git_commit：00535cb3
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
- 平均 organize：49.579903654s
- 平均 recall：11356ms
- 平均 judge：1920ms
- 平均总耗时：1m2.857189368s

## 失败模式

- 其他：1
  - 建议动作：人工检查失败条目并补充更细的模式规则。

## 建议复测过滤

- NOCODE_MEMORY_LOCOMO_SAMPLE_IDS：conv-49
- NOCODE_MEMORY_LOCOMO_QUESTION_REGEX：What\ significant\ event\ happened\ in\ Sam's\ life\ towards\ the\ end\ of\ summer\ 2023\?

## 建议复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-49 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ significant\ event\ happened\ in\ Sam'"'"'s\ life\ towards\ the\ end\ of\ summer\ 2023\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-34-failures-next.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

## 分类统计

- temporal：1

## 分类复测命令

### temporal

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-49 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ significant\ event\ happened\ in\ Sam'"'"'s\ life\ towards\ the\ end\ of\ summer\ 2023\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-34-failures-next-temporal.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```


## temporal

- conv-49 / temporal / What significant event happened in Sam's life towards the end of summer 2023?
  - 切片题号：81
  - 标准答案：He fell in love with a Canadian woman
  - 证据原文：- D5:1：[7:52 pm on 7 August, 2023 session_5] Evan：Hey Sam, how's it going? Last week I went on a trip to Canada and something unreal happened - I met this awesome Canadian woman and it was like something out of a movie. She's incredible and being with her makes me feel alive. 图片描述：a photography of a couple walking through the snow holding hands
  - 候选回忆：2023 年夏末的关键事件是：Evan 在加拿大旅行时遇到一位 Canadian woman，并 fell in love/met a Canadian woman。该事件是 Sam 与 Evan 对话中夏末最强的关系/人生事件线索。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：问题询问Sam的生活中在2023年夏末发生了什么重要事件，但候选回答将事件主体归为Evan（‘Evan在加拿大旅行时遇到一位Canadian woman’），并未回答Sam本人的事件，与问题询问的主体维度不符。
  - 证据：D5:1
