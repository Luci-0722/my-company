# LoCoMo 失败清单

## 总览

- 报告：docs/memory-evaluation/locomo-round-30.md
- 总体准确率：96/100 96.00%
- 失败题数：4
- sample_offset：0
- sample_limit：10
- qa_offset：10
- qa_limit：10

## 建议复测过滤

- NOCODE_MEMORY_LOCOMO_SAMPLE_IDS：conv-44,conv-50,conv-48,conv-49
- NOCODE_MEMORY_LOCOMO_QUESTION_REGEX：What\ kind\ of\ pastries\ did\ Andrew\ and\ his\ girlfriend\ have\ at\ the\ cafe\?|What\ does\ Calvin\ do\ to\ relax\?|When\ do\ Jolene\ and\ her\ partner\ plan\ to\ complete\ the\ game\ "Walking\ Dead"\?|What\ significant\ event\ happened\ in\ Sam's\ life\ towards\ the\ end\ of\ summer\ 2023\?

## 建议复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-44,conv-50,conv-48,conv-49 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ kind\ of\ pastries\ did\ Andrew\ and\ his\ girlfriend\ have\ at\ the\ cafe\?|What\ does\ Calvin\ do\ to\ relax\?|When\ do\ Jolene\ and\ her\ partner\ plan\ to\ complete\ the\ game\ "Walking\ Dead"\?|What\ significant\ event\ happened\ in\ Sam'"'"'s\ life\ towards\ the\ end\ of\ summer\ 2023\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

## 分类统计

- open-domain：1
- single-hop：1
- temporal：2

## 分类复测命令

### open-domain

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-44 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ kind\ of\ pastries\ did\ Andrew\ and\ his\ girlfriend\ have\ at\ the\ cafe\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-open-domain.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

### single-hop

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-50 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='What\ does\ Calvin\ do\ to\ relax\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-single-hop.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

### temporal

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-48,conv-49 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='When\ do\ Jolene\ and\ her\ partner\ plan\ to\ complete\ the\ game\ "Walking\ Dead"\?|What\ significant\ event\ happened\ in\ Sam'"'"'s\ life\ towards\ the\ end\ of\ summer\ 2023\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=120 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-failures-temporal.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```


## open-domain

- conv-44 / open-domain / What kind of pastries did Andrew and his girlfriend have at the cafe?
  - 切片题号：56
  - 标准答案：croissants, muffins, and tarts
  - 理由：候选回答错误地声称具体种类未在文字记录中提及，但证据原文D3:17明确列出了croissants, muffins, and tarts。候选回答的结论与标准答案和证据原文直接矛盾。
  - 证据：D3:17

## single-hop

- conv-50 / single-hop / What does Calvin do to relax?
  - 切片题号：99
  - 标准答案：take long drives in his car, embrace nature, fixing cars
  - 理由：候选回答遗漏了标准答案中明确列出的放松方式之一“修理汽车”（fixing cars），而该方式在证据原文中有直接支持。虽然候选回答包含了长途驾驶和亲近自然两项，但缺少核心内容，不满足语义上包含全部标准答案的要求。
  - 证据：D5:8, D5:10, D7:5

## temporal

- conv-48 / temporal / When do Jolene and her partner plan to complete the game "Walking Dead"?
  - 切片题号：77
  - 标准答案：Saturday after 27 January, 2023
  - 理由：问题询问计划完成游戏的具体时间，标准答案为确定的“Saturday after 27 January, 2023”（即1月28日）。候选回答虽然提到了1月28日作为可能性之一，但同时给出了2月4日的另一种解释，并声明无法确定，没有给出明确唯一的答案，因此未正确回答问题。
  - 证据：D2:30
- conv-49 / temporal / What significant event happened in Sam's life towards the end of summer 2023?
  - 切片题号：84
  - 标准答案：He fell in love with a Canadian woman
  - 理由：候选回答描述的是Sam的健康转型事件（节食、运动、减肥），而问题询问的是2023年夏末Sam生活中发生的重大事件，标准答案是他爱上了一名加拿大女子。候选回答完全未提及该事件，因此回答错误。
  - 证据：D5:1
