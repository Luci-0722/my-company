# LoCoMo 失败清单

## 总览

- 报告：docs/memory-evaluation/locomo-round-33.md
- 总体准确率：96/98 97.96%
- 失败题数：2
- run_id：locomo-20260624T045257.801801000Z
- git_commit：6c79b19e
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
- 平均 organize：52.069078147s
- 平均 recall：10302ms
- 平均 judge：2831ms
- 平均总耗时：1m5.203057738s

## 失败模式

- 其他：2
  - 建议动作：人工检查失败条目并补充更细的模式规则。

## 建议复测过滤

- NOCODE_MEMORY_LOCOMO_SAMPLE_IDS：conv-26,conv-50
- NOCODE_MEMORY_LOCOMO_QUESTION_REGEX：When\ did\ Melanie\ go\ to\ the\ museum\?|When\ was\ Calvin's\ concert\ in\ Tokyo\?

## 建议复测命令

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-26,conv-50 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='When\ did\ Melanie\ go\ to\ the\ museum\?|When\ was\ Calvin'"'"'s\ concert\ in\ Tokyo\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-33-failures-next.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```

## 分类统计

- temporal：2

## 分类复测命令

### temporal

```bash
NOCODE_MEMORY_LOCOMO_EVAL=1 \
NOCODE_MEMORY_LOCOMO_BASE_URL=https://api.deepseek.com/v1 \
NOCODE_MEMORY_LOCOMO_API_KEY=$DEEPSEEK_API_KEY \
NOCODE_MEMORY_LOCOMO_MODEL=deepseek-v4-flash \
NOCODE_MEMORY_LOCOMO_SAMPLE_IDS=conv-26,conv-50 \
NOCODE_MEMORY_LOCOMO_QUESTION_REGEX='When\ did\ Melanie\ go\ to\ the\ museum\?|When\ was\ Calvin'"'"'s\ concert\ in\ Tokyo\?' \
NOCODE_MEMORY_LOCOMO_SAMPLE_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_SAMPLE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_QA_OFFSET=0 \
NOCODE_MEMORY_LOCOMO_QA_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_MESSAGE_LIMIT=0 \
NOCODE_MEMORY_LOCOMO_REPORT=docs/memory-evaluation/locomo-rerun-round-33-failures-next-temporal.md \
NOCODE_MEMORY_LOCOMO_MIN_ACCURACY_PERCENT=100 \
NOCODE_MEMORY_LOCOMO_MIN_CATEGORY_ACCURACY_PERCENT=100 \
go test ./internal/memoryruntime -run TestMemoryLoCoMoEvaluationWithConfiguredModel -count=1 -v -timeout=90m
```


## temporal

- conv-26 / temporal / When did Melanie go to the museum?
  - 切片题号：09
  - 标准答案：5 July 2023
  - 证据原文：- D6:4：[8:18 pm on 6 July, 2023 session_6] Melanie：That's awesome, Caroline! Congrats on following your dreams. Yesterday I took the kids to the museum - it was so cool spending time with them and seeing their eyes light up! 图片描述：a photography of two children playing in a water play area
  - 候选回忆：Melanie 在 2023 年 7 月 5 日（2023 年 7 月 6 日会话的"昨天"）带孩子们去了博物馆。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 证据：D6:4
- conv-50 / temporal / When was Calvin's concert in Tokyo?
  - 切片题号：89
  - 标准答案：last week of May 2023
  - 证据原文：- D6:11：[11:50 am on 16 May, 2023 session_6] Calvin：Thanks Dave! Super excited for my upcoming performance in Tokyo this month. It's gonna be great to show my music to a whole new crowd and hopefully expand my following! - D7:1：[6:06 pm on 31 May, 2023 session_7] Calvin：Hey Dave! Been ages since we chatted. So much has gone down. Touring with Frank Ocean last week was wild. Tokyo was unreal -- the crowd was insane. I felt so alive when performing, can't find the words to express it.
  - 候选回忆：Calvin 在东京的演出是2023年5月。根据2023年5月16日的对话，他有一场个人演出安排在当月（May 2023）——"my upcoming performance in Tokyo this month"。此外，在2023年5月31日的对话中，他提到上周刚与 Frank Ocean 在东京同台巡演（Tokyo站），同样是2023年5月。
  - 错误模式：其他
  - 建议动作：补充失败样本的证据原文和候选回忆后再细分处理。
  - 理由：问题询问Calvin在东京的演唱会具体时间，标准答案为“last week of May 2023”。候选回答仅给出“2023年5月”，未精确到最后一周，缺失关键时间范围信息，因此不满足语义包含关系。
  - 证据：D6:11, D7:1
